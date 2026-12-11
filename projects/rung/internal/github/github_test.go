package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

const (
	testHead       = "feat/x"
	testBase       = "main"
	testMarker     = "<!-- marker -->"
	getPull        = "GET /repos/o/r/pulls/5"
	getRepo        = "GET /repos/o/r"
	getProtection  = "GET /repos/o/r/branches/main/protection/required_status_checks"
	getRules       = "GET /repos/o/r/rules/branches/main"
	getOpenPulls   = "GET /repos/o/r/pulls?state=open&base=feat/x"
	getClosedPulls = "GET /repos/o/r/pulls?state=closed&base=feat/x"
	getUser        = "GET /user"
	getReviews     = "GET /repos/o/r/pulls/5/reviews"
	getComments    = "GET /repos/o/r/issues/5/comments"
	postComment    = "POST /repos/o/r/issues/5/comments"
	patchComment   = "PATCH /repos/o/r/issues/comments/42"
	keyPullQuery   = "graphql pull"
	keyThreads     = "graphql threads"
	goodCheck      = `{"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":"SUCCESS"}`
)

var testRef = PRRef{Owner: "o", Repo: "r", Number: 5}

type reply struct {
	status int
	body   string
}

func ok(body string) reply { return reply{status: http.StatusOK, body: body} }

// fakeGitHub answers each request from the queue for its key; the last reply of a queue repeats.
type fakeGitHub struct {
	t       *testing.T
	replies map[string][]reply
	writes  map[string]string
	// afters records, per GraphQL key, the cursor of every request.
	afters map[string][]string
}

func (f *fakeGitHub) key(req *http.Request, body string) string {
	path := strings.TrimPrefix(req.URL.Path, "/api/v3")
	if path == "/graphql" {
		return f.graphQLKey(body)
	}
	key := req.Method + " " + path
	if state := req.URL.Query().Get("state"); state != "" {
		key += "?state=" + state + "&base=" + req.URL.Query().Get("base")
	}
	return key
}

// graphQLKey checks that the query names the pull request under test and records its cursor.
func (f *fakeGitHub) graphQLKey(body string) string {
	var request struct {
		Query     string `json:"query"`
		Variables struct {
			Owner, Name, After string
			Number             int
		} `json:"variables"`
	}
	if err := json.Unmarshal([]byte(body), &request); err != nil {
		f.t.Errorf("GraphQL request: %v", err)
	}
	v := request.Variables
	if got := (PRRef{Owner: v.Owner, Repo: v.Name, Number: v.Number}); got != testRef {
		f.t.Errorf("GraphQL variables name %v, want %v", got, testRef)
	}
	key := keyPullQuery
	if strings.Contains(request.Query, "reviewThreads") {
		key = keyThreads
	}
	f.afters[key] = append(f.afters[key], v.After)
	return key
}

func (f *fakeGitHub) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	key := f.key(req, string(body))
	if req.Method != http.MethodGet {
		f.writes[key] = string(body)
	}
	queue := f.replies[key]
	if len(queue) == 0 {
		f.t.Errorf("unexpected request %q", key)
		queue = []reply{{status: http.StatusInternalServerError, body: "{}"}}
	}
	if len(queue) > 1 {
		f.replies[key] = queue[1:]
	}
	return &http.Response{
		StatusCode: queue[0].status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(queue[0].body)),
		Request:    req,
	}, nil
}

func newTestClient(t *testing.T, replies map[string][]reply) (*Client, *fakeGitHub) {
	t.Helper()
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	fake := &fakeGitHub{t: t, replies: replies, writes: map[string]string{}, afters: map[string][]string{}}
	client, err := New(api.ClientOptions{Host: "github.com", AuthToken: "test-token", Transport: fake})
	if err != nil {
		t.Fatal(err)
	}
	return client, fake
}

func pullReply(state string, draft bool, next string, checks ...string) reply {
	return ok(`{"data":{"repository":{"pullRequest":{"state":"` + state + `","isDraft":` + strconv.FormatBool(draft) +
		`,"headRefName":"` + testHead + `","baseRefName":"` + testBase + `","commits":{"nodes":[{"commit":` +
		`{"statusCheckRollup":{"contexts":{"pageInfo":{"hasNextPage":` + strconv.FormatBool(next != "") +
		`,"endCursor":"` + next + `"},"nodes":[` + strings.Join(checks, ",") + `]}}}}]}}}}}`)
}

