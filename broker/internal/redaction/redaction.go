package redaction

import (
	"regexp"
)

var rules = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bauthorization\s*:\s*bearer\s+[^\s]+`),
	regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{12,}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`(?s)-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----.*?-----END (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)\b(password|passwd|pwd|token|api[_-]?key|secret)\s*[:=]\s*("[^"]*"|'[^']*'|[^\s,;]+)`),
	regexp.MustCompile(`(?i)\b[A-Z0-9_]*(PASSWORD|TOKEN|API_KEY|SECRET)[A-Z0-9_]*=("[^"]*"|'[^']*'|[^\s]+)`),
	regexp.MustCompile(`(?i)\b(?:postgres(?:ql)?|mysql|mongodb(?:\+srv)?|redis|amqp)://[^:\s/@]+:[^@\s/]+@`),
	regexp.MustCompile(`\b[a-z0-9]{6}\.[a-z0-9]{16}\b`),
}

func Text(input string) string {
	out := input
	for _, rule := range rules {
		out = rule.ReplaceAllString(out, "[REDACTED]")
	}
	return out
}

func Logs(lines []string) []string {
	redacted := make([]string, 0, len(lines))
	for _, line := range lines {
		redacted = append(redacted, Text(line))
	}
	return redacted
}

func Value(value any) any {
	switch v := value.(type) {
	case string:
		return Text(v)
	case []string:
		return Logs(v)
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = Value(v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = Value(item)
		}
		return out
	default:
		return value
	}
}
