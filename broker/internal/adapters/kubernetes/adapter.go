package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/example/teleclaw/broker/internal/config"
	"github.com/example/teleclaw/broker/internal/identity"
	"github.com/example/teleclaw/broker/internal/models"
	"github.com/example/teleclaw/broker/internal/redaction"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"
)

type Adapter struct {
	cfg      config.Config
	provider identity.ClientProvider
}

func New(cfg config.Config, provider identity.ClientProvider) *Adapter {
	return &Adapter{cfg: cfg, provider: provider}
}

func (a *Adapter) Run(ctx context.Context, manifest models.RunbookManifest, input map[string]string) (map[string]any, []string, error) {
	if manifest.ID != "k8s.release_diagnose" {
		return nil, nil, fmt.Errorf("unsupported Kubernetes runbook %q", manifest.ID)
	}
	namespace := strings.TrimSpace(input["namespace"])
	workload := strings.TrimSpace(input["workload"])
	if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
		return nil, nil, fmt.Errorf("invalid namespace: %s", strings.Join(errs, ", "))
	}
	if errs := validation.IsDNS1123Subdomain(workload); len(errs) > 0 {
		return nil, nil, fmt.Errorf("invalid workload: %s", strings.Join(errs, ", "))
	}
	if !a.cfg.NamespaceAllowed(namespace) {
		return nil, nil, fmt.Errorf("namespace not allowed: %s", namespace)
	}
	client, err := a.provider.ClientFor(ctx, identity.RequestContext{Namespace: namespace, RunbookID: manifest.ID})
	if err != nil {
		return nil, nil, fmt.Errorf("provider unavailable: %w", err)
	}
	result, logs, err := a.diagnose(ctx, client, namespace, workload, strings.TrimSpace(input["container"]))
	if err != nil {
		return nil, logs, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, logs, fmt.Errorf("encode diagnostic result: %w", err)
	}
	var mapped map[string]any
	if err := json.Unmarshal(data, &mapped); err != nil {
		return nil, logs, fmt.Errorf("map diagnostic result: %w", err)
	}
	return mapped, logs, nil
}

func (a *Adapter) diagnose(ctx context.Context, client kubernetes.Interface, namespace, workload, container string) (KubernetesDiagnosticResult, []string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, a.cfg.RequestTimeout())
	defer cancel()
	deployment, err := client.AppsV1().Deployments(namespace).Get(requestCtx, workload, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return KubernetesDiagnosticResult{}, nil, fmt.Errorf("resource not found: deployment %s/%s", namespace, workload)
		}
		return KubernetesDiagnosticResult{}, nil, classifyKubernetesError(err)
	}
	selector, err := metav1.LabelSelectorAsSelector(deployment.Spec.Selector)
	if err != nil {
		return KubernetesDiagnosticResult{}, nil, fmt.Errorf("invalid trusted deployment selector: %w", err)
	}

	rsItems, rsTruncated, err := a.replicaSets(requestCtx, client, deployment, selector)
	if err != nil {
		return KubernetesDiagnosticResult{}, nil, classifyKubernetesError(err)
	}
	podItems, podTruncated, err := a.pods(requestCtx, client, namespace, selector, rsItems)
	if err != nil {
		return KubernetesDiagnosticResult{}, nil, classifyKubernetesError(err)
	}
	events, eventsTruncated, eventFailure := a.events(requestCtx, client, namespace, deployment, rsItems, podItems)
	logItems, logsTruncated, logFailures := a.logs(requestCtx, client, namespace, container, podItems)

	findings := findingsFor(deployment, podItems)
	result := KubernetesDiagnosticResult{
		Cluster:     ClusterMetadata{Provider: "in_cluster"},
		Namespace:   namespace,
		Workload:    mapDeployment(deployment, selector),
		ReplicaSets: mapReplicaSets(rsItems),
		Pods:        mapPods(podItems),
		Events:      events,
		Logs:        logItems,
		Findings:    findings,
		Summary:     diagnosticSummary(deployment, findings),
		Truncated: TruncationMetadata{
			ReplicaSets: rsTruncated, Pods: podTruncated, Events: eventsTruncated, Logs: logsTruncated,
		},
		CollectedAt: time.Now().UTC(),
	}
	if eventFailure != nil {
		result.PartialFailures = append(result.PartialFailures, PartialFailure{Stage: "events", Message: redaction.Text(eventFailure.Error())})
	}
	result.PartialFailures = append(result.PartialFailures, logFailures...)
	return result, []string{result.Summary}, nil
}

