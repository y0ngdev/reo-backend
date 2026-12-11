// The dashboard's origin: scheme and host, without a path or trailing slash.
// Keep in step with global_cors in encore.app.
DashboardURL: string & =~"^https?://[^/]+$"
DashboardURL: *"http://localhost:3000" | string
