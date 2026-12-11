package cmd

import (
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duplicateguid/rung/projects/rung/internal/rules"
)

const schemasDir = "../../../schemas"

func TestLadder(t *testing.T) {
	sandbox(t)
	got := runCLI("", "ladder")
	assertResult(t, got, 0)
	lines := strings.Split(strings.TrimSuffix(got.out, "\n"), "\n")
	if len(lines) != 10 || lines[0] != "| Profile | Name | Model family | Effort | Escalates to |" ||
		lines[9] != "| P4 | Reason | opus | high | human |" {
		t.Errorf("ladder = %q", got.out)
	}
	asJSON := runCLI("", "ladder", "--format", "json")
	rows := decode[[]map[string]string](t, asJSON.out)
	if len(rows) != 8 || rows[0]["model_family"] != "haiku" || rows[0]["escalates_to"] != "P2L" {
		t.Errorf("--format json = %q", asJSON.out)
	}
	if flagged := runCLI("", "ladder", "--json"); flagged.out != asJSON.out {
		t.Errorf("--json = %q", flagged.out)
	}
	plain := runCLI("", "ladder", "--fields", "profile,effort")
	if !strings.HasPrefix(plain.out, "PROFILE  EFFORT\nP0       low\n") {
		t.Errorf("--fields = %q", plain.out)
	}
	clamped := runCLI("", "ladder", "--rules",
		writeTemp(t, "r.yaml", "families:\n  haiku: {min_effort: medium, max_effort: max}\n"+
			"  mai: {min_effort: low, max_effort: max}\n  sonnet: {min_effort: low, max_effort: max}\n"+
			"  opus: {min_effort: low, max_effort: max}\n"))
	if !strings.Contains(clamped.out, "| P0 | Scout | haiku | medium | P2L |") {
		t.Errorf("clamped ladder = %q (%s)", clamped.out, clamped.errOut)
	}
	assertResult(t, runCLI("", "ladder", "--format", "yaml"), 2, "must be one of auto, markdown, json")
	assertResult(t, runCLI("", "ladder", "--format", "markdown", "--json"), 2, "conflicts")
	assertResult(t, runCLI("", "ladder", "--rules", "nope.yaml"), 2, "read rules")
}

func TestSchema(t *testing.T) {
	sandbox(t)
	for _, name := range []string{"request", "response", "config"} {
		t.Run(name, func(t *testing.T) {
			got := runCLI("", "schema", name)
			assertResult(t, got, 0)
			if want := read(t, filepath.Join(schemasDir, name+".schema.json")); got.out != want {
				t.Errorf("schema %s differs from schemas/", name)
			}
		})
	}
	title := runCLI("", "schema", "config", "--fields", "title")
	if want := `{"title":"rung config"}` + "\n"; title.out != want {
		t.Errorf("--fields = %q, want %q", title.out, want)
	}
	assertResult(t, runCLI("", "schema", "bogus"), 2, "allowed values: request, response, config")
	assertResult(t, runCLI("", "schema"), 2)
}

func TestConfigPathAndInit(t *testing.T) {
	home := sandbox(t)
	path := filepath.Join(home, ".config", "rung", "config.yaml")
	if got := runCLI("", "config", "path"); got.out != path+"\n" {
		t.Errorf("path = %q, want %q", got.out, path)
	}
	before := decode[configLocation](t, runCLI("", "config", "path", "--json").out)
	if before != (configLocation{Path: path}) {
		t.Errorf("path --json = %+v", before)
	}

	assertResult(t, runCLI("", "config", "init", "--fields", "nope"), 2, "unknown field")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a rejected init wrote the file: %v", err)
	}
	got := runCLI("", "config", "init")
	assertResult(t, got, 0)
	if got.out != path+"\n" {
		t.Errorf("init = %q", got.out)
	}
	header := "# yaml-language-server: $schema=https://raw.githubusercontent.com/duplicateguid/rung/main/" +
		"schemas/config.schema.json\n"
	if content := read(t, path); content != header+string(rules.DefaultYAML()) {
		t.Errorf("config file starts %q", content[:min(len(content), 200)])
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %v, %v", info.Mode(), err)
	}
	if _, err := rules.Load(path); err != nil {
		t.Errorf("the written config does not load: %v", err)
	}
	after := decode[configLocation](t, runCLI("", "config", "path", "--fields", "exists").out)
	if !after.Exists {
		t.Error("path does not report the file")
	}

	writeAt(t, path, "loop_cap: 9\n")
	assertResult(t, runCLI("", "config", "init"), 2, "already exists")
	if read(t, path) != "loop_cap: 9\n" {
		t.Error("init overwrote the file without --force")
	}
	assertResult(t, runCLI("", "config", "init", "--force", "--json"), 0)
	if !strings.HasPrefix(read(t, path), header) {
		t.Error("--force did not overwrite the file")
	}
}

