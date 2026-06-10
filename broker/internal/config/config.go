package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server     ServerConfig     `yaml:"server"`
	Runbooks   RunbooksConfig   `yaml:"runbooks"`
	Store      StoreConfig      `yaml:"store"`
	Auth       AuthConfig       `yaml:"auth"`
	Execution  ExecutionConfig  `yaml:"execution"`
	Kubernetes KubernetesConfig `yaml:"kubernetes"`
	Security   SecurityConfig   `yaml:"security"`
	Teleport   TeleportConfig   `yaml:"teleport"`

	// Legacy keys remain accepted for local configurations created before v0.1.
	ListenAddress string `yaml:"listen_address,omitempty"`
	RunbooksDir   string `yaml:"runbooks_dir,omitempty"`
	StorePath     string `yaml:"store_path,omitempty"`
}

type ServerConfig struct {
	ListenAddress string `yaml:"listenAddress"`
}

type RunbooksConfig struct {
	Directory string `yaml:"directory"`
}

type StoreConfig struct {
	Type string `yaml:"type"`
	Path string `yaml:"path"`
}

type AuthConfig struct {
	Enabled  bool   `yaml:"enabled"`
	TokenEnv string `yaml:"tokenEnv"`
}

type ExecutionConfig struct {
	DefaultProvider string `yaml:"defaultProvider"`
	Workers         int    `yaml:"workers"`
	QueueSize       int    `yaml:"queueSize"`
	JobTimeout      string `yaml:"jobTimeout"`
}

type KubernetesConfig struct {
	AllowedNamespaces     []string `yaml:"allowedNamespaces"`
	AllowAllNamespaces    bool     `yaml:"allowAllNamespaces"`
	RequestTimeout        string   `yaml:"requestTimeout"`
	LogTailLines          int64    `yaml:"logTailLines"`
	MaximumPods           int      `yaml:"maximumPods"`
	MaximumReplicaSets    int      `yaml:"maximumReplicaSets"`
	MaximumEvents         int      `yaml:"maximumEvents"`
	MaximumLogBytesPerPod int64    `yaml:"maximumLogBytesPerPod"`
	QPS                   float32  `yaml:"qps"`
	Burst                 int      `yaml:"burst"`
}

type SecurityConfig struct {
	ReadOnly     bool `yaml:"readOnly"`
	RedactOutput bool `yaml:"redactOutput"`
}

type TeleportConfig struct {
	Enabled bool `yaml:"enabled"`
}