func (a *Adapter) replicaSets(ctx context.Context, client kubernetes.Interface, deployment *appsv1.Deployment, selector labels.Selector) ([]appsv1.ReplicaSet, bool, error) {
	list, err := client.AppsV1().ReplicaSets(deployment.Namespace).List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return nil, false, err
	}
	items := make([]appsv1.ReplicaSet, 0, len(list.Items))
	for _, rs := range list.Items {
		if controlledBy(rs.OwnerReferences, deployment.UID) {
			items = append(items, rs)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreationTimestamp.Equal(&items[j].CreationTimestamp) {
			return items[i].Name < items[j].Name
		}
		return items[i].CreationTimestamp.After(items[j].CreationTimestamp.Time)
	})
	truncated := len(items) > a.cfg.Kubernetes.MaximumReplicaSets
	if truncated {
		items = items[:a.cfg.Kubernetes.MaximumReplicaSets]
	}
	return items, truncated, nil
}

func (a *Adapter) pods(ctx context.Context, client kubernetes.Interface, namespace string, selector labels.Selector, replicaSets []appsv1.ReplicaSet) ([]corev1.Pod, bool, error) {
	list, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return nil, false, err
	}
	owners := map[string]struct{}{}
	for _, rs := range replicaSets {
		owners[string(rs.UID)] = struct{}{}
	}
	items := make([]corev1.Pod, 0, len(list.Items))
	for _, pod := range list.Items {
		for _, owner := range pod.OwnerReferences {
			if _, ok := owners[string(owner.UID)]; ok {
				items = append(items, pod)
				break
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	truncated := len(items) > a.cfg.Kubernetes.MaximumPods
	if truncated {
		items = items[:a.cfg.Kubernetes.MaximumPods]
	}
	return items, truncated, nil
}

func (a *Adapter) events(ctx context.Context, client kubernetes.Interface, namespace string, deployment *appsv1.Deployment, replicaSets []appsv1.ReplicaSet, pods []corev1.Pod) ([]EventSummary, bool, error) {
	uids := []string{string(deployment.UID)}
	for _, rs := range replicaSets {
		uids = append(uids, string(rs.UID))
	}
	for _, pod := range pods {
		uids = append(uids, string(pod.UID))
	}
	items := make([]EventSummary, 0)
	seen := map[string]struct{}{}
	for _, uid := range uids {
		list, err := client.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{
			FieldSelector: fields.OneTermEqualSelector("involvedObject.uid", uid).String(),
			Limit:         int64(a.cfg.Kubernetes.MaximumEvents + 1),
		})
		if err != nil {
			return nil, false, err
		}
		for _, event := range list.Items {
			if string(event.InvolvedObject.UID) != uid {
				continue
			}
			key := event.Namespace + "/" + event.Name
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, mapEvent(event))
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].LastTimestamp.Equal(items[j].LastTimestamp) {
			return items[i].InvolvedObject < items[j].InvolvedObject
		}
		return items[i].LastTimestamp.After(items[j].LastTimestamp)
	})
	truncated := len(items) > a.cfg.Kubernetes.MaximumEvents
	if truncated {
		items = items[:a.cfg.Kubernetes.MaximumEvents]
	}
	return items, truncated, nil
}

