package copilot

// object is a decoded JSON object. The logs are read generically so that a field of an unexpected type reads as
// absent instead of discarding the whole event.
type object = map[string]any

func obj(m object, key string) object {
	v, _ := m[key].(object)
	return v
}

func str(m object, key string) string {
	v, _ := m[key].(string)
	return v
}

func num(m object, key string) (float64, bool) {
	v, ok := m[key].(float64)
	return v, ok
}

func count(m object, key string) int64 {
	v, _ := num(m, key)
	return int64(v)
}

// firstStr returns the first non-empty string among the keys.
func firstStr(m object, keys ...string) string {
	for _, key := range keys {
		if v := str(m, key); v != "" {
			return v
		}
	}
	return ""
}
