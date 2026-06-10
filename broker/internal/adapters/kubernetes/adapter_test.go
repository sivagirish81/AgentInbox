package kubernetes

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/example/teleclaw/broker/internal/config"
	"github.com/example/teleclaw/broker/internal/identity"
	"github.com/example/teleclaw/broker/internal/models"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
)

type fakeProvider struct{ client kubernetes.Interface }

func (p fakeProvider) ClientFor(context.Context, identity.RequestContext) (kubernetes.Interface, error) {
	return p.client, nil
}

func TestAdapterMapsRealKubernetesObjects(t *testing.T) {
	replicas := int32(2)
	controller := true
	now := metav1.NewTime(time.Now().UTC())
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "payments-api", Namespace: "payments", UID: types.UID("deployment-1"),
			Annotations: map[string]string{"deployment.kubernetes.io/revision": "8"},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "payments-api"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "payments-api"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: "busybox:1.36.1"}}},
			},
		},
		Status: appsv1.DeploymentStatus{Replicas: 2, ReadyReplicas: 0, UnavailableReplicas: 2, ObservedGeneration: 1},
	}
	replicaSet := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name: "payments-api-abc", Namespace: "payments", UID: types.UID("rs-1"),
			Labels: map[string]string{"app": "payments-api"}, CreationTimestamp: now,
			OwnerReferences: []metav1.OwnerReference{{UID: deployment.UID, Controller: &controller}},
			Annotations:     map[string]string{"deployment.kubernetes.io/revision": "8"},
		},
		Spec: appsv1.ReplicaSetSpec{Replicas: &replicas},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "payments-api-abc-1", Namespace: "payments", UID: types.UID("pod-1"),
			Labels:          map[string]string{"app": "payments-api"},
			OwnerReferences: []metav1.OwnerReference{{UID: replicaSet.UID, Controller: &controller}},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "api", Image: "busybox:1.36.1"}}},
		Status: corev1.PodStatus{
			Phase:      corev1.PodRunning,
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionFalse}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: "api", RestartCount: 7,
				State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "Error", ExitCode: 1}},
			}},
		},
	}
	event1 := &corev1.Event{
		ObjectMeta:     metav1.ObjectMeta{Name: "event-1", Namespace: "payments"},
		InvolvedObject: corev1.ObjectReference{UID: pod.UID, Kind: "Pod", Name: pod.Name},
		Type:           "Warning", Reason: "BackOff", Message: "TOKEN=secret-event", LastTimestamp: now,
	}
	event2 := event1.DeepCopy()
	event2.Name = "event-2"
	event2.LastTimestamp = metav1.NewTime(now.Add(-time.Minute))

	cfg := config.Default()
	cfg.Execution.DefaultProvider = "in_cluster"
	cfg.Kubernetes.AllowedNamespaces = []string{"payments"}
	cfg.Kubernetes.MaximumEvents = 1
	client := fake.NewSimpleClientset(deployment, replicaSet, pod, event1, event2)
	adapter := New(cfg, fakeProvider{client: client})
	result, _, err := adapter.Run(context.Background(), testManifest(), map[string]string{
		"namespace": "payments", "workload": "payments-api",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result["summary"] == "" {
		t.Fatal("expected deterministic summary")
	}
	pods := result["pods"].([]any)
	if len(pods) != 1 || !containsString(pods[0].(map[string]any)["diagnoses"].([]any), "CrashLoopBackOff") {
		t.Fatalf("unexpected pod mapping: %#v", pods)
	}
	findings := result["findings"].([]any)
	if !containsFinding(findings, "POD_CRASH_LOOP") {
		t.Fatalf("missing crash-loop finding: %#v", findings)
	}
	events := result["events"].([]any)
	if len(events) != 1 || strings.Contains(events[0].(map[string]any)["message"].(string), "secret-event") {
		t.Fatalf("event truncation/redaction failed: %#v", events)
	}
	truncated := result["truncated"].(map[string]any)
	if truncated["events"] != true {
		t.Fatalf("expected event truncation: %#v", truncated)
	}
	logs := result["logs"].([]any)
	if len(logs) != 1 || !strings.Contains(logs[0].(map[string]any)["content"].(string), "fake logs") {
		t.Fatalf("expected bounded Kubernetes log API result: %#v", logs)
	}
}

func TestAdapterRejectsNamespaceBeforeClient(t *testing.T) {
	cfg := config.Default()
	cfg.Kubernetes.AllowedNamespaces = []string{"payments"}
	adapter := New(cfg, fakeProvider{})
	_, _, err := adapter.Run(context.Background(), testManifest(), map[string]string{
		"namespace": "default", "workload": "payments-api",
	})
	if err == nil || !strings.Contains(err.Error(), "namespace not allowed") {
		t.Fatalf("expected namespace denial, got %v", err)
	}
}

func TestReadBounded(t *testing.T) {
	content, truncated, err := readBounded(bytes.NewBufferString("0123456789"), 5)
	if err != nil || !truncated || string(content) != "01234" {
		t.Fatalf("unexpected bounded read: %q %t %v", content, truncated, err)
	}
}

func TestPartialLogFailureForUnknownContainer(t *testing.T) {
	replicas := int32(1)
	controller := true
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "payments-api", Namespace: "payments", UID: "d"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas, Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "payments"}},
		},
	}
	rs := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{Name: "rs", Namespace: "payments", UID: "r", Labels: map[string]string{"app": "payments"}, OwnerReferences: []metav1.OwnerReference{{UID: "d", Controller: &controller}}},
		Spec:       appsv1.ReplicaSetSpec{Replicas: &replicas},
	}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "pod", Namespace: "payments", Labels: map[string]string{"app": "payments"}, OwnerReferences: []metav1.OwnerReference{{UID: "r", Controller: &controller}}},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "api"}}},
		Status:     corev1.PodStatus{Phase: corev1.PodPending, ContainerStatuses: []corev1.ContainerStatus{{Name: "api"}}},
	}
	cfg := config.Default()
	cfg.Kubernetes.AllowedNamespaces = []string{"payments"}
	adapter := New(cfg, fakeProvider{client: fake.NewSimpleClientset(deployment, rs, pod)})
	result, _, err := adapter.Run(context.Background(), testManifest(), map[string]string{
		"namespace": "payments", "workload": "payments-api", "container": "missing",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result["partialFailures"].([]any)) == 0 {
		t.Fatal("expected partial log failure")
	}
}

func testManifest() models.RunbookManifest {
	return models.RunbookManifest{ID: "k8s.release_diagnose", Kind: "k8s.release"}
}

func containsString(values []any, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func containsFinding(values []any, code string) bool {
	for _, value := range values {
		if value.(map[string]any)["code"] == code {
			return true
		}
	}
	return false
}