func (a *Adapter) logs(ctx context.Context, client kubernetes.Interface, namespace, requestedContainer string, pods []corev1.Pod) ([]ContainerLog, bool, []PartialFailure) {
	out := []ContainerLog{}
	failures := []PartialFailure{}
	anyTruncated := false
	for _, pod := range pods {
		if podHealthy(pod) {
			continue
		}
		container, previous := selectContainer(pod, requestedContainer)
		if container == "" {
			failures = append(failures, PartialFailure{Stage: "logs", Resource: "pod/" + pod.Name, Message: "no matching container"})
			continue
		}
		entry := ContainerLog{Pod: pod.Name, Container: container, Previous: previous}
		opts := &corev1.PodLogOptions{Container: container, TailLines: &a.cfg.Kubernetes.LogTailLines, Timestamps: true, Previous: previous}
		stream, err := client.CoreV1().Pods(namespace).GetLogs(pod.Name, opts).Stream(ctx)
		if err != nil {
			entry.Error = redaction.Text("log retrieval failed: " + safeKubernetesError(err))
			out = append(out, entry)
			failures = append(failures, PartialFailure{Stage: "logs", Resource: "pod/" + pod.Name, Message: entry.Error})
			continue
		}
		content, truncated, readErr := readBounded(stream, a.cfg.Kubernetes.MaximumLogBytesPerPod)
		closeErr := stream.Close()
		if truncated {
			entry.Truncated = true
			anyTruncated = true
		}
		entry.Content = redaction.Text(string(content))
		if readErr != nil || closeErr != nil {
			entry.Error = "log stream ended with an error"
			failures = append(failures, PartialFailure{Stage: "logs", Resource: "pod/" + pod.Name, Message: entry.Error})
		}
		out = append(out, entry)
	}
	return out, anyTruncated, failures
}

func readBounded(reader io.Reader, maximum int64) ([]byte, bool, error) {
	content, err := io.ReadAll(io.LimitReader(reader, maximum+1))
	if int64(len(content)) > maximum {
		return content[:maximum], true, err
	}
	return content, false, err
}

func mapDeployment(d *appsv1.Deployment, selector labels.Selector) WorkloadSummary {
	desired := int32(1)
	if d.Spec.Replicas != nil {
		desired = *d.Spec.Replicas
	}
	containers := make([]ContainerSummary, 0, len(d.Spec.Template.Spec.Containers))
	for _, c := range d.Spec.Template.Spec.Containers {
		containers = append(containers, ContainerSummary{Name: c.Name, Image: c.Image})
	}
	conditions := make([]ConditionSummary, 0, len(d.Status.Conditions))
	for _, c := range d.Status.Conditions {
		conditions = append(conditions, ConditionSummary{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: redaction.Text(c.Message)})
	}
	status := "healthy"
	if d.Status.ObservedGeneration < d.Generation {
		status = "progressing"
	} else if d.Status.ReadyReplicas < desired || d.Status.AvailableReplicas < desired {
		status = "degraded"
	}
	return WorkloadSummary{
		Name: d.Name, UID: string(d.UID), Generation: d.Generation, ObservedGeneration: d.Status.ObservedGeneration,
		CreationTimestamp: d.CreationTimestamp.Time, DesiredReplicas: desired, CurrentReplicas: d.Status.Replicas,
		ReadyReplicas: d.Status.ReadyReplicas, AvailableReplicas: d.Status.AvailableReplicas,
		UpdatedReplicas: d.Status.UpdatedReplicas, UnavailableReplicas: d.Status.UnavailableReplicas,
		Strategy: string(d.Spec.Strategy.Type), Selector: selector.String(),
		Revision: d.Annotations["deployment.kubernetes.io/revision"], Containers: containers, Conditions: conditions, RolloutStatus: status,
	}
}

func mapReplicaSets(items []appsv1.ReplicaSet) []ReplicaSetSummary {
	out := make([]ReplicaSetSummary, 0, len(items))
	for _, rs := range items {
		desired := int32(0)
		if rs.Spec.Replicas != nil {
			desired = *rs.Spec.Replicas
		}
		out = append(out, ReplicaSetSummary{
			Name: rs.Name, Revision: rs.Annotations["deployment.kubernetes.io/revision"],
			DesiredReplicas: desired, ReadyReplicas: rs.Status.ReadyReplicas, AvailableReplicas: rs.Status.AvailableReplicas,
			CreationTimestamp: rs.CreationTimestamp.Time, Active: desired > 0,
		})
	}
	return out
}

