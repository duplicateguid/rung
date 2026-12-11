package audit

import (
	"regexp"
	"strings"
)

// prCreateCommand is `gh pr create` in command position: at the start of a line or after a shell operator,
// optionally behind variable assignments or a keyword.
var prCreateCommand = regexp.MustCompile(
	"(?m)(?:^|[;&|({`])[ \\t]*(?:(?:then|do|else|time|exec|!|[A-Za-z_]\\w*=\\S*)[ \\t]+)*gh[ \\t]+pr[ \\t]+create(?:$|[\\s;&|)`])")

var heredocStart = regexp.MustCompile(`(?:^|[^<])<<-?[ \t]*["']?([A-Za-z_]\w*)`)

// invokesPRCreate reports whether a shell command runs `gh pr create`, as opposed to mentioning it in a quoted
// string, a comment or a here-document. It reads the common shell syntax, not all of it.
func invokesPRCreate(command string) bool {
	return prCreateCommand.MatchString(shellCode(stripHeredocs(command)))
}

// stripHeredocs removes the bodies of here-documents.
func stripHeredocs(command string) string {
	var kept []string
	until := ""
	for _, line := range strings.Split(command, "\n") {
		if until != "" {
			if strings.TrimSpace(line) == until {
				until = ""
			}
			continue
		}
		kept = append(kept, line)
		if m := heredocStart.FindStringSubmatch(line); m != nil {
			until = m[1]
		}
	}
	return strings.Join(kept, "\n")
}

// blank stands in for quoted text, so a quoted word stays a word.
const blank = '_'

// shellScanner blanks quoted text and comments. A $( ) substitution inside double quotes is code again.
type shellScanner struct {
	in  []rune
	out strings.Builder
	// open holds the unclosed quotes and parentheses, innermost last.
	open []rune
}

func shellCode(command string) string {
	s := &shellScanner{in: []rune(command)}
	for i := 0; i < len(s.in); i++ {
		switch s.top() {
		case '\'':
			s.singleQuoted(s.in[i])
		case '"':
			i = s.doubleQuoted(i)
		default:
			i = s.code(i)
		}
	}
	return s.out.String()
}

func (s *shellScanner) top() rune {
	if len(s.open) == 0 {
		return 0
	}
	return s.open[len(s.open)-1]
}

func (s *shellScanner) pop() { s.open = s.open[:len(s.open)-1] }

func (s *shellScanner) singleQuoted(r rune) {
	if r == '\'' {
		s.pop()
		return
	}
	s.out.WriteRune(blank)
}

// doubleQuoted consumes the rune at i, and returns the index of the last rune it consumed.
func (s *shellScanner) doubleQuoted(i int) int {
	switch r := s.in[i]; {
	case r == '\\':
		i++
	case r == '"':
		s.pop()
		return i
	case r == '$' && s.next(i) == '(':
		s.open = append(s.open, '(')
		s.out.WriteRune('(')
		return i + 1
	}
	s.out.WriteRune(blank)
	return i
}

// code consumes the unquoted rune at i, and returns the index of the last rune it consumed.
func (s *shellScanner) code(i int) int {
	r := s.in[i]
	switch r {
	case '\\':
		return s.escaped(i)
	case '#':
		if i == 0 || strings.ContainsRune(" \t\n;", s.in[i-1]) {
			return s.comment(i)
		}
	case '\'', '"':
		s.open = append(s.open, r)
		s.out.WriteRune(blank)
		return i
	case '(':
		s.open = append(s.open, r)
	case ')':
		if s.top() == '(' {
			s.pop()
		}
	}
	s.out.WriteRune(r)
	return i
}

// escaped handles a backslash: a line continuation joins the lines, anything else is a literal.
func (s *shellScanner) escaped(i int) int {
	if s.next(i) == '\n' {
		s.out.WriteRune(' ')
	} else {
		s.out.WriteRune(blank)
	}
	return i + 1
}

// comment skips to the end of the line, keeping the newline.
func (s *shellScanner) comment(i int) int {
	for i+1 < len(s.in) && s.in[i+1] != '\n' {
		i++
	}
	return i
}

func (s *shellScanner) next(i int) rune {
	if i+1 < len(s.in) {
		return s.in[i+1]
	}
	return 0
}
