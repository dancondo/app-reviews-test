package itunes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.Handler) (Client, *httptest.Server, func()) {
	t.Helper()
	srv := httptest.NewServer(h)
	return NewClient(srv.URL, srv.Client()), srv, srv.Close
}

func TestClient(t *testing.T) {
	const appID = "595068606"
	const fixtureFeed = `{
  "feed": {
    "entry": [
      { "id":      { "label": "1234567890" },
        "author":  { "name": { "label": "alice" } },
        "im:rating": { "label": "5" },
        "title":    { "label": "love it" },
        "content":  { "label": "great app" },
        "im:version": { "label": "8.2.1" },
        "updated":  { "label": "2026-05-15T10:23:00-07:00" }
      }
    ]
  }
}`

	t.Run("GetReviews_buildsURL", func(t *testing.T) {
		var gotPath string
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			_, _ = io.WriteString(w, fixtureFeed)
		}))
		defer cleanup()

		if _, err := c.GetReviews(context.Background(), GetReviewsParams{
			AppID:  appID,
			SortBy: ReviewSortByMostRecent,
			Page:   2,
		}); err != nil {
			t.Fatalf("GetReviews: %v", err)
		}

		want := "/us/rss/customerreviews/id=595068606/sortBy=mostRecent/page=2/json"
		if gotPath != want {
			t.Errorf("path: got %q, want %q", gotPath, want)
		}
	})

	t.Run("GetReviews_decodes", func(t *testing.T) {
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, fixtureFeed)
		}))
		defer cleanup()

		feed, err := c.GetReviews(context.Background(), GetReviewsParams{AppID: appID})
		if err != nil {
			t.Fatalf("GetReviews: %v", err)
		}
		if feed.AppID != appID || feed.Page != 1 {
			t.Errorf("envelope = {AppID:%q Page:%d}, want {AppID:%q Page:1}", feed.AppID, feed.Page, appID)
		}
		if len(feed.Reviews) != 1 {
			t.Fatalf("len(Reviews) = %d, want 1", len(feed.Reviews))
		}
		want := RawReview{
			ID:      Labeled{Label: "1234567890"},
			Author:  ReviewAuthor{Name: Labeled{Label: "alice"}},
			Rating:  Labeled{Label: "5"},
			Title:   Labeled{Label: "love it"},
			Content: Labeled{Label: "great app"},
			Version: Labeled{Label: "8.2.1"},
			Updated: Labeled{Label: "2026-05-15T10:23:00-07:00"},
		}
		if feed.Reviews[0] != want {
			t.Errorf("Reviews[0] = %+v, want %+v", feed.Reviews[0], want)
		}
		if feed.PreviousPage != nil || feed.NextPage != nil || feed.LastPage != nil {
			t.Errorf("pagination pointers should be nil when feed has no links; got prev=%v next=%v last=%v",
				feed.PreviousPage, feed.NextPage, feed.LastPage)
		}
	})

	t.Run("GetReviews_paginationLinks", func(t *testing.T) {
		const paginatedFeed = `{
  "feed": {
    "entry": [],
    "link": [
      {"attributes": {"rel": "self",     "href": "https://itunes.apple.com/us/rss/customerreviews/id=595068606/sortBy=mostRecent/page=5/json"}},
      {"attributes": {"rel": "first",    "href": "https://itunes.apple.com/us/rss/customerreviews/id=595068606/sortBy=mostRecent/page=1/json"}},
      {"attributes": {"rel": "previous", "href": "https://itunes.apple.com/us/rss/customerreviews/id=595068606/sortBy=mostRecent/page=4/json"}},
      {"attributes": {"rel": "next",     "href": "https://itunes.apple.com/us/rss/customerreviews/id=595068606/sortBy=mostRecent/page=6/json"}},
      {"attributes": {"rel": "last",     "href": "https://itunes.apple.com/us/rss/customerreviews/id=595068606/sortBy=mostRecent/page=10/json"}}
    ]
  }
}`

		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, paginatedFeed)
		}))
		defer cleanup()

		feed, err := c.GetReviews(context.Background(), GetReviewsParams{AppID: appID, Page: 5})
		if err != nil {
			t.Fatalf("GetReviews: %v", err)
		}

		if len(feed.Links) != 5 {
			t.Errorf("len(Links) = %d, want 5 (raw link array should be preserved)", len(feed.Links))
		}
		if feed.PreviousPage == nil || *feed.PreviousPage != 4 {
			t.Errorf("PreviousPage = %v, want 4", feed.PreviousPage)
		}
		if feed.NextPage == nil || *feed.NextPage != 6 {
			t.Errorf("NextPage = %v, want 6", feed.NextPage)
		}
		if feed.LastPage == nil || *feed.LastPage != 10 {
			t.Errorf("LastPage = %v, want 10", feed.LastPage)
		}
	})

	t.Run("GetReviews_404", func(t *testing.T) {
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "not found")
		}))
		defer cleanup()

		_, err := c.GetReviews(context.Background(), GetReviewsParams{AppID: appID})

		var httpErr *HTTPError
		if !errors.As(err, &httpErr) {
			t.Fatalf("err = %v, want *HTTPError", err)
		}
		if httpErr.Status != http.StatusNotFound {
			t.Errorf("Status = %d, want %d", httpErr.Status, http.StatusNotFound)
		}
	})

	t.Run("GetReviews_500", func(t *testing.T) {
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "boom")
		}))
		defer cleanup()

		_, err := c.GetReviews(context.Background(), GetReviewsParams{AppID: appID})

		var httpErr *HTTPError
		if !errors.As(err, &httpErr) {
			t.Fatalf("err = %v, want *HTTPError", err)
		}
		if httpErr.Status != http.StatusInternalServerError {
			t.Errorf("Status = %d, want %d", httpErr.Status, http.StatusInternalServerError)
		}
	})

	t.Run("GetReviews_invalidJSON", func(t *testing.T) {
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "not json")
		}))
		defer cleanup()

		_, err := c.GetReviews(context.Background(), GetReviewsParams{AppID: appID})
		if err == nil {
			t.Fatal("err = nil, want JSON decode error")
		}
		var syntaxErr *json.SyntaxError
		if !errors.As(err, &syntaxErr) {
			t.Errorf("err = %v, want wrapped *json.SyntaxError", err)
		}
		if !strings.Contains(err.Error(), "itunes: decode feed") {
			t.Errorf("err message %q missing 'itunes: decode feed'", err.Error())
		}
	})

	t.Run("GetReviews_contextDeadline", func(t *testing.T) {
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
			_, _ = io.WriteString(w, fixtureFeed)
		}))
		defer cleanup()

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()

		_, err := c.GetReviews(ctx, GetReviewsParams{AppID: appID})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v, want errors.Is(context.DeadlineExceeded)", err)
		}
	})

	t.Run("GetReviews_defaultsApplied", func(t *testing.T) {
		var gotPath string
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			_, _ = io.WriteString(w, fixtureFeed)
		}))
		defer cleanup()

		if _, err := c.GetReviews(context.Background(), GetReviewsParams{
			AppID:  appID,
			SortBy: "",
			Page:   0,
		}); err != nil {
			t.Fatalf("GetReviews: %v", err)
		}

		if !strings.Contains(gotPath, "/sortBy=mostRecent/page=1/") {
			t.Errorf("path = %q, want it to contain %q", gotPath, "/sortBy=mostRecent/page=1/")
		}
	})

	t.Run("GetReviews_missingAppID", func(t *testing.T) {
		var hit atomic.Bool
		c, _, cleanup := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hit.Store(true)
			_, _ = io.WriteString(w, fixtureFeed)
		}))
		defer cleanup()

		_, err := c.GetReviews(context.Background(), GetReviewsParams{AppID: ""})
		if err == nil {
			t.Fatal("err = nil, want missing-AppID error")
		}
		if !strings.Contains(err.Error(), "itunes: AppID is required") {
			t.Errorf("err message %q missing 'itunes: AppID is required'", err.Error())
		}
		if hit.Load() {
			t.Error("server was hit; expected no request when AppID is empty")
		}
	})
}
