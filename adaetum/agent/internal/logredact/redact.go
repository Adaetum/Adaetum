// Package logredact applies best-effort credential masking to log lines.
package logredact

import (
	"regexp"
	"strings"
)

var (
	credential  = regexp.MustCompile(`(?i)\b(password|passwd|pwd|token|secret|api[_-]?key|apikey|authorization|credential|private[_-]?key)(\s*[:=]\s*)([^\s,;]+)`)
	bearer      = regexp.MustCompile(`(?i)\b(Bearer)\s+[A-Za-z0-9._~+/=-]+`)
	basic       = regexp.MustCompile(`(?i)\b(Basic)\s+[A-Za-z0-9+/=]+`)
	urlUser     = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/@\s:]+:[^/@\s]+@`)
	querySecret = regexp.MustCompile(`(?i)([?&](?:token|access_token|password|api_key)=)[^&#\s]+`)
	jwt         = regexp.MustCompile(`\b[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`)
	pem         = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	authBearer  = regexp.MustCompile(`(?i)(authorization\s*:\s*)Bearer\s+[A-Za-z0-9._~+/=-]+`)
)

// Redact masks credential-looking values without claiming to detect every secret.
func Redact(line string) string {
	line = pem.ReplaceAllString(line, "[redacted]")
	line = authBearer.ReplaceAllString(line, `${1}[redacted]`)
	line = bearer.ReplaceAllString(line, `${1} [redacted]`)
	line = basic.ReplaceAllString(line, `${1} [redacted]`)
	line = credential.ReplaceAllString(line, `${1}${2}[redacted]`)
	line = urlUser.ReplaceAllString(line, `${1}[redacted]@`)
	line = querySecret.ReplaceAllString(line, `${1}[redacted]`)
	line = jwt.ReplaceAllStringFunc(line, func(s string) string {
		if strings.Count(s, ".") == 2 {
			return "[redacted]"
		}
		return s
	})
	return line
}
