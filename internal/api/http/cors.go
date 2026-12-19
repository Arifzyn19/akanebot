package httpapi

import "net/http"

// CORS policy is explicit and closed: no wildcard origin, no credentials.
// The API authenticates with bearer headers, which browsers only attach from
// allow-listed origins. Localhost origins are permitted for the operator's own
// dashboard during development; anything else is rejected by omission (the
// browser blocks it) rather than reflected.
var allowedOrigins = map[string]bool{
	"http://localhost:3000": true,
	"http://localhost:5173": true,
	"http://127.0.0.1:3000": true,
	"http://127.0.0.1:5173": true,
}

// setAllowedOrigins extends the localhost defaults with operator-configured
// origins (e.g. the deployed dashboard). Exact origins only: no wildcard.
func setAllowedOrigins(origins []string) {
	for _, o := range origins {
		if o != "" && o != "*" {
			allowedOrigins[o] = true
		}
	}
}

// cors wraps the mux. Preflight requests are answered only for allow-listed
// origins and methods; simple cross-origin requests get no CORS headers.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowedOrigins[origin] {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
