package health

// DependencyHealth holds the health state of an individual system component
type DependencyHealth struct {
	Name    string `json:"name"`
	Healthy bool   `json:"healthy"`
	Error   string `json:"error,omitempty"`
}
