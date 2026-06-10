package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/example/teleclaw/broker/internal/config"
	"github.com/example/teleclaw/broker/internal/manifests"
	"github.com/example/teleclaw/broker/internal/models"
	"github.com/example/teleclaw/broker/internal/redaction"
	"github.com/example/teleclaw/broker/internal/runner"
	"github.com/example/teleclaw/broker/internal/store"
	"github.com/example/teleclaw/broker/internal/summary"
	"k8s.io/apimachinery/pkg/util/validation"
)

const maxRequestBody = 64 * 1024

type RunbookRunner interface {
	Run(context.Context, models.RunbookManifest, map[string]string) (map[string]any, []string, error)
}

type queuedJob struct {
	job      models.Job
	manifest models.RunbookManifest
}

type Server struct {
	cfg       config.Config
	manifests manifests.Index
	store     store.JobStore
	runner    RunbookRunner
	queue     chan queuedJob
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

func NewServer(cfg config.Config, manifestIndex manifests.Index, jobStore store.JobStore, runbookRunner RunbookRunner) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		cfg: cfg, manifests: manifestIndex, store: jobStore, runner: runbookRunner,
		queue: make(chan queuedJob, cfg.Execution.QueueSize), ctx: ctx, cancel: cancel,
	}
	for i := 0; i < cfg.Execution.Workers; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	return s
}

func (s *Server) Close() {
	s.cancel()
	s.wg.Wait()
	for {
		select {
		case item := <-s.queue:
			finished := time.Now().UTC()
			item.job.Status = models.JobCancelled
			item.job.Error = "broker shut down before execution"
			item.job.Summary = "Runbook cancelled."
			item.job.FinishedAt = &finished
			item.job.CompletedAt = &finished
			_ = s.store.Put(item.job)
		default:
			return
		}
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/readyz", s.handleReady)
	mux.Handle("/v1/runbooks", s.authenticate(http.HandlerFunc(s.handleRunbooks)))
	mux.Handle("/v1/runbooks/execute", s.authenticate(http.HandlerFunc(s.handleRunbookExecute)))
	mux.Handle("/v1/jobs/", s.authenticate(http.HandlerFunc(s.handleJobs)))
	return s.logRequests(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", requestID(r))
		return
	}
	if len(s.manifests.ByID) == 0 {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "no valid runbooks loaded", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready", "runbooks": len(s.manifests.ByID)})
}

func (s *Server) handleRunbooks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", requestID(r))
		return
	}
	items := make([]models.RunbookManifest, 0, len(s.manifests.ByID))
	for _, manifest := range s.manifests.ByID {
		items = append(items, manifest)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	writeJSON(w, http.StatusOK, map[string]any{"runbooks": items})
}

func (s *Server) handleRunbookExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", requestID(r))
		return
	}
	reqID := requestID(r)
	var req models.ExecuteRunbookRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON payload", reqID)
		return
	}
	if err := ensureJSONEOF(decoder); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request must contain one JSON object", reqID)
		return
	}
	manifest, ok := s.manifests.ByID[req.RunbookID]
	if !ok {
		writeError(w, http.StatusNotFound, "runbook_not_found", "runbook not found", reqID)
		return
	}
	if err := validateInputs(manifest, req.Input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid_runbook_inputs", err.Error(), reqID)
		return
	}
	namespace := strings.TrimSpace(req.Input["namespace"])
	if strings.HasPrefix(manifest.Kind, "k8s.") {
		if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
			writeError(w, http.StatusUnprocessableEntity, "invalid_runbook_inputs", "namespace is not a valid Kubernetes name", reqID)
			return
		}
		if errs := validation.IsDNS1123Subdomain(strings.TrimSpace(req.Input["workload"])); len(errs) > 0 {
			writeError(w, http.StatusUnprocessableEntity, "invalid_runbook_inputs", "workload is not a valid Kubernetes name", reqID)
			return
		}
		if !s.cfg.NamespaceAllowed(namespace) {
			writeError(w, http.StatusForbidden, "namespace_not_allowed", "namespace is not allowed", reqID)
			return
		}
	}
	now := time.Now().UTC()
	provider := runner.Provider(manifest, s.cfg.Execution.DefaultProvider)
	job := models.Job{
		ID: newID("job"), RunbookID: req.RunbookID, Input: cloneInput(req.Input), Status: models.JobQueued,
		RequestedAt: now, RequestedBy: models.RequestedBy{Type: "agent", Name: callerName(r)},
		RequestID: reqID, Provider: provider, Logs: []string{},
		Target: models.JobTarget{Namespace: namespace, ResourceKind: targetKind(manifest), ResourceName: req.Input["workload"]},
		Policy: models.JobPolicy{ReadOnly: true, NamespaceAllowed: namespace == "" || s.cfg.NamespaceAllowed(namespace)},
	}
	if len(s.queue) >= cap(s.queue) {
		writeError(w, http.StatusTooManyRequests, "queue_full", "execution queue is full", reqID)
		return
	}
	if err := s.store.Put(job); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "could not persist job", reqID)
		return
	}
	select {
	case s.queue <- queuedJob{job: job, manifest: manifest}:
	default:
		finished := time.Now().UTC()
		job.Status = models.JobFailed
		job.Error = "execution queue is full"
		job.FinishedAt = &finished
		job.CompletedAt = &finished
		_ = s.store.Put(job)
		writeError(w, http.StatusTooManyRequests, "queue_full", "execution queue is full", reqID)
		return
	}
	writeJSON(w, http.StatusAccepted, models.ExecuteRunbookResponse{
		JobID: job.ID, Status: string(job.Status), Summary: "Runbook queued.", RequestID: reqID,
	})
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", requestID(r))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
	if path == "" {
		writeError(w, http.StatusNotFound, "not_found", "not found", requestID(r))
		return
	}
	isLogs := strings.HasSuffix(path, "/logs")
	jobID := strings.TrimSuffix(strings.TrimSuffix(path, "/logs"), "/")
	job, ok := s.store.Get(jobID)
	if !ok {
		writeError(w, http.StatusNotFound, "job_not_found", "job not found", requestID(r))
		return
	}
	job = redactJob(job)
	if isLogs {
		writeJSON(w, http.StatusOK, map[string]any{"job_id": job.ID, "logs": job.Logs})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case item := <-s.queue:
			s.execute(item)
		}
	}
}

