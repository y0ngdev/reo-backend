{
	"id": "reo-backend-6wti",
	// The dashboard sends its session cookie cross-origin. Keep in step with
	// DashboardURL in merchants/config.cue.
	"global_cors": {
		"allow_origins_with_credentials": ["http://localhost:3000"]
	}
}