func mapPods(items []corev1.Pod) []PodSummary {
	out := make([]PodSummary, 0, len(items))
	for _, pod := range items {
		summary := PodSummary{Name: pod.Name, UID: string(pod.UID), Phase: string(pod.Status.Phase), NodeName: pod.Spec.NodeName}
		if pod.Status.StartTime != nil {
			t := pod.Status.StartTime.Time
			summary.StartTime = &t
		}
		if pod.DeletionTimestamp != nil {
			t := pod.DeletionTimestamp.Time
			summary.DeletionTimestamp = &t
		}
		for _, c := range pod.Spec.Containers {
			summary.Images = append(summary.Images, c.Image)
		}
		for _, c := range pod.Status.Conditions {
			summary.Conditions = append(summary.Conditions, ConditionSummary{Type: string(c.Type), Status: string(c.Status), Reason: c.Reason, Message: redaction.Text(c.Message)})
			if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
				summary.Ready = true
			}
		}
		for _, c := range pod.Status.ContainerStatuses {
			state := ContainerState{Name: c.Name, Ready: c.Ready, RestartCount: c.RestartCount}
			summary.RestartCount += c.RestartCount
			if c.State.Waiting != nil {
				state.WaitingReason = c.State.Waiting.Reason
			}
			if c.State.Terminated != nil {
				state.TerminatedReason = c.State.Terminated.Reason
				state.ExitCode = c.State.Terminated.ExitCode
			}
			if c.LastTerminationState.Terminated != nil {
				state.LastTerminationReason = c.LastTerminationState.Terminated.Reason
				if state.ExitCode == 0 {
					state.ExitCode = c.LastTerminationState.Terminated.ExitCode
				}
			}
			summary.ContainerStates = append(summary.ContainerStates, state)
		}
		summary.Diagnoses = podDiagnoses(pod)
		out = append(out, summary)
	}
	return out
}

func mapEvent(event corev1.Event) EventSummary {
	first := event.FirstTimestamp.Time
	last := event.LastTimestamp.Time
	if last.IsZero() {
		last = event.EventTime.Time
	}
	component := event.ReportingController
	if component == "" {
		component = event.Source.Component
	}
	return EventSummary{
		Type: event.Type, Reason: event.Reason, Message: redaction.Text(event.Message),
		InvolvedObject: strings.ToLower(event.InvolvedObject.Kind) + "/" + event.InvolvedObject.Name,
		FirstTimestamp: first, LastTimestamp: last, Count: event.Count, ReportingComponent: component,
	}
}

