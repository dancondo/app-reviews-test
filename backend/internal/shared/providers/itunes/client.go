package itunes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Client is the public surface of the iTunes provider — one method that
// fetches a page of customer reviews for an app.
type Client interface {
	GetReviews(ctx context.Context, p GetReviewsParams) (*ReviewFeed, error)
}

// client is the default Client implementation, backed by net/http.
type client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient constructs a Client. If httpClient is nil, a default with a
// 10-second timeout is used.
func NewClient(baseURL string, httpClient *http.Client) Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &client{baseURL: baseURL, httpClient: httpClient}
}

// GetReviewsParams is the input shape for Client.GetReviews. SortBy and
// Page have sensible defaults when zero-valued; AppID is required.
type GetReviewsParams struct {
	AppID  string
	SortBy ReviewSortBy
	Page   int
}

// GetReviews fetches one page of reviews for the given app. The returned
// error is *HTTPError for any non-2xx response.
func (c *client) GetReviews(ctx context.Context, p GetReviewsParams) (*ReviewFeed, error) {
	if p.AppID == "" {
		return nil, errors.New("itunes: AppID is required")
	}
	if p.SortBy == "" {
		p.SortBy = ReviewSortByMostRecent
	}
	if p.Page < 1 {
		p.Page = 1
	}

	u := fmt.Sprintf("%s/us/rss/customerreviews/id=%s/sortBy=%s/page=%d/json",
		c.baseURL, p.AppID, p.SortBy, p.Page)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("itunes: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("itunes: get reviews: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(res.Body)
		return nil, &HTTPError{Status: res.StatusCode, Body: string(body)}
	}

	return decodeFeed(p.AppID, p.Page, res.Body)
}

// wireFeed is the top-level envelope around feed.entry / feed.link.
type wireFeed struct {
	Feed struct {
		Entry []RawReview `json:"entry"`
		Link  []Link      `json:"link"`
	} `json:"feed"`
}

func decodeFeed(appID string, page int, body io.Reader) (*ReviewFeed, error) {
	var wf wireFeed
	if err := json.NewDecoder(body).Decode(&wf); err != nil {
		return nil, fmt.Errorf("itunes: decode feed: %w", err)
	}

	feed := &ReviewFeed{
		AppID:   appID,
		Page:    page,
		Reviews: wf.Feed.Entry,
		Links:   wf.Feed.Link,
	}
	for _, link := range wf.Feed.Link {
		p, ok := pageFromHref(link.Attributes.Href)
		if !ok {
			continue
		}
		switch link.Attributes.Rel {
		case "previous":
			feed.PreviousPage = &p
		case "next":
			feed.NextPage = &p
		case "last":
			feed.LastPage = &p
		}
	}
	return feed, nil
}

// pageFromHref pulls the page number out of an Apple RSS href whose path
// uses literal `key=value` segments, e.g. ".../page=4/json". Returns
// (0, false) if no page segment is found or the value isn't numeric.
func pageFromHref(href string) (int, bool) {
	u, err := url.Parse(href)
	if err != nil {
		return 0, false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		v, ok := strings.CutPrefix(seg, "page=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		return n, true
	}
	return 0, false
}
