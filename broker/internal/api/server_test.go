package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/example/teleclaw/broker/internal/config"
	"github.com/example/teleclaw/broker/internal/manifests"
	"github.com/example/teleclaw/broker/internal/models"
	"github.com/example/teleclaw/broker/internal/store"
)

type testRunner struct {
	delay time.Duration
}

func (r testRunner) Run(ctx context.Context, _ models.RunbookManifest, _ map[string]string) (map[string]any, []string, error) {
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-time.After(r.delay):
		return map[string]any{"summary": "diagnostic complete", "message": "TOKEN=result-secret"}, []string{"password=log-secret"}, nil
	}
}

func TestBearerAuthenticationAndHealth(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = true
	cfg.Auth.TokenEnv = "TELECLAW_TEST_TOKEN"
	t.Setenv(cfg.Auth.TokenEnv, "expected-token")
	server := newTestServer(t, cfg, testRunner{})
	defer server.Close()
	handler := server.Routes()

	tests := []struct {
		name       string
		path       string
		token      string
		wantStatus int
	}{
		{name: "health unauthenticated", path: "/healthz", wantStatus: http.StatusOK},
		{name: "ready unauthenticated", path: "/readyz", wantStatus: http.StatusOK},
		{name: "no token", path: "/v1/runbooks", wantStatus: http.StatusUnauthorized},
		{name: "invalid token", path: "/v1/runbooks", token: "wrong", wantStatus: http.StatusUnauthorized},
		{name: "valid token", path: "/v1/runbooks", token: "expected-token", wantStatus: http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.token != "" {
				req.Header.Set("Authorization", "Bearer "+test.token)
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != test.wantStatus {
				t.Fatalf("expected %d, got %d: %s", test.wantStatus, res.Code, res.Body.String())
			}
		})
	}
}

func TestAuthDisabled(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = false
	server := newTestServer(t, cfg, testRunner{})
	defer server.Close()
	res := httptest.NewRecorder()
	server.Routes().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/v1/runbooks", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.Code)
	}
}

func TestExecuteValidatesAndPersistsAsynchronousJob(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = false
	cfg.Kubernetes.AllowedNamespaces = []string{"payments"}
	server := newTestServer(t, cfg, testRunner{delay: time.Millisecond})
	defer server.Close()
	handler := server.Routes()

	payload := map[string]any{
		"runbook_id": "k8s.release_diagnose",
		"input":      map[string]string{"namespace": "payments", "workload": "payments-api"},
	}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/v1/runbooks/execute", bytes.NewReader(body))
	req.Header.Set("X-TeleClaw-Caller", "openclaw")
	req.Header.Set("X-TeleClaw-Request-ID", "request-123")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", res.Code, res.Body.String())
	}
	var submitted models.ExecuteRunbookResponse
	if err := json.Unmarshal(res.Body.Bytes(), &submitted); err != nil {
		t.Fatal(err)
	}
	var job models.Job
	for i := 0; i < 100; i++ {
		jobRes := httptest.NewRecorder()
		handler.ServeHTTP(jobRes, httptest.NewRequest(http.MethodGet, "/v1/jobs/"+submitted.JobID, nil))
		if err := json.Unmarshal(jobRes.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if job.Status == models.JobSucceeded {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if job.Status != models.JobSucceeded || job.RequestID != "request-123" || job.RequestedBy.Name != "openclaw" {
		t.Fatalf("unexpected job audit state: %#v", job)
	}
	encoded, _ := json.Marshal(job)
	if bytes.Contains(encoded, []byte("result-secret")) || bytes.Contains(encoded, []byte("log-secret")) {
		t.Fatalf("job was not redacted: %s", encoded)
	}
}

func TestExecuteRejectsUnknownInputAndNamespace(t *testing.T) {
	cfg := config.Default()
	cfg.Kubernetes.AllowedNamespaces = []string{"payments"}
	server := newTestServer(t, cfg, testRunner{})
	defer server.Close()
	handler := server.Routes()

	tests := []struct {
		input map[string]string
		want  int
	}{
		{input: map[string]string{"namespace": "payments", "workload": "payments-api", "selector": "app=x"}, want: 422},
		{input: map[string]string{"namespace": "default", "workload": "payments-api"}, want: 403},
		{input: map[string]string{"namespace": "payments"}, want: 422},
	}
	for _, test := range tests {
		body, _ := json.Marshal(models.ExecuteRunbookRequest{RunbookID: "k8s.release_diagnose", Input: test.input})
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodPost, "/v1/runbooks/execute", bytes.NewReader(body)))
		if res.Code != test.want {
			t.Fatalf("input %#v: expected %d, got %d: %s", test.input, test.want, res.Code, res.Body.String())
		}
	}
}

func newTestServer(t *testing.T, cfg config.Config, runbookRunner RunbookRunner) *Server {
	t.Helper()
	if cfg.Execution.Workers == 0 {
		cfg.Execution.Workers = 1
	}
	if cfg.Execution.QueueSize == 0 {
		cfg.Execution.QueueSize = 4
	}
	index := manifests.Index{ByID: map[string]models.RunbookManifest{
		"k8s.release_diagnose": {
			ID: "k8s.release_diagnose", Title: "Diagnose", Kind: "k8s.release", Description: "test",
			RequiredInputs: []string{"namespace", "workload"}, OptionalInputs: []string{"container"},
			Access: map[string]any{"mode": "read_only"}, Execution: map[string]any{"adapter": "k8s", "provider": "mock"},
		},
	}}
	jobStore, err := store.NewJSONStore(filepath.Join(t.TempDir(), "jobs.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(cfg, index, jobStore, runbookRunner)
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
