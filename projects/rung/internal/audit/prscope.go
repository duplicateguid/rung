package audit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ReviewScope narrows a report to one pull request and groups its fix rounds. It is plain data, so the caller can
// fill it from whatever GitHub client it uses.
type ReviewScope struct {
	// Ref names the pull request (owner/repo#number) in the report.
	Ref string
	// Number is the pull request's number; a spawn prompt mentioning another number belongs to another PR.
	Number int
	// ReviewTimes are the submission times of the pull request's reviews.
	ReviewTimes []time.Time
	// MergedTexts is, per pull request merged into the head branch, its title, body and head branch joined.
	MergedTexts []string
}

// commentBlockID matches the id of a PR-comment (review-fix) block: R<digits>- or R_ prefixes, or "review fix".
var commentBlockID = regexp.MustCompile(`(?i)^R\d*[-_]|review[-_ ]?fix`)

// commentPhrase matches the PR-comment phrases of a kickoff. A preceding "no " or "not " negates the first two
// (checked in code, as RE2 has no look-behind).
var commentPhrase = regexp.MustCompile(`(?i)review comments|PR comments`)

// addressThreads matches "address ... threads" within six words.
var addressThreads = regexp.MustCompile(`(?i)\baddress\w*(?:\s+\S+){0,6}?\s+threads`)

var negations = []string{"no ", "not "}

// mentionsCommentPhrase reports whether a prompt asks to address PR comments.
func mentionsCommentPhrase(text string) bool {
	for _, at := range commentPhrase.FindAllStringIndex(text, -1) {
		// Lower only the prefix: lowering can change byte lengths (U+212A KELVIN SIGN becomes "k").
		before := strings.ToLower(text[:at[0]])
		if !slices.ContainsFunc(negations, func(n string) bool { return strings.HasSuffix(before, n) }) {
			return true
		}
	}
	return addressThreads.MatchString(text)
}

// isCommentBlock reports whether a block is a PR-comment round: by its id, or by what one of its kickoffs says.
func isCommentBlock(blockID string, spawns []SpawnRecord) bool {
	if commentBlockID.MatchString(blockID) {
		return true
	}
	return slices.ContainsFunc(spawns, func(s SpawnRecord) bool { return mentionsCommentPhrase(s.PromptExcerpt) })
}

// anyPRMention matches a pull request reference in a prompt: #<n> or /pull/<n>.
var anyPRMention = regexp.MustCompile(`(?:#|/pull/)(\d+)\b`)

// mentionsOtherPR reports whether the spawn's prompt names a pull request, and never this scope's.
func (sc *ReviewScope) mentionsOtherPR(s SpawnRecord) bool {
	matches := anyPRMention.FindAllStringSubmatch(s.PromptExcerpt, -1)
	if len(matches) == 0 {
		return false
	}
	own := strconv.Itoa(sc.Number)
	return !slices.ContainsFunc(matches, func(m []string) bool { return m[1] == own })
}

// allOtherPR reports whether every spawn names another pull request.
func (sc *ReviewScope) allOtherPR(spawns []SpawnRecord) bool {
	for _, s := range spawns {
		if !sc.mentionsOtherPR(s) {
			return false
		}
	}
	return true
}

// namedByMerged reports whether a merged block pull request names the block id.
func (sc *ReviewScope) namedByMerged(blockID string) bool {
	needle := strings.ToLower(blockID)
	return slices.ContainsFunc(sc.MergedTexts, func(t string) bool { return strings.Contains(strings.ToLower(t), needle) })
}

// ownsUndeclared reports whether an undeclared block's spawns belong to the pull request: a merged block pull
// request names it, or it is a fix round whose spawns do not all name another pull request.
func (sc *ReviewScope) ownsUndeclared(blockID string, spawns []SpawnRecord) bool {
	if sc.namedByMerged(blockID) {
		return true
	}
	return isCommentBlock(blockID, spawns) && !sc.allOtherPR(spawns)
}

// ownsDeclared reports whether a declared block belongs to the pull request: a merged block pull request names it,
// or it has spawns that do not all name another pull request. A session-less block is kept only when nothing was
// merged.
func (sc *ReviewScope) ownsDeclared(blockID string, spawns []SpawnRecord) bool {
	switch {
	case sc.namedByMerged(blockID):
		return true
	case len(spawns) > 0:
		return !sc.allOtherPR(spawns)
	}
	return len(sc.MergedTexts) == 0
}

// roundUnscoped labels the single fix round of a report without review times.
const roundUnscoped = "unscoped"

// roundOf is the number of reviews submitted at or before the spawn; without review times (or a spawn time) every
// spawn falls in one unscoped round.
func (sc *ReviewScope) roundOf(s SpawnRecord) string {
	if sc == nil || len(sc.ReviewTimes) == 0 || s.CreatedAt.IsZero() {
		return roundUnscoped
	}
	n := 0
	for _, t := range sc.ReviewTimes {
		if !t.After(s.CreatedAt) {
			n++
		}
	}
	return strconv.Itoa(n)
}

// compareRounds orders numbered rounds ascending and the unscoped round last.
func compareRounds(a, b string) int {
	ai, aErr := strconv.Atoi(a)
	bi, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return ai - bi
	case aErr == nil:
		return -1
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// firstToken is a block id up to its first hyphen.
func firstToken(id string) string {
	token, _, _ := strings.Cut(id, "-")
	return token
}

// resolveBlockID maps a spawn's block id to a declared id: the exact id, or the one declared id whose first token
// is the spawn id ("C1" names "C1-core"), or the spawn id's first token ("D1-docs" names "D1"). Several candidates
// leave the id unresolved and are returned.
func resolveBlockID(spawnID string, declared map[string]bool) (resolved string, ambiguous []string) {
	if declared[spawnID] {
		return spawnID, nil
	}
	var candidates []string
	for id := range declared {
		if firstToken(id) == spawnID {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) == 0 && strings.Contains(spawnID, "-") && declared[firstToken(spawnID)] {
		candidates = []string{firstToken(spawnID)}
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	slices.Sort(candidates)
	return "", candidates
}

// remapBlockIDs rewrites spawn block ids onto declared ids; ambiguous maps each unresolved id to its candidates.
func remapBlockIDs(spawns []SpawnRecord, declared map[string]bool) (out []SpawnRecord, ambiguous map[string][]string) {
	ambiguous = map[string][]string{}
	out = make([]SpawnRecord, 0, len(spawns))
	for _, s := range spawns {
		resolved, candidates := resolveBlockID(s.BlockID, declared)
		if len(candidates) > 0 {
			ambiguous[s.BlockID] = candidates
		}
		if resolved != "" {
			s.BlockID = resolved
		}
		out = append(out, s)
	}
	return out, ambiguous
}
