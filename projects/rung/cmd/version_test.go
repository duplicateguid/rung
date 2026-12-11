package cmd

import "testing"

func TestVersionLine(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{name: "development build", version: "dev", want: "rung dev"},
		{name: "release build", version: "1.2.3", want: "rung 1.2.3"},
	}
	original := Version
	t.Cleanup(func() { Version = original })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Version = tt.version
			if got := VersionLine(); got != tt.want {
				t.Errorf("VersionLine() = %q, want %q", got, tt.want)
			}
		})
	}
}
