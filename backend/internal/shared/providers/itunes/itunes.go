// Package itunes provides a thin HTTP client over Apple's customer-reviews
// RSS endpoint. It exposes a single GetReviews call and the typed values it
// decodes — polling cadence and persistence live in callers, not here.
package itunes

import "fmt"

// ReviewSortBy is the sort parameter accepted by the customer-reviews feed.
type ReviewSortBy string

const (
	ReviewSortByMostRecent  ReviewSortBy = "mostRecent"
	ReviewSortByMostHelpful ReviewSortBy = "mostHelpful"
)

// Labeled is Apple's {"label": "..."} wrapper for nearly every leaf value
// in the RSS-as-JSON feed.
type Labeled struct {
	Label string `json:"label"`
}

// ReviewAuthor mirrors the author block on a feed entry.
type ReviewAuthor struct {
	Name Labeled `json:"name"`
}

// RawReview is a 1:1 mapping of one `feed.entry[*]` object as Apple emits it.
// Field names follow the wire keys (including `im:rating`, `im:version`)
// via struct tags; values stay in their nested Labeled form so callers can
// see — and persist — the exact shape Apple returned.
type RawReview struct {
	ID      Labeled      `json:"id"`
	Author  ReviewAuthor `json:"author"`
	Rating  Labeled      `json:"im:rating"`
	Title   Labeled      `json:"title"`
	Content Labeled      `json:"content"`
	Version Labeled      `json:"im:version"`
	Updated Labeled      `json:"updated"`
}

// ReviewFeed is one page of reviews for a given app. AppID and Page are
// echoed from the request (Apple doesn't repeat them in the body), while
// Reviews is the decoded `feed.entry` array as-is.
type ReviewFeed struct {
	AppID   string
	Page    int
	Reviews []RawReview
}

// HTTPError is returned for any non-2xx response so callers can branch on
// status without parsing strings. Use errors.As to recover it.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("itunes: http %d: %s", e.Status, e.Body)
}
