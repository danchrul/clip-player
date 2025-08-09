package httpserver

import "net/http"

// WithSecurityHeaders adds minimal, sane headers.
// CSP allows Twitch clips while remaining tight elsewhere.
func WithSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self'; "+
				"style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data:; "+
				"frame-src https://clips.twitch.tv; "+
				"connect-src 'self' https://id.twitch.tv https://api.twitch.tv;")
		next.ServeHTTP(w, r)
	})
}