func TestConfigHeaderForRelease(t *testing.T) {
	original := Version
	t.Cleanup(func() { Version = original })
	Version = "1.2.3"
	if got := string(configFile()); !strings.Contains(got, "/rung/v1.2.3/schemas/config.schema.json\n") {
		t.Errorf("header = %q", got[:200])
	}
}

func TestConfigErrors(t *testing.T) {
	home := sandbox(t)
	// A file where the config directory belongs.
	writeAt(t, filepath.Join(home, ".config", "rung"), "")
	assertResult(t, runCLI("", "config", "init"), 2, "config directory")
	assertResult(t, runCLI("", "config", "path"), 2, "user config")
	assertResult(t, runCLI("", "config", "show"), 2, "user config")

	home = sandbox(t)
	if err := os.MkdirAll(filepath.Join(home, ".config", "rung", "config.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	assertResult(t, runCLI("", "config", "init", "--force"), 2, "write the config file")
}

func TestConfigShow(t *testing.T) {
	home := sandbox(t)
	writeAt(t, filepath.Join(home, ".config", "rung", "config.yaml"), "loop_cap: 9\n")
	shown := runCLI("", "config", "show")
	assertResult(t, shown, 0)
	if !strings.Contains(shown.out, "loop_cap: 9\n") {
		t.Errorf("show = %q", shown.out)
	}
	// What show prints is a complete rules file.
	if _, err := rules.Load(writeTemp(t, "shown.yaml", shown.out)); err != nil {
		t.Errorf("the shown rules do not load: %v", err)
	}
	asJSON := decode[map[string]any](t, runCLI("", "config", "show", "--json").out)
	if asJSON["loop_cap"] != float64(9) {
		t.Errorf("show --json loop_cap = %v", asJSON["loop_cap"])
	}
	other := writeTemp(t, "r.yaml", "loop_cap: 4\n")
	got := runCLI("", "config", "show", "--rules", other, "--fields", "loop_cap")
	if want := `{"loop_cap":4}` + "\n"; got.out != want {
		t.Errorf("show --rules = %q, want %q", got.out, want)
	}
	assertResult(t, runCLI("", "config"), 0)
	assertResult(t, runCLI("", "config", "bogus"), 2, "unknown command")
}

// TestStyledTables covers the terminal table of ladder and table, and the formats that bypass it.
func TestStyledTables(t *testing.T) {
	sandbox(t)
	t.Setenv("NO_COLOR", "1")
	blocks := writeTemp(t, "blocks.json", "["+exploreBlock+"]")
	commands := map[string][]string{
		"ladder": {"ladder"},
		"table":  {"table", "--file", blocks},
	}
	headings := map[string]string{"ladder": "PROFILE  NAME", "table": "ID  PATTERN"}
	for name, args := range commands {
		piped := runOnTerminal(false, args...)
		assertResult(t, piped, 0)
		if !strings.HasPrefix(piped.out, "| ") {
			t.Errorf("%s piped = %q, want markdown", name, piped.out)
		}
		for _, tc := range []struct {
			label  string
			extra  []string
			prefix string
		}{
			{"auto", nil, headings[name]},
			{"explicit auto", []string{"--format", "auto"}, headings[name]},
			{"markdown", []string{"--format", "markdown"}, "| "},
			{"json", []string{"--format", "json"}, "["},
			{"--json", []string{"--json"}, "["},
		} {
			t.Run(name+"/"+tc.label, func(t *testing.T) {
				got := runOnTerminal(true, append(append([]string{}, args...), tc.extra...)...)
				assertResult(t, got, 0)
				if !strings.HasPrefix(got.out, tc.prefix) {
					t.Errorf("output = %q, want prefix %q", got.out, tc.prefix)
				}
			})
		}
	}
}

func TestWantsStyledTableOutsideATerminal(t *testing.T) {
	// The default check reads the real stream: a buffer is never a terminal.
	got := runCLI("", "ladder")
	if !strings.HasPrefix(got.out, "| Profile ") {
		t.Errorf("ladder = %q, want markdown", got.out)
	}
}

// TestHelpWording keeps every flag's help text starting with a word that reads well capitalised.
func TestHelpWording(t *testing.T) {
	sandbox(t)
	root := (&app{newGitHub: newGitHub}).newRoot(Streams{})
	var visit func(c *cobra.Command)
	visit = func(c *cobra.Command) {
		c.InheritedFlags().VisitAll(func(f *pflag.Flag) { checkUsage(t, c, f) })
		c.LocalFlags().VisitAll(func(f *pflag.Flag) { checkUsage(t, c, f) })
		for _, sub := range c.Commands() {
			visit(sub)
		}
	}
	visit(root)
}

func checkUsage(t *testing.T, c *cobra.Command, f *pflag.Flag) {
	t.Helper()
	first := strings.Fields(f.Usage + " ")[0]
	if strings.Contains(first, "-") || strings.Contains(first, ".") || first != strings.ToLower(first) {
		t.Errorf("%s --%s: usage %q starts with %q, which capitalises badly", c.CommandPath(), f.Name, f.Usage, first)
	}
}
