package claude

import (
	"regexp"
	"strings"

	"github.com/duplicateguid/rung/projects/rung/internal/audit"
)

// idToken is what a block id may look like at the start of a description.
var idToken = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*$`)

const (
	idSeparator = ":"
	// idTrail is punctuation trimmed from the end of an id, as audit.ParseKickoff does.
	idTrail = ".-_"
	digits  = "0123456789"
)

// blockID reads the block id of a spawn: the kickoff's block line, else the id prefix of its description.
func blockID(prompt, description string) (string, audit.BlockSource) {
	if id, source, ok := audit.ParseKickoff(prompt); ok {
		return id, source
	}
	if id, ok := descriptionID(description); ok {
		return id, audit.BlockFromDescription
	}
	return "", ""
}

// descriptionID reads an id from the first word of a description: "B2 ..." or "B2: ..." (a word with a digit), or
// "add-auth: ..." (a hyphenated word closed by a colon). Ordinary words are not ids.
func descriptionID(description string) (string, bool) {
	words := strings.Fields(description)
	if len(words) == 0 {
		return "", false
	}
	token, colon := strings.CutSuffix(words[0], idSeparator)
	token = strings.TrimRight(token, idTrail)
	if !idToken.MatchString(token) {
		return "", false
	}
	return token, strings.ContainsAny(token, digits) || (colon && strings.Contains(token, "-"))
}
