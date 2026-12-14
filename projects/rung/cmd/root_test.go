package cmd

import (
	"path/filepath"
	"testing"
)

// TestCompletionDest checks that an update rewrites the completion file install.sh writes, at
// ~/.config/rung/rung.completion, and follows XDG_CONFIG_HOME when it is set.
func TestCompletionDest(t *testing.T) {
	cases := []struct {
		name string
		xdg  string
		want func(home string) string
	}{
		{
			name: "install.sh path",
			xdg:  "",
			want: func(home string) string {
				return filepath.Join(home, ".config", programName, programName+completionSuffix)
			},
		},
		{
			name: "xdg config home",
			xdg:  "xdg",
			want: func(home string) string { return filepath.Join(home, "xdg", programName, programName+completionSuffix) },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", "")
			if tc.xdg != "" {
				t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, tc.xdg))
			}
			got := (&app{}).updateOptions().CompletionDest()
			if want := tc.want(home); got != want {
				t.Errorf("update completion destination = %q, want %q", got, want)
			}
		})
	}
}

// TestUpdateOptionsKeepRepo checks that the update options still point at the release repo and the updater.
func TestUpdateOptionsKeepRepo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	opts := (&app{}).updateOptions()
	if opts.Repo != releaseRepo {
		t.Errorf("Repo = %q, want %q", opts.Repo, releaseRepo)
	}
	if opts.CompletionDest == nil {
		t.Fatal("CompletionDest is nil")
	}
}
