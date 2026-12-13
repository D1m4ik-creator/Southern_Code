package mentor

// Account is the public directory entry, without credentials.
type Account struct {
	User
	Supervisor string `json:"supervisor,omitempty"`
}
