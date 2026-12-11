package github

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// restPull is the part of a REST pull request the audit reads.
type restPull struct {
	State    string     `json:"state"`
	Title    string     `json:"title"`
	Body     string     `json:"body"`
	MergedAt *time.Time `json:"merged_at"`
	Head     struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

// PRScope is what the audit needs to narrow itself to one pull request and to group its fix rounds.
type PRScope struct {
	Ref PRRef
	// Head is the pull request's head branch, which the block pull requests target.
	Head string
	// ReviewTimes are the submission times of the pull request's reviews, oldest first.
	ReviewTimes []time.Time
	// MergedTexts is, per pull request merged into Head, its title, body and head branch joined by spaces.
	MergedTexts []string
}

// LoadPRScope reads the head branch, review times and merged block pull requests of ref.
func (c *Client) LoadPRScope(ctx context.Context, ref PRRef) (*PRScope, error) {
	var pr restPull
	if err := c.get(ctx, ref.pullPath(), &pr); err != nil {
		return nil, err
	}
	if pr.Head.Ref == "" {
		return nil, fmt.Errorf("cannot determine the head branch of %s", ref)
	}
	times, err := c.reviewTimes(ctx, ref)
	if err != nil {
		return nil, err
	}
	texts, err := c.mergedTexts(ctx, ref, pr.Head.Ref)
	if err != nil {
		return nil, err
	}
	return &PRScope{Ref: ref, Head: pr.Head.Ref, ReviewTimes: times, MergedTexts: texts}, nil
}

func (c *Client) reviewTimes(ctx context.Context, ref PRRef) ([]time.Time, error) {
	reviews, err := listAll[struct {
		SubmittedAt *time.Time `json:"submitted_at"`
	}](ctx, c, ref.pullPath()+"/reviews")
	if err != nil {
		return nil, err
	}
	var times []time.Time
	for _, r := range reviews {
		if r.SubmittedAt != nil {
			times = append(times, *r.SubmittedAt)
		}
	}
	slices.SortFunc(times, time.Time.Compare)
	return times, nil
}

func (c *Client) mergedTexts(ctx context.Context, ref PRRef, head string) ([]string, error) {
	closed, err := listAll[restPull](ctx, c, ref.repoPath("/pulls?state=closed&base=%s", queryEscape(head)))
	if err != nil {
		return nil, err
	}
	var texts []string
	for _, p := range closed {
		if p.MergedAt != nil {
			texts = append(texts, strings.Join([]string{p.Title, p.Body, p.Head.Ref}, " "))
		}
	}
	return texts, nil
}
