package apps

// Provider identifies which app store an app lives in.
type Provider string

const (
	ProviderApple  Provider = "apple"
	ProviderGoogle Provider = "google"
)

// App is one entry in the apps catalog the backend polls reviews for.
type App struct {
	ID         int64    `json:"id"`
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	Provider   Provider `json:"provider"`
	ExternalID string   `json:"externalId"`
}

func (p Provider) valid() bool {
	return p == ProviderApple || p == ProviderGoogle
}
