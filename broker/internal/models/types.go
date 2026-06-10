package models

import "time"

type RunbookManifest struct {
	ID             string            `yaml:"id" json:"id"`
	Title          string            `yaml:"title" json:"title"`
	Kind           string            `yaml:"kind" json:"kind"`
	Description    string            `yaml:"description" json:"description"`
	RequiredInputs []string          `yaml:"required_inputs" json:"required_inputs"`
	OptionalInputs []string          `yaml:"optional_inputs" json:"optional_inputs"`
	Access         map[string]any    `yaml:"access" json:"access"`
	Execution      map[string]any    `yaml:"execution" json:"execution"`
	Output         map[string]any    `yaml:"output" json:"output"`
	Redaction      map[string]any    `yaml:"redaction" json:"redaction"`
	Metadata       map[string]string `yaml:"metadata,omitempty" json:"metadata,omitempty"`
}

type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobSucceeded JobStatus = "succeeded"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

type RequestedBy struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

type JobTarget struct {
	Namespace    string `json:"namespace,omitempty"`
	ResourceKind string `json:"resourceKind,omitempty"`
	ResourceName string `json:"resourceName,omitempty"`
}

type JobPolicy struct {
	ReadOnly         bool `json:"readOnly"`
	NamespaceAllowed bool `json:"namespaceAllowed"`
}

type Job struct {
	ID          string            `json:"id"`
	RunbookID   string            `json:"runbook_id"`
	Status      JobStatus         `json:"status"`
	Input       map[string]string `json:"input"`
	RequestedAt time.Time         `json:"requestedAt,omitempty"`
	StartedAt   time.Time         `json:"started_at"`
	FinishedAt  *time.Time        `json:"finished_at,omitempty"`
	CompletedAt *time.Time        `json:"completedAt,omitempty"`
	RequestedBy RequestedBy       `json:"requestedBy,omitempty"`
	RequestID   string            `json:"requestId,omitempty"`
	Provider    string            `json:"provider,omitempty"`
	Target      JobTarget         `json:"target,omitempty"`
	Policy      JobPolicy         `json:"policy,omitempty"`
	Summary     string            `json:"summary"`
	Result      map[string]any    `json:"result,omitempty"`
	Error       string            `json:"error,omitempty"`
	Logs        []string          `json:"logs"`
}

type ExecuteRunbookRequest struct {
	RunbookID string            `json:"runbook_id"`
	Input     map[string]string `json:"input"`
}

type ExecuteRunbookResponse struct {
	JobID     string `json:"job_id"`
	Status    string `json:"status"`
	Summary   string `json:"summary"`
	RequestID string `json:"request_id,omitempty"`
}
