package github

import (
	"context"
	"net/http"
	"strings"
)

// CommentAction says what UpsertComment did.
type CommentAction string

// CommentAction values.
const (
	CommentCreated CommentAction = "created"
	CommentUpdated CommentAction = "updated"
)

// WithMarker returns body with the marker as its first line, unless body already starts with it.
func WithMarker(marker, body string) string {
	if strings.HasPrefix(body, marker) {
		return body
	}
	return marker + "\n" + body
}

type commentUser struct {
	Login string `json:"login"`
}

type issueComment struct {
	ID   int64       `json:"id"`
	Body string      `json:"body"`
	User commentUser `json:"user"`
}

type commentPayload struct {
	Body string `json:"body"`
}

// UpsertComment keeps one comment per marker on the pull request: it rewrites the current user's first comment that
// starts with the marker, or creates one. A comment that merely quotes the marker, or that someone else wrote, is
// never touched.
func (c *Client) UpsertComment(ctx context.Context, ref PRRef, marker, body string) (CommentAction, error) {
	path := ref.repoPath("/issues/%d/comments", ref.Number)
	id, err := c.ownComment(ctx, path, marker)
	if err != nil {
		return "", err
	}
	payload := commentPayload{Body: WithMarker(marker, body)}
	if id != 0 {
		return CommentUpdated, c.send(ctx, http.MethodPatch, ref.repoPath("/issues/comments/%d", id), payload)
	}
	return CommentCreated, c.send(ctx, http.MethodPost, path, payload)
}

// ownComment is the id of the current user's first comment starting with marker, or 0. The user is only looked up
// when some comment starts with the marker.
func (c *Client) ownComment(ctx context.Context, path, marker string) (int64, error) {
	comments, err := listAll[issueComment](ctx, c, path)
	if err != nil {
		return 0, err
	}
	var me commentUser
	for _, comment := range comments {
		if !strings.HasPrefix(comment.Body, marker) {
			continue
		}
		if me.Login == "" {
			if err := c.get(ctx, "user", &me); err != nil {
				return 0, err
			}
		}
		if comment.User.Login == me.Login {
			return comment.ID, nil
		}
	}
	return 0, nil
}
