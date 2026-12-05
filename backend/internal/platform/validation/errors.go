// Package validation supplies locale-independent field errors alongside safe
// English diagnostics for existing API consumers.
package validation

type Field struct {
	Code    string         `json:"code"`
	Params  map[string]int `json:"params,omitempty"`
	Message string         `json:"-"`
}

type Fields map[string]Field

func (fields Fields) Legacy() map[string]string {
	if fields == nil {
		return nil
	}
	legacy := make(map[string]string, len(fields))
	for name, field := range fields {
		legacy[name] = field.Message
	}
	return legacy
}
