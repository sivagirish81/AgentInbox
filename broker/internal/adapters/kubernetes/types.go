package kubernetes

import "time"

type KubernetesDiagnosticResult struct {
	Cluster         ClusterMetadata     `json:"cluster"`
	Namespace       string              `json:"namespace"`
	Workload        WorkloadSummary     `json:"workload"`
	ReplicaSets     []ReplicaSetSummary `json:"replicaSets"`
	Pods            []PodSummary        `json:"pods"`
	Events          []EventSummary      `json:"events"`
	Logs            []ContainerLog      `json:"logs,omitempty"`
	Findings        []Finding           `json:"findings"`
	Summary         string              `json:"summary"`
	Truncated       TruncationMetadata  `json:"truncated"`
	PartialFailures []PartialFailure    `json:"partialFailures,omitempty"`
	CollectedAt     time.Time           `json:"collectedAt"`
}

type ClusterMetadata struct {
	Provider string `json:"provider"`
}

type WorkloadSummary struct {
	Name                string             `json:"name"`
	UID                 string             `json:"uid"`
	Generation          int64              `json:"generation"`
	ObservedGeneration  int64              `json:"observedGeneration"`
	CreationTimestamp   time.Time          `json:"creationTimestamp"`
	DesiredReplicas     int32              `json:"desiredReplicas"`
	CurrentReplicas     int32              `json:"currentReplicas"`
	ReadyReplicas       int32              `json:"readyReplicas"`
	AvailableReplicas   int32              `json:"availableReplicas"`
	UpdatedReplicas     int32              `json:"updatedReplicas"`
	UnavailableReplicas int32              `json:"unavailableReplicas"`
	Strategy            string             `json:"strategy"`
	Selector            string             `json:"selector"`
	Revision            string             `json:"revision,omitempty"`
	Containers          []ContainerSummary `json:"containers"`
	Conditions          []ConditionSummary `json:"conditions"`
	RolloutStatus       string             `json:"rolloutStatus"`
}

type ContainerSummary struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type ConditionSummary struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type ReplicaSetSummary struct {
	Name              string    `json:"name"`
	Revision          string    `json:"revision,omitempty"`
	DesiredReplicas   int32     `json:"desiredReplicas"`
	ReadyReplicas     int32     `json:"readyReplicas"`
	AvailableReplicas int32     `json:"availableReplicas"`
	CreationTimestamp time.Time `json:"creationTimestamp"`
	Active            bool      `json:"active"`
}

type PodSummary struct {
	Name              string             `json:"name"`
	UID               string             `json:"uid"`
	Phase             string             `json:"phase"`
	NodeName          string             `json:"nodeName,omitempty"`
	StartTime         *time.Time         `json:"startTime,omitempty"`
	Ready             bool               `json:"ready"`
	DeletionTimestamp *time.Time         `json:"deletionTimestamp,omitempty"`
	RestartCount      int32              `json:"restartCount"`
	Images            []string           `json:"images"`
	Conditions        []ConditionSummary `json:"conditions"`
	ContainerStates   []ContainerState   `json:"containerStates"`
	Diagnoses         []string           `json:"diagnoses"`
}

type ContainerState struct {
	Name                  string `json:"name"`
	Ready                 bool   `json:"ready"`
	RestartCount          int32  `json:"restartCount"`
	WaitingReason         string `json:"waitingReason,omitempty"`
	TerminatedReason      string `json:"terminatedReason,omitempty"`
	LastTerminationReason string `json:"lastTerminationReason,omitempty"`
	ExitCode              int32  `json:"exitCode,omitempty"`
}

type EventSummary struct {
	Type               string    `json:"type"`
	Reason             string    `json:"reason"`
	Message            string    `json:"message"`
	InvolvedObject     string    `json:"involvedObject"`
	FirstTimestamp     time.Time `json:"firstTimestamp,omitempty"`
	LastTimestamp      time.Time `json:"lastTimestamp,omitempty"`
	Count              int32     `json:"count"`
	ReportingComponent string    `json:"reportingComponent,omitempty"`
}

type ContainerLog struct {
	Pod       string `json:"pod"`
	Container string `json:"container"`
	Previous  bool   `json:"previous"`
	Content   string `json:"content,omitempty"`
	Error     string `json:"error,omitempty"`
	Truncated bool   `json:"truncated"`
}

type Finding struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Resource string `json:"resource"`
	Message  string `json:"message"`
}

type TruncationMetadata struct {
	ReplicaSets bool `json:"replicaSets"`
	Pods        bool `json:"pods"`
	Events      bool `json:"events"`
	Logs        bool `json:"logs"`
}

type PartialFailure struct {
	Stage    string `json:"stage"`
	Resource string `json:"resource,omitempty"`
	Message  string `json:"message"`
}