func (s *Server) execute(item queuedJob) {
	job := item.job
	now := time.Now().UTC()
	job.Status = models.JobRunning
	job.StartedAt = now
	if err := s.store.Put(job); err != nil {
		log.Printf("teleclaw broker: persist running job failed job_id=%s err=%v", job.ID, err)
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, s.cfg.JobTimeout())
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			finished := time.Now().UTC()
			job.Status = models.JobFailed
			job.Error = "internal execution failure"
			job.Summary = "Runbook failed."
			job.FinishedAt = &finished
			job.CompletedAt = &finished
			_ = s.store.Put(redactJob(job))
			log.Printf("teleclaw broker: adapter panic job_id=%s", job.ID)
		}
	}()
	result, logs, err := s.runner.Run(ctx, item.manifest, job.Input)
	job.Logs = redaction.Logs(logs)
	finished := time.Now().UTC()
	job.FinishedAt = &finished
	job.CompletedAt = &finished
	if err != nil {
		if errors.Is(err, context.Canceled) && s.ctx.Err() != nil {
			job.Status = models.JobCancelled
			job.Error = "broker shut down during execution"
			job.Summary = "Runbook cancelled."
		} else {
			job.Status = models.JobFailed
			job.Error = publicExecutionError(err)
			job.Summary = "Runbook failed."
		}
	} else {
		job.Status = models.JobSucceeded
		if redacted, ok := redaction.Value(result).(map[string]any); ok {
			job.Result = redacted
		} else {
			job.Result = result
		}
		if resultSummary, ok := job.Result["summary"].(string); ok && resultSummary != "" {
			job.Summary = resultSummary
		} else {
			job.Summary = summary.FromResult(job.RunbookID, job.Result, job.Logs)
		}
	}
	if err := s.store.Put(redactJob(job)); err != nil {
		log.Printf("teleclaw broker: persist terminal job failed job_id=%s err=%v", job.ID, err)
	}
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := suppliedRequestID(r.Header.Get("X-TeleClaw-Request-ID"))
		if reqID == "" {
			reqID = newID("req")
		}
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, reqID))
		w.Header().Set("X-TeleClaw-Request-ID", reqID)
		if !s.cfg.Auth.Enabled {
			next.ServeHTTP(w, r)
			return
		}
		expected := os.Getenv(s.cfg.Auth.TokenEnv)
		provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if expected == "" || provided == "" || len(expected) != len(provided) ||
			subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "unauthenticated", "valid bearer token required", reqID)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("teleclaw broker: request method=%s path=%s status=%d duration_ms=%d request_id=%s",
			r.Method, r.URL.Path, rec.status, time.Since(start).Milliseconds(), rec.Header().Get("X-TeleClaw-Request-ID"))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