func Default() Config {
	return Config{
		Server:   ServerConfig{ListenAddress: ":8080"},
		Runbooks: RunbooksConfig{Directory: filepath.Join("..", "runbooks")},
		Store: StoreConfig{
			Type: "json",
			Path: filepath.Join("..", "tmp", "jobs.json"),
		},
		Auth: AuthConfig{
			Enabled:  false,
			TokenEnv: "TELECLAW_API_TOKEN",
		},
		Execution: ExecutionConfig{
			DefaultProvider: "mock",
			Workers:         2,
			QueueSize:       32,
			JobTimeout:      "2m",
		},
		Kubernetes: KubernetesConfig{
			AllowedNamespaces:     []string{"default"},
			RequestTimeout:        "20s",
			LogTailLines:          100,
			MaximumPods:           20,
			MaximumReplicaSets:    20,
			MaximumEvents:         50,
			MaximumLogBytesPerPod: 65536,
			QPS:                   5,
			Burst:                 10,
		},
		Security: SecurityConfig{
			ReadOnly:     true,
			RedactOutput: true,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if err := cfg.Validate(); err != nil {
				return Config{}, err
			}
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	cfg.applyLegacy()
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config: %w", err)
	}
	return cfg, nil
}

func (c *Config) applyLegacy() {
	if strings.TrimSpace(c.ListenAddress) != "" {
		c.Server.ListenAddress = c.ListenAddress
	}
	if strings.TrimSpace(c.RunbooksDir) != "" {
		c.Runbooks.Directory = c.RunbooksDir
	}
	if strings.TrimSpace(c.StorePath) != "" {
		c.Store.Path = c.StorePath
	}
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Server.ListenAddress) == "" {
		return fmt.Errorf("server.listenAddress is required")
	}
	if strings.TrimSpace(c.Runbooks.Directory) == "" {
		return fmt.Errorf("runbooks.directory is required")
	}
	if c.Store.Type != "json" {
		return fmt.Errorf("store.type must be json")
	}
	if strings.TrimSpace(c.Store.Path) == "" {
		return fmt.Errorf("store.path is required")
	}
	if c.Auth.Enabled && strings.TrimSpace(c.Auth.TokenEnv) == "" {
		return fmt.Errorf("auth.tokenEnv is required when authentication is enabled")
	}
	if c.Execution.Workers < 1 || c.Execution.Workers > 64 {
		return fmt.Errorf("execution.workers must be between 1 and 64")
	}
	if c.Execution.QueueSize < 1 || c.Execution.QueueSize > 10000 {
		return fmt.Errorf("execution.queueSize must be between 1 and 10000")
	}
	if _, err := positiveDuration(c.Execution.JobTimeout, "execution.jobTimeout"); err != nil {
		return err
	}
	if _, err := positiveDuration(c.Kubernetes.RequestTimeout, "kubernetes.requestTimeout"); err != nil {
		return err
	}
	if len(c.Kubernetes.AllowedNamespaces) == 0 && !c.Kubernetes.AllowAllNamespaces {
		return fmt.Errorf("kubernetes.allowedNamespaces must not be empty unless allowAllNamespaces is explicitly enabled")
	}
	seen := map[string]struct{}{}
	for _, namespace := range c.Kubernetes.AllowedNamespaces {
		namespace = strings.TrimSpace(namespace)
		if namespace == "" {
			return fmt.Errorf("kubernetes.allowedNamespaces must not contain empty values")
		}
		if _, ok := seen[namespace]; ok {
			return fmt.Errorf("duplicate allowed namespace %q", namespace)
		}
		seen[namespace] = struct{}{}
	}
	if c.Kubernetes.LogTailLines < 1 || c.Kubernetes.LogTailLines > 5000 {
		return fmt.Errorf("kubernetes.logTailLines must be between 1 and 5000")
	}
	if c.Kubernetes.MaximumPods < 1 || c.Kubernetes.MaximumPods > 500 {
		return fmt.Errorf("kubernetes.maximumPods must be between 1 and 500")
	}
	if c.Kubernetes.MaximumReplicaSets < 1 || c.Kubernetes.MaximumReplicaSets > 500 {
		return fmt.Errorf("kubernetes.maximumReplicaSets must be between 1 and 500")
	}
	if c.Kubernetes.MaximumEvents < 1 || c.Kubernetes.MaximumEvents > 1000 {
		return fmt.Errorf("kubernetes.maximumEvents must be between 1 and 1000")
	}
	if c.Kubernetes.MaximumLogBytesPerPod < 1024 || c.Kubernetes.MaximumLogBytesPerPod > 10*1024*1024 {
		return fmt.Errorf("kubernetes.maximumLogBytesPerPod must be between 1024 and 10485760")
	}
	if c.Kubernetes.QPS <= 0 || c.Kubernetes.QPS > 100 {
		return fmt.Errorf("kubernetes.qps must be greater than 0 and at most 100")
	}
	if c.Kubernetes.Burst < 1 || c.Kubernetes.Burst > 200 {
		return fmt.Errorf("kubernetes.burst must be between 1 and 200")
	}
	if !c.Security.ReadOnly {
		return fmt.Errorf("security.readOnly must be true in TeleClaw v0.1")
	}
	return nil
}

func (c Config) RequestTimeout() time.Duration {
	d, _ := time.ParseDuration(c.Kubernetes.RequestTimeout)
	return d
}

func (c Config) JobTimeout() time.Duration {
	d, _ := time.ParseDuration(c.Execution.JobTimeout)
	return d
}

func (c Config) NamespaceAllowed(namespace string) bool {
	if c.Kubernetes.AllowAllNamespaces {
		return true
	}
	for _, allowed := range c.Kubernetes.AllowedNamespaces {
		if namespace == allowed {
			return true
		}
	}
	return false
}

func positiveDuration(raw, field string) (time.Duration, error) {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s is invalid: %w", field, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be positive", field)
	}
	return d, nil
}
