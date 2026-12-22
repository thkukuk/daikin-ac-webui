package auth

import "net/http"

// RequireAuth wraps next so it's only reachable with a valid session
// cookie. A GET request without one is redirected to /login; any other
// request gets a 401 plus an HX-Redirect header, so an htmx-driven request
// whose session expired also sends the browser back to the login page.
// State-changing requests additionally require a matching CSRF token.
func RequireAuth(a *Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !a.ValidSession(SessionToken(r)) {
				unauthorized(w, r)
				return
			}
			if isMutating(r.Method) && !ValidCSRF(r) {
				http.Error(w, "invalid or missing CSRF token", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isMutating(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
