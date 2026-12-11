package env

import "testing"

func TestLookups(t *testing.T) {
	const value, on = "copilot", "1"
	t.Setenv(Target, value)
	fixed := Map(map[string]string{ClaudeCode: on})
	tests := []struct {
		name   string
		lookup Lookup
		key    string
		want   string
		wantOK bool
	}{
		{"nil reads the process", Or(nil), Target, value, true},
		{"process", OS, Target, value, true},
		{"map hit", Or(fixed), ClaudeCode, on, true},
		{"map miss", fixed, Target, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.lookup(tt.key)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("lookup(%s) = %q, %v, want %q, %v", tt.key, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
