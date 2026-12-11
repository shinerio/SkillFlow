package json5util

import (
	"bytes"
	"fmt"
)

// NormalizeToJSON strips // and /* */ comments outside JSON string literals
// and removes trailing commas before '}' or ']', producing standard RFC 8259 JSON.
func NormalizeToJSON(src []byte) ([]byte, error) {
	// Strip UTF-8 BOM if present.
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF})

	out := make([]byte, 0, len(src))
	inString := false
	escaped := false

	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}

		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}

		if ch == '/' && i+1 < len(src) {
			next := src[i+1]
			if next == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' && src[i] != '\r' {
					i++
				}
				if i < len(src) {
					out = append(out, src[i])
				}
				continue
			}
			if next == '*' {
				i += 2
				closed := false
				for i+1 < len(src) {
					if src[i] == '*' && src[i+1] == '/' {
						i++
						closed = true
						break
					}
					if src[i] == '\n' || src[i] == '\r' {
						out = append(out, src[i])
					}
					i++
				}
				if !closed {
					return nil, fmt.Errorf("unterminated block comment in JSON5")
				}
				continue
			}
		}

		out = append(out, ch)
	}

	if inString {
		return nil, fmt.Errorf("unterminated string literal in JSON")
	}

	return stripTrailingCommas(out), nil
}

func stripTrailingCommas(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inString := false
	escaped := false

	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < len(src) && isJSONSpace(src[j]) {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
		}
		out = append(out, ch)
	}
	return out
}

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
