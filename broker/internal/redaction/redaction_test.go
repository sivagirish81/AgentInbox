package redaction

import (
	"strings"
	"testing"
)

func TestTextRedactsSensitivePatterns(t *testing.T) {
	tests := []string{
		"Authorization: Bearer abcdefghijklmnopqrstuvwxyz",
		"PASSWORD=super-secret",
		"api_key: sk-example-value",
		"postgres://user:password@database.example/app",
		"AKIAIOSFODNN7EXAMPLE",
		"eyJabcdefghijk.abcdefghijklmnop.abcdefghijklmnop",
		"-----BEGIN PRIVATE KEY-----\nsecret\n-----END PRIVATE KEY-----",
	}
	for _, input := range tests {
		if output := Text(input); !strings.Contains(output, "[REDACTED]") {
			t.Errorf("expected redaction for %q, got %q", input, output)
		}
	}
}

func TestValueRedactsNestedEventAndLogData(t *testing.T) {
	value := map[string]any{
		"events": []any{map[string]any{"message": "TOKEN=event-secret"}},
		"logs":   []any{map[string]any{"content": "password=log-secret"}},
	}
	output := Value(value).(map[string]any)
	encoded := output["events"].([]any)[0].(map[string]any)["message"].(string) +
		output["logs"].([]any)[0].(map[string]any)["content"].(string)
	if strings.Contains(encoded, "event-secret") || strings.Contains(encoded, "log-secret") {
		t.Fatalf("nested data was not redacted: %s", encoded)
	}
}
