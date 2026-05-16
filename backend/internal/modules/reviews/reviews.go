package reviews

import "time"

type Review struct {
	ID         int64     `json:"id"`
	ExternalID string    `json:"externalId"`
	AppID      int64     `json:"appId"`
	Author     string    `json:"author"`
	Score      int       `json:"score"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Version    string    `json:"version"`
	RawPayload string    `json:"rawPayload"`
	CreatedAt  time.Time `json:"createdAt"`
	ReviewedAt time.Time `json:"reviewedAt"`
}
