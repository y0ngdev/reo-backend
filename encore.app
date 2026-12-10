{
	"id": "reo-backend-6wti",
	// The dashboard sends its session cookie cross-origin. Keep in step with
	// dashboardOrigins in merchants/auth.go.
	"global_cors": {
		"allow_origins_with_credentials": ["http://localhost:3000"]
	}
}
