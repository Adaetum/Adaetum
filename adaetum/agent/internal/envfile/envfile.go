// Package envfile reads the KEY=value files first boot is configured with, without a shell.
//
// Two writers produce them: the kickstart (KEY="value") and the runtime payload builder,
// which escapes every value with bash's printf %q (plain\ text, $'line\nbreak'). The
// scripts read both by sourcing them; the agent must get exactly the same values, or a
// passphrase with a space in it works in one phase and not in another.
//
// Nothing is expanded: a $ or a backtick is an ordinary character, so a value can never run
// anything. An error names the line number only, because the line itself may be a secret.
package envfile

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var keyName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Parse returns the file's settings. When a key appears twice the last one wins, as it does
// when a shell reads the file.
func Parse(data []byte) (map[string]string, error) {
	out := map[string]string{}
	for i, raw := range strings.Split(string(data), "\n") {
		// Only the front is trimmed: a trailing space can be part of an escaped value.
		line := strings.TrimLeft(strings.TrimSuffix(raw, "\r"), " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, rest, found := strings.Cut(line, "=")
		if !found || !keyName.MatchString(key) {
			return nil, fmt.Errorf("line %d is not a comment or KEY=value", i+1)
		}
		value, err := unquote(rest)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		out[key] = value
	}
	return out, nil
}

// unquote reads one shell word.
func unquote(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ' ' || c == '\t':
			rest := strings.TrimSpace(s[i:])
			if rest == "" || strings.HasPrefix(rest, "#") {
				return b.String(), nil
			}
			return "", fmt.Errorf("the value has unquoted spaces")
		case c == '\\':
			if i+1 >= len(s) {
				return "", fmt.Errorf("the value ends in a backslash")
			}
			b.WriteByte(s[i+1])
			i += 2
		case c == '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return "", fmt.Errorf("a quote is not closed")
			}
			b.WriteString(s[i+1 : i+1+end])
			i += end + 2
		case c == '"':
			next, err := doubleQuoted(&b, s, i+1)
			if err != nil {
				return "", err
			}
			i = next
		case c == '$' && i+1 < len(s) && s[i+1] == '\'':
			next, err := ansiQuoted(&b, s, i+2)
			if err != nil {
				return "", err
			}
			i = next
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

// doubleQuoted reads "..." from just after the opening quote and returns the index after the
// closing one. Inside, a backslash escapes only the characters the shell gives meaning to.
func doubleQuoted(b *strings.Builder, s string, i int) (int, error) {
	for ; i < len(s); i++ {
		switch {
		case s[i] == '"':
			return i + 1, nil
		case s[i] == '\\' && i+1 < len(s) && strings.IndexByte("$`\"\\", s[i+1]) >= 0:
			i++
			b.WriteByte(s[i])
		default:
			b.WriteByte(s[i])
		}
	}
	return 0, fmt.Errorf("a quote is not closed")
}

var ansiEscapes = map[byte]byte{
	'a': 7, 'b': 8, 't': 9, 'n': 10, 'v': 11, 'f': 12, 'r': 13, 'e': 27, 'E': 27,
	'\\': '\\', '\'': '\'', '"': '"', '?': '?',
}

// ansiQuoted reads $'...', the form printf %q uses for control and non-ASCII characters.
func ansiQuoted(b *strings.Builder, s string, i int) (int, error) {
	for i < len(s) {
		if s[i] == '\'' {
			return i + 1, nil
		}
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i++; i >= len(s) {
			break
		}
		if plain, ok := ansiEscapes[s[i]]; ok {
			b.WriteByte(plain)
			i++
			continue
		}
		base, start, most := 8, i, 3
		if s[i] == 'x' {
			base, start, most = 16, i+1, 2
		}
		end := start
		for end < len(s) && end-start < most {
			if _, err := strconv.ParseUint(s[end:end+1], base, 8); err != nil {
				break
			}
			end++
		}
		code, err := strconv.ParseUint(s[start:end], base, 16)
		if err != nil {
			return 0, fmt.Errorf("the value has an escape this cannot read")
		}
		b.WriteByte(byte(code))
		i = end
	}
	return 0, fmt.Errorf("a quote is not closed")
}