type requestIDKey struct{}

func requestID(r *http.Request) string {
	id, _ := r.Context().Value(requestIDKey{}).(string)
	return id
}

func suppliedRequestID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 128 || !utf8.ValidString(raw) {
		return ""
	}
	for _, r := range raw {
		if r < 0x21 || r > 0x7e {
			return ""
		}
	}
	return raw
}

func callerName(r *http.Request) string {
	name := strings.TrimSpace(r.Header.Get("X-TeleClaw-Caller"))
	if name == "" {
		return "openclaw"
	}
	if len(name) > 128 || !utf8.ValidString(name) {
		return "openclaw"
	}
	return name
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message, requestID string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{"code": code, "message": message, "request_id": requestID},
	})
}

func validateInputs(manifest models.RunbookManifest, input map[string]string) error {
	if input == nil {
		input = map[string]string{}
	}
	allowed := map[string]struct{}{}
	for _, key := range append(append([]string{}, manifest.RequiredInputs...), manifest.OptionalInputs...) {
		allowed[key] = struct{}{}
	}
	for key := range input {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("unsupported input %q", key)
		}
	}
	missing := []string{}
	for _, key := range manifest.RequiredInputs {
		if strings.TrimSpace(input[key]) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("missing required inputs: %s", strings.Join(missing, ", "))
	}
	for key, value := range input {
		if len(value) > 1024 {
			return fmt.Errorf("input %q exceeds 1024 bytes", key)
		}
	}
	return nil
}

func targetKind(manifest models.RunbookManifest) string {
	if strings.HasPrefix(manifest.Kind, "k8s.") {
		return "Deployment"
	}
	return ""
}

func cloneInput(input map[string]string) map[string]string {
	out := make(map[string]string, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func redactJob(job models.Job) models.Job {
	job.Error = redaction.Text(job.Error)
	job.Summary = redaction.Text(job.Summary)
	job.Logs = redaction.Logs(job.Logs)
	if result, ok := redaction.Value(job.Result).(map[string]any); ok {
		job.Result = result
	}
	return job
}

func publicExecutionError(err error) string {
	message := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(message, "timeout"):
		return "execution timed out"
	case strings.Contains(message, "resource not found"):
		return redaction.Text(message)
	case strings.Contains(message, "namespace not allowed"):
		return "namespace is not allowed"
	case strings.Contains(message, "provider unavailable"):
		return "Kubernetes provider is unavailable"
	case strings.Contains(message, "forbidden"):
		return "Kubernetes access was forbidden"
	default:
		return "runbook execution failed"
	}
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var extra any
	err := decoder.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func newID(prefix string) string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(buf)
}
