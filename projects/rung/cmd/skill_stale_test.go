package cmd

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/duplicateguid/rung/projects/rung/internal/model"
	"github.com/duplicateguid/rung/projects/rung/internal/schemagen"
	"github.com/duplicateguid/rung/projects/rung/internal/skill"
)

// These tests keep the skill in step with the CLI and the request schema.

const fieldsHeading = "## Descriptor fields"

var (
	fencePattern = regexp.MustCompile("(?ms)^```(\\w*)\n(.*?)^```$")
	spanPattern  = regexp.MustCompile("`([^`\n]+)`")
	// snakeName is a word that reads as a field or enum value.
	snakeName = regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`)
	rowName   = regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\|(.*)$")
)

// codeOfSkill splits the skill into its fenced blocks by language, its inline code spans, and the other text.
func codeOfSkill() (fences map[string][]string, spans []string) {
	text := string(skill.Render(Version))
	fences = map[string][]string{}
	for _, m := range fencePattern.FindAllStringSubmatch(text, -1) {
		fences[m[1]] = append(fences[m[1]], m[2])
	}
	for _, m := range spanPattern.FindAllStringSubmatch(fencePattern.ReplaceAllString(text, ""), -1) {
		spans = append(spans, m[1])
	}
	return fences, spans
}

// checkCommand fails when a "rung ..." command line names a command, argument or flag the CLI does not have.
func checkCommand(t *testing.T, root *cobra.Command, line string) {
	t.Helper()
	line, _, _ = strings.Cut(line, "#")
	words := strings.Fields(line)[1:]
	cmd := root
	for len(words) > 0 && cmd.HasSubCommands() && !strings.HasPrefix(words[0], "-") {
		next, _, err := cmd.Find(words[:1])
		if err != nil || next == cmd {
			t.Errorf("%q: %s has no command %q", line, cmd.CommandPath(), words[0])
			return
		}
		cmd, words = next, words[1:]
	}
	for _, word := range words {
		name, isFlag := strings.CutPrefix(word, "--")
		if isFlag && cmd.Flags().Lookup(name) == nil && cmd.InheritedFlags().Lookup(name) == nil {
			t.Errorf("%q: %s has no flag --%s", line, cmd.CommandPath(), name)
		}
	}
}

func TestSkillCommandsExist(t *testing.T) {
	root := (&app{newGitHub: newGitHub}).newRoot(Streams{})
	fences, spans := codeOfSkill()
	lines := slices.Clone(spans)
	for _, block := range fences["sh"] {
		lines = append(lines, strings.Split(block, "\n")...)
	}
	checked := 0
	for _, line := range lines {
		if strings.HasPrefix(line, programName+" ") {
			checkCommand(t, root, line)
			checked++
		}
	}
	if checked < 10 {
		t.Errorf("only %d commands found: the test no longer reads the skill", checked)
	}
}

type schemaNode struct {
	Properties map[string]*schemaNode `json:"properties"`
	Defs       map[string]*schemaNode `json:"$defs"`
	Items      *schemaNode            `json:"items"`
	Enum       []string               `json:"enum"`
}

func readSchema(t *testing.T, name schemagen.Name) schemaNode {
	t.Helper()
	data, err := schemagen.Generate(name)
	if err != nil {
		t.Fatal(err)
	}
	var node schemaNode
	if err := json.Unmarshal(data, &node); err != nil {
		t.Fatal(err)
	}
	return node
}

// words adds every property name and enum value under n to set.
func (n *schemaNode) words(set map[string]bool) {
	if n == nil {
		return
	}
	for _, value := range n.Enum {
		set[value] = true
	}
	for name, p := range n.Properties {
		set[name] = true
		p.words(set)
	}
	for _, d := range n.Defs {
		d.words(set)
	}
	n.Items.words(set)
}

// values is the enum values of a property, or of its items.
func (n *schemaNode) values() []string {
	if n.Items != nil {
		return n.Items.Enum
	}
	return n.Enum
}

// fieldRows is the rows of the descriptor field table: field name to the rest of the row.
func fieldRows(t *testing.T) map[string]string {
	t.Helper()
	_, section, ok := strings.Cut(string(skill.Render(Version)), fieldsHeading)
	if !ok {
		t.Fatalf("the skill has no %q section", fieldsHeading)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	rows := map[string]string{}
	for _, m := range rowName.FindAllStringSubmatch(section, -1) {
		rows[m[1]] = m[2]
	}
	return rows
}

func TestSkillFieldTableMatchesTheRequestSchema(t *testing.T) {
	request := readSchema(t, schemagen.Request)
	rows := fieldRows(t)
	for name := range rows {
		if request.Properties[name] == nil {
			t.Errorf("the skill lists field %q, which the request schema does not have", name)
		}
	}
	for name, property := range request.Properties {
		row, ok := rows[name]
		if !ok {
			t.Errorf("the skill does not describe request field %q", name)
			continue
		}
		for _, value := range property.values() {
			if !strings.Contains(row, "`"+value+"`") {
				t.Errorf("field %q: the skill does not name the value %q", name, value)
			}
		}
	}
}

// TestSkillNamesExist catches a misspelled or removed field or value named anywhere in the skill.
func TestSkillNamesExist(t *testing.T) {
	known := map[string]bool{}
	// The config schema holds the names of the ladder's columns.
	for _, name := range []schemagen.Name{schemagen.Request, schemagen.Response, schemagen.Config} {
		node := readSchema(t, name)
		node.words(known)
	}
	_, spans := codeOfSkill()
	for _, span := range spans {
		if snakeName.MatchString(span) && !known[span] {
			t.Errorf("the skill names %q, which is in no schema", span)
		}
	}
}

func TestSkillExamplesDecode(t *testing.T) {
	fences, _ := codeOfSkill()
	if len(fences["json"]) == 0 {
		t.Fatal("the skill has no example descriptor")
	}
	for _, block := range fences["json"] {
		if _, _, err := model.DecodeDescriptors([]byte(block)); err != nil {
			t.Errorf("example %q: %v", block, err)
		}
	}
}