func threadsReply(next string, resolved ...bool) reply {
	nodes := make([]string, len(resolved))
	for i, r := range resolved {
		nodes[i] = `{"isResolved":` + strconv.FormatBool(r) + `}`
	}
	return ok(`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":` +
		strconv.FormatBool(next != "") + `,"endCursor":"` + next + `"},"nodes":[` + strings.Join(nodes, ",") +
		`]}}}}}`)
}

func readyReplies() map[string][]reply {
	return map[string][]reply{
		keyPullQuery:  {pullReply(stateOpen, false, "", goodCheck)},
		keyThreads:    {threadsReply("", true)},
		getProtection: {{status: http.StatusNotFound, body: `{"message":"Branch not protected"}`}},
		getRules:      {ok(`[]`)},
		getOpenPulls:  {ok(`[]`)},
	}
}

func TestNotReadyReasons(t *testing.T) {
	tests := []struct {
		name    string
		replies map[string][]reply
		want    []string
	}{
		{name: "ready"},
		{
			name:    "closed draft",
			replies: map[string][]reply{keyPullQuery: {pullReply("MERGED", true, "", goodCheck)}},
			want:    []string{"PR is MERGED, not OPEN", "PR is a draft"},
		},
		{
			name: "checks across pages",
			replies: map[string][]reply{keyPullQuery: {
				pullReply(stateOpen, false, "c1",
					`{"__typename":"CheckRun","name":"t","status":"COMPLETED","conclusion":"FAILURE"}`,
					`{"__typename":"CheckRun","name":"s","status":"COMPLETED","conclusion":"SKIPPED"}`,
					`{"__typename":"CheckRun","name":"p","status":"IN_PROGRESS"}`),
				pullReply(stateOpen, false, "",
					`{"__typename":"StatusContext","context":"c","state":"ERROR"}`,
					`{"__typename":"StatusContext","context":"d","state":"EXPECTED"}`,
					`{"__typename":"StatusContext","context":"e","state":"SUCCESS"}`,
					`{"__typename":"CheckRun","status":"QUEUED"}`),
			}},
			want: []string{"check t is fail", "check p is pending", "check c is fail", "check d is pending",
				"check unknown is pending"},
		},
		{
			name: "required checks from protection and rulesets",
			replies: map[string][]reply{
				getProtection: {ok(`{"contexts":["lint"],"checks":[{"context":"build"}]}`)},
				getRules: {ok(`[{"type":"required_status_checks","parameters":{"required_status_checks":` +
					`[{"context":"e2e"}]}},{"type":"deletion"}]`)},
			},
			want: []string{"required check e2e has not reported", "required check lint has not reported"},
		},
		{
			name:    "no rollup",
			replies: map[string][]reply{keyPullQuery: {ok(`{"data":{"repository":{"pullRequest":{"state":"OPEN","headRefName":"feat/x","baseRefName":"main"}}}}`)}},
		},
		{
			name: "threads and block pull requests",
			replies: map[string][]reply{
				keyThreads:   {threadsReply("c1", true, false), threadsReply("", false)},
				getOpenPulls: {ok(`[{"number":7},{"number":8}]`)},
			},
			want: []string{"2 unresolved review thread(s)", "open block PR(s) targeting feat/x: #7, #8"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			replies := readyReplies()
			for k, v := range tt.replies {
				replies[k] = v
			}
			client, fake := newTestClient(t, replies)
			got, err := client.NotReadyReasons(context.Background(), testRef)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("reasons = %q, want %q", got, tt.want)
			}
			for key, cursors := range fake.afters {
				want := []string{"", "c1"}[:len(cursors)]
				if !slices.Equal(cursors, want) {
					t.Errorf("%s cursors = %q, want %q", key, cursors, want)
				}
			}
		})
	}
}