func podDiagnoses(pod corev1.Pod) []string {
	codes := map[string]struct{}{}
	if pod.DeletionTimestamp != nil {
		codes["Terminating"] = struct{}{}
	}
	if pod.Status.Phase == corev1.PodPending {
		codes["Pending"] = struct{}{}
	}
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodScheduled && condition.Status == corev1.ConditionFalse && condition.Reason == corev1.PodReasonUnschedulable {
			codes["Unschedulable"] = struct{}{}
		}
		if condition.Type == corev1.PodReady && condition.Status != corev1.ConditionTrue {
			codes["NotReady"] = struct{}{}
		}
	}
	for _, c := range pod.Status.ContainerStatuses {
		if c.State.Waiting != nil {
			switch c.State.Waiting.Reason {
			case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError":
				codes[c.State.Waiting.Reason] = struct{}{}
			}
		}
		if c.State.Terminated != nil && c.State.Terminated.Reason == "OOMKilled" {
			codes["OOMKilled"] = struct{}{}
		}
		if c.LastTerminationState.Terminated != nil && c.LastTerminationState.Terminated.Reason == "OOMKilled" {
			codes["OOMKilled"] = struct{}{}
		}
	}
	out := make([]string, 0, len(codes))
	for code := range codes {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

func findingsFor(deployment *appsv1.Deployment, pods []corev1.Pod) []Finding {
	findings := []Finding{}
	desired := int32(1)
	if deployment.Spec.Replicas != nil {
		desired = *deployment.Spec.Replicas
	}
	if deployment.Status.ReadyReplicas < desired {
		findings = append(findings, Finding{
			Severity: "error", Code: "DEPLOYMENT_NOT_READY", Resource: "deployment/" + deployment.Name,
			Message: fmt.Sprintf("%d of %d desired replicas are ready", deployment.Status.ReadyReplicas, desired),
		})
	}
	for _, pod := range pods {
		for _, diagnosis := range podDiagnoses(pod) {
			code := findingCode(diagnosis)
			findings = append(findings, Finding{
				Severity: "error", Code: code, Resource: "pod/" + pod.Name,
				Message: fmt.Sprintf("Pod is %s with %d container restarts", diagnosis, podRestartCount(pod)),
			})
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Code == findings[j].Code {
			return findings[i].Resource < findings[j].Resource
		}
		return findings[i].Code < findings[j].Code
	})
	return findings
}

func findingCode(diagnosis string) string {
	codes := map[string]string{
		"Pending":                    "POD_PENDING",
		"CrashLoopBackOff":           "POD_CRASH_LOOP",
		"ImagePullBackOff":           "POD_IMAGE_PULL_BACKOFF",
		"ErrImagePull":               "POD_IMAGE_PULL_ERROR",
		"OOMKilled":                  "POD_OOM_KILLED",
		"CreateContainerConfigError": "POD_CONTAINER_CONFIG_ERROR",
		"Unschedulable":              "POD_UNSCHEDULABLE",
		"Terminating":                "POD_TERMINATING",
		"NotReady":                   "POD_NOT_READY",
	}
	if code, ok := codes[diagnosis]; ok {
		return code
	}
	return "POD_UNKNOWN_CONDITION"
}

func diagnosticSummary(deployment *appsv1.Deployment, findings []Finding) string {
	desired := int32(1)
	if deployment.Spec.Replicas != nil {
		desired = *deployment.Spec.Replicas
	}
	if len(findings) == 0 {
		return fmt.Sprintf("Deployment %s/%s is healthy: %d of %d desired replicas are ready.", deployment.Namespace, deployment.Name, deployment.Status.ReadyReplicas, desired)
	}
	counts := map[string]int{}
	for _, finding := range findings {
		counts[finding.Code]++
	}
	detail := ""
	if counts["POD_CRASH_LOOP"] > 0 {
		detail = fmt.Sprintf(" %d pod(s) are in CrashLoopBackOff.", counts["POD_CRASH_LOOP"])
	}
	revision := deployment.Annotations["deployment.kubernetes.io/revision"]
	if revision != "" {
		detail += " The rollout is on revision " + revision + "."
	}
	return fmt.Sprintf("Deployment %s/%s is degraded: %d of %d desired replicas are ready.%s", deployment.Namespace, deployment.Name, deployment.Status.ReadyReplicas, desired, detail)
}

func controlledBy(refs []metav1.OwnerReference, uid types.UID) bool {
	for _, ref := range refs {
		if string(ref.UID) == string(uid) && ref.Controller != nil && *ref.Controller {
			return true
		}
	}
	return false
}

func podHealthy(pod corev1.Pod) bool {
	return len(podDiagnoses(pod)) == 0 && pod.Status.Phase == corev1.PodRunning
}

func podRestartCount(pod corev1.Pod) int32 {
	var count int32
	for _, c := range pod.Status.ContainerStatuses {
		count += c.RestartCount
	}
	return count
}

func selectContainer(pod corev1.Pod, requested string) (string, bool) {
	if requested != "" {
		for _, c := range pod.Status.ContainerStatuses {
			if c.Name == requested {
				return requested, c.RestartCount > 0 && c.LastTerminationState.Terminated != nil
			}
		}
		return "", false
	}
	statuses := append([]corev1.ContainerStatus(nil), pod.Status.ContainerStatuses...)
	sort.Slice(statuses, func(i, j int) bool { return statuses[i].Name < statuses[j].Name })
	for _, c := range statuses {
		if c.State.Waiting != nil || c.State.Terminated != nil || c.LastTerminationState.Terminated != nil {
			return c.Name, c.RestartCount > 0 && c.LastTerminationState.Terminated != nil
		}
	}
	if len(statuses) > 0 {
		return statuses[0].Name, false
	}
	return "", false
}

func classifyKubernetesError(err error) error {
	if apierrors.IsTimeout(err) || apierrors.IsServerTimeout(err) || strings.Contains(strings.ToLower(err.Error()), "deadline exceeded") {
		return fmt.Errorf("Kubernetes API timeout")
	}
	if apierrors.IsForbidden(err) {
		return fmt.Errorf("Kubernetes API forbidden")
	}
	return fmt.Errorf("Kubernetes API request failed: %s", safeKubernetesError(err))
}

func safeKubernetesError(err error) string {
	if status, ok := err.(apierrors.APIStatus); ok {
		return string(status.Status().Reason)
	}
	return "transport error"
}
