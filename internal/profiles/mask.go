package profiles

import (
	"reflect"
	"strings"
)

// SecretField names (case-insensitive) that must be masked in API and logs.
var SecretFieldNames = map[string]struct{}{
	"password":  {},
	"pass":      {},
	"hashes":    {},
	"vkhashes":  {},
	"vk":        {},
	"hash":      {},
	"cookie":    {},
	"cookies":   {},
	"token":     {},
	"secret":    {},
	"csrftoken": {},
}

const Mask = "********"

func IsSecretField(name string) bool {
	_, ok := SecretFieldNames[strings.ToLower(name)]
	return ok
}

func MaskString(s string) string {
	if s == "" {
		return ""
	}
	return Mask
}

func MaskList(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, v := range in {
		if v == "" {
			out[i] = ""
		} else {
			out[i] = Mask
		}
	}
	return out
}

// MaskValue walks maps/slices produced from JSON and masks secret keys.
func MaskValue(v any) any {
	return maskValue(v, false)
}

func maskValue(v any, parentSecret bool) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = maskValue(val, IsSecretField(k))
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = maskValue(val, parentSecret)
		}
		return out
	case []string:
		if parentSecret {
			return MaskList(t)
		}
		return t
	case string:
		if parentSecret {
			return MaskString(t)
		}
		return t
	default:
		if parentSecret && v != nil && reflect.ValueOf(v).Kind() == reflect.String {
			return MaskString(reflect.ValueOf(v).String())
		}
		return v
	}
}

// MaskText redacts obvious secret patterns in log lines (password=/pass= query).
func MaskText(s string) string {
	lowers := []string{"password=", "pass=", "hashes=", "token=", "secret="}
	out := s
	// crude but safe redaction of query-style secrets
	for _, key := range lowers {
		out = redactKey(out, key)
	}
	return out
}

func redactKey(s, key string) string {
	var b strings.Builder
	lower := strings.ToLower
	src := s
	keyl := lower(key)
	for {
		idx := strings.Index(lower(src), keyl)
		if idx < 0 {
			b.WriteString(src)
			break
		}
		b.WriteString(src[:idx+len(key)])
		src = src[idx+len(key):]
		end := strings.IndexAny(src, "& \t\n\"'")
		if end < 0 {
			if src != "" {
				b.WriteString(Mask)
			}
			break
		}
		if src[:end] != "" {
			b.WriteString(Mask)
		}
		src = src[end:]
	}
	return b.String()
}