func TestNotReadyReasonsErrors(t *testing.T) {
	failure := []reply{{status: http.StatusInternalServerError, body: `{"message":"boom"}`}}
	noPull := []reply{ok(`{"data":{"repository":{"pullRequest":null}}}`)}
	tests := []struct {
		name, key string
		replies   []reply
	}{
		{"pull query", keyPullQuery, failure},
		{"pull missing", keyPullQuery, noPull},
		{"protection", getProtection, failure},
		{"rules", getRules, failure},
		{"threads", keyThreads, failure},
		{"threads missing", keyThreads, noPull},
		{"open pulls", getOpenPulls, failure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			replies := readyReplies()
			replies[tt.key] = tt.replies
			client, _ := newTestClient(t, replies)
			if _, err := client.NotReadyReasons(context.Background(), testRef); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestIsOpenDefaultBranchPR(t *testing.T) {
	failure := reply{status: http.StatusInternalServerError, body: `{}`}
	pr := ok(`{"state":"open","base":{"ref":"main"}}`)
	repo := ok(`{"default_branch":"main"}`)
	tests := []struct {
		name      string
		pr, repo  reply
		want, err bool
	}{
		{"open on default", pr, repo, true, false},
		{"other base", ok(`{"state":"open","base":{"ref":"feat"}}`), repo, false, false},
		{"closed", ok(`{"state":"closed","base":{"ref":"main"}}`), repo, false, false},
		{"pull fails", failure, repo, false, true},
		{"repo fails", pr, failure, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newTestClient(t, map[string][]reply{getPull: {tt.pr}, getRepo: {tt.repo}})
			got, err := client.IsOpenDefaultBranchPR(context.Background(), testRef)
			if got != tt.want || (err != nil) != tt.err {
				t.Errorf("got %v, %v", got, err)
			}
		})
	}
}

func scopeReplies() map[string][]reply {
	return map[string][]reply{
		getPull: {ok(`{"head":{"ref":"feat/x"}}`)},
		getReviews: {ok(`[{"submitted_at":"2026-01-02T00:00:00Z"},{"submitted_at":null},` +
			`{"submitted_at":"2026-01-01T00:00:00Z"}]`)},
		getClosedPulls: {ok(`[{"title":"A","body":"b","head":{"ref":"h"},"merged_at":"2026-01-01T00:00:00Z"},` +
			`{"title":"unmerged","merged_at":null}]`)},
	}
}

func TestLoadPRScope(t *testing.T) {
	client, _ := newTestClient(t, scopeReplies())
	got, err := client.LoadPRScope(context.Background(), testRef)
	if err != nil {
		t.Fatal(err)
	}
	wantTimes := []time.Time{time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}
	if got.Ref != testRef || got.Head != testHead || !slices.Equal(got.ReviewTimes, wantTimes) ||
		!slices.Equal(got.MergedTexts, []string{"A b h"}) {
		t.Errorf("scope = %+v", got)
	}
}

func TestLoadPRScopeErrors(t *testing.T) {
	failure := reply{status: http.StatusInternalServerError, body: `{}`}
	tests := []struct {
		name, key string
		reply     reply
	}{
		{"pull", getPull, failure},
		{"no head", getPull, ok(`{}`)},
		{"reviews", getReviews, failure},
		{"closed pulls", getClosedPulls, failure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			replies := scopeReplies()
			replies[tt.key] = []reply{tt.reply}
			client, _ := newTestClient(t, replies)
			if _, err := client.LoadPRScope(context.Background(), testRef); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestUpsertComment(t *testing.T) {
	fullPage := "[" + strings.Repeat(`{"id":1,"body":"x"},`, pageSize-1) + `{"id":1,"body":"x"}]`
	mine := `{"id":42,"body":"` + testMarker + `\nold","user":{"login":"me"}}`
	theirs := `{"id":41,"body":"` + testMarker + `\ncopy","user":{"login":"other"}}`
	quoting := `{"id":40,"body":"see ` + testMarker + `","user":{"login":"me"}}`
	tests := []struct {
		name  string
		pages []reply
		body  string
		want  CommentAction
		key   string
	}{
		{"create", []reply{ok(`[{"id":1,"body":"<!-- other -->"}]`)}, "report", CommentCreated, postComment},
		{"update own on second page", []reply{ok(fullPage), ok(`[` + mine + `]`)}, "report", CommentUpdated, patchComment},
		{"skips quotes and others", []reply{ok(`[` + quoting + `,` + theirs + `,` + mine + `]`)}, "report",
			CommentUpdated, patchComment},
		{"never overwrites another's", []reply{ok(`[` + quoting + `,` + theirs + `]`)}, "report", CommentCreated,
			postComment},
		{"marker not repeated", []reply{ok(`[]`)}, testMarker + "\nreport", CommentCreated, postComment},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, fake := newTestClient(t, map[string][]reply{
				getComments: tt.pages, getUser: {ok(`{"login":"me"}`)},
				postComment: {ok(`{}`)}, patchComment: {ok(`{}`)},
			})
			got, err := client.UpsertComment(context.Background(), testRef, testMarker, tt.body)
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v", got, err)
			}
			var sent commentPayload
			if err := json.Unmarshal([]byte(fake.writes[tt.key]), &sent); err != nil {
				t.Fatal(err)
			}
			if sent.Body != testMarker+"\nreport" {
				t.Errorf("body = %q", sent.Body)
			}
		})
	}
}

func TestWithMarkerPrefixesQuotedMarker(t *testing.T) {
	body := "see " + testMarker
	if got := WithMarker(testMarker, body); got != testMarker+"\n"+body {
		t.Errorf("got %q", got)
	}
}

func TestUpsertCommentErrors(t *testing.T) {
	failure := []reply{{status: http.StatusForbidden, body: `{}`}}
	marked := []reply{ok(`[{"id":42,"body":"` + testMarker + `"}]`)}
	tests := []struct {
		name    string
		replies map[string][]reply
	}{
		{"list", map[string][]reply{getComments: failure}},
		{"current user", map[string][]reply{getComments: marked, getUser: failure}},
		{"create", map[string][]reply{getComments: {ok(`[]`)}, postComment: failure}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newTestClient(t, tt.replies)
			if _, err := client.UpsertComment(context.Background(), testRef, testMarker, "r"); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestRequiredChecksPaginates(t *testing.T) {
	filler := "[" + strings.Repeat(`{"type":"deletion"},`, pageSize-1) + `{"type":"deletion"}]`
	replies := readyReplies()
	replies[getRules] = []reply{ok(filler), ok(`[{"type":"required_status_checks","parameters":` +
		`{"required_status_checks":[{"context":"late"}]}}]`)}
	client, _ := newTestClient(t, replies)
	got, err := client.NotReadyReasons(context.Background(), testRef)
	if err != nil || !slices.Equal(got, []string{"required check late has not reported"}) {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestWithDefaultTimeout(t *testing.T) {
	tests := []struct{ in, want time.Duration }{{0, defaultTimeout}, {time.Second, time.Second}}
	for _, tt := range tests {
		if got := withDefaultTimeout(api.ClientOptions{Timeout: tt.in}).Timeout; got != tt.want {
			t.Errorf("timeout %v gave %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestParsePRRef(t *testing.T) {
	tests := []struct {
		text string
		want PRRef
		err  bool
	}{
		{"o/r#5", testRef, false},
		{"bad", PRRef{}, true},
		{"o/r#x", PRRef{}, true},
		{"o/r#99999999999999999999", PRRef{}, true},
	}
	for _, tt := range tests {
		got, err := ParsePRRef(tt.text)
		if got != tt.want || (err != nil) != tt.err {
			t.Errorf("ParsePRRef(%q) = %v, %v", tt.text, got, err)
		}
		if err == nil && got.String() != tt.text {
			t.Errorf("String() = %q, want %q", got.String(), tt.text)
		}
	}
}

func TestEscapeBranch(t *testing.T) {
	if got := escapeBranch("feat/a#b"); got != "feat/a%23b" {
		t.Errorf("escapeBranch = %q", got)
	}
}

func TestNewRejectsBadOptions(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	for _, env := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		t.Setenv(env, "")
	}
	t.Setenv("GH_PATH", t.TempDir()+"/no-gh")
	if _, err := New(api.ClientOptions{Host: "github.com"}); err == nil {
		t.Error("want an error without a token")
	}
}
