package merchants

import "encore.dev/config"

// Config holds the values set in config.cue.
type Config struct {
	// DashboardURL is the web origin allowed to log in and to change data with
	// a session cookie.
	DashboardURL config.String
}

var cfg = config.Load[*Config]()
