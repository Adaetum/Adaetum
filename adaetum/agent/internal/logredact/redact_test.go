package logredact

import "testing"

func TestRedact(t *testing.T) {
	tests := []struct{ in, want string }{
		{"password=abc", "password=[redacted]"},
		{"API_KEY: xyz", "API_KEY: [redacted]"},
		{"Authorization: Bearer abc.def", "Authorization: [redacted]"},
		{"Bearer abc.def", "Bearer [redacted]"},
		{"Basic YWJjZA==", "Basic [redacted]"},
		{"https://user:pass@example.com/x", "https://[redacted]@example.com/x"},
		{"?access_token=abc&ok=yes", "?access_token=[redacted]&ok=yes"},
		{"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.signature", "[redacted]"},
		{"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----", "[redacted]"},
		{"password_policy: strict tokenizer https://example.com", "password_policy: strict tokenizer https://example.com"},
	}
	for _, tt := range tests {
		if got := Redact(tt.in); got != tt.want {
			t.Errorf("Redact(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
