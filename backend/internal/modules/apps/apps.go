package apps

// Provider identifies which app store an app lives in.
type Provider string

const (
	ProviderApple  Provider = "apple"
	ProviderGoogle Provider = "google"
)

// App is one entry in the apps catalog the backend polls reviews for.
type App struct {
	ID         int64
	Slug       string
	Name       string
	Provider   Provider
	ExternalID string
}

func (p Provider) valid() bool {
	return p == ProviderApple || p == ProviderGoogle
}
