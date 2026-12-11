// Package github is the audit's only contact with GitHub: the pull request gate, the pull request scope and the
// single marker comment. It authenticates with the user's gh credentials through cli/go-gh.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

const (
	// pageSize is the number of items requested per REST page.
	pageSize = 100
	// defaultTimeout limits each request when the caller sets no limit; go-gh itself has none.
	defaultTimeout = 30 * time.Second
)

// Client talks to the GitHub REST and GraphQL APIs.
type Client struct {
	rest *api.RESTClient
	gql  *api.GraphQLClient
}

// New builds a Client. The zero ClientOptions use the host and token that gh is logged in with.
func New(opts api.ClientOptions) (*Client, error) {
	opts = withDefaultTimeout(opts)
	rest, err := api.NewRESTClient(opts)
	if err != nil {
		return nil, fmt.Errorf("github client (is gh logged in?): %w", err)
	}
	gql, err := api.NewGraphQLClient(opts)
	if err != nil {
		return nil, fmt.Errorf("github GraphQL client: %w", err)
	}
	return &Client{rest: rest, gql: gql}, nil
}

func withDefaultTimeout(opts api.ClientOptions) api.ClientOptions {
	if opts.Timeout == 0 {
		opts.Timeout = defaultTimeout
	}
	return opts
}

// PRRef names a pull request as owner/repo#number.
type PRRef struct {
	Owner  string
	Repo   string
	Number int
}

var prRefPattern = regexp.MustCompile(`^([\w.-]+)/([\w.-]+)#(\d+)$`)

// ParsePRRef reads "owner/repo#number".
func ParsePRRef(text string) (PRRef, error) {
	m := prRefPattern.FindStringSubmatch(text)
	if m == nil {
		return PRRef{}, fmt.Errorf("invalid pull request %q; expected owner/repo#number", text)
	}
	number, err := strconv.Atoi(m[3])
	if err != nil {
		return PRRef{}, fmt.Errorf("invalid pull request number in %q: %w", text, err)
	}
	return PRRef{Owner: m[1], Repo: m[2], Number: number}, nil
}

// Repository is "owner/repo".
func (r PRRef) Repository() string { return r.Owner + "/" + r.Repo }

// String is "owner/repo#number".
func (r PRRef) String() string { return fmt.Sprintf("%s#%d", r.Repository(), r.Number) }

// repoPath builds a REST path under repos/{owner}/{repo}.
func (r PRRef) repoPath(format string, args ...any) string {
	return "repos/" + r.Repository() + fmt.Sprintf(format, args...)
}

// pullPath is the REST path of the pull request itself.
func (r PRRef) pullPath() string { return r.repoPath("/pulls/%d", r.Number) }

// escapeBranch escapes a branch name for use in a URL path, keeping its slashes.
func escapeBranch(branch string) string {
	parts := strings.Split(branch, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func queryEscape(s string) string { return url.QueryEscape(s) }

func (c *Client) get(ctx context.Context, path string, out any) error {
	if err := c.rest.DoWithContext(ctx, http.MethodGet, path, nil, out); err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	return nil
}

func (c *Client) send(ctx context.Context, method, path string, payload any) error {
	data, err := json.Marshal(payload)
	if err == nil {
		err = c.rest.DoWithContext(ctx, method, path, bytes.NewReader(data), nil)
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	return nil
}

// listAll reads every page of a REST list endpoint. path may already carry a query.
func listAll[T any](ctx context.Context, c *Client, path string) ([]T, error) {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	var all []T
	for page := 1; ; page++ {
		var items []T
		if err := c.get(ctx, fmt.Sprintf("%s%sper_page=%d&page=%d", path, sep, pageSize, page), &items); err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) < pageSize {
			return all, nil
		}
	}
}

// pageInfo is a GraphQL connection's cursor.
type pageInfo struct {
	HasNextPage bool
	EndCursor   string
}
