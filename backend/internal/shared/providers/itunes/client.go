package itunes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client calls Apple's customer-reviews RSS endpoint. It holds no state
// beyond its base URL and the underlying *http.Client.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient constructs a Client. If httpClient is nil, a default with a
// 10-second timeout is used.
func NewClient(baseURL string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{baseURL: baseURL, httpClient: httpClient}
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
func (c *Client) GetReviews(ctx context.Context, p GetReviewsParams) (*ReviewFeed, error) {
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

// wireFeed is the top-level envelope around feed.entry. It exists only so
// json.Decode can land on a struct whose `entry` field is []RawReview.
type wireFeed struct {
	Feed struct {
		Entry []RawReview `json:"entry"`
	} `json:"feed"`
}

func decodeFeed(appID string, page int, body io.Reader) (*ReviewFeed, error) {
	var wf wireFeed
	if err := json.NewDecoder(body).Decode(&wf); err != nil {
		return nil, fmt.Errorf("itunes: decode feed: %w", err)
	}
	return &ReviewFeed{
		AppID:   appID,
		Page:    page,
		Reviews: wf.Feed.Entry,
	}, nil
}
