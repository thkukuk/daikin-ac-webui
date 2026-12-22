package auth

import "net/http"

const csrfCookieName = "daikin_ui_csrf"
const csrfHeaderName = "X-CSRF-Token"

// NewCSRFToken generates a token for the double-submit-cookie CSRF defense:
// it's set as a (non-HttpOnly, so client-side script can read it) cookie at
// login, and every mutating htmx request must echo it back in the
// X-CSRF-Token header. A cross-site request can make the browser send the
// cookie automatically but can't read it to set the header.
func NewCSRFToken() (string, error) {
	return randomToken()
}

// SetCSRFCookie attaches the CSRF cookie to the response.
func SetCSRFCookie(w http.ResponseWriter, token, basePath string) {
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    token,
		Path:     cookiePath(basePath),
		HttpOnly: false,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

// ClearCSRFCookie expires the CSRF cookie (logout).
func ClearCSRFCookie(w http.ResponseWriter, basePath string) {
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     cookiePath(basePath),
		HttpOnly: false,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// CurrentCSRFToken returns the CSRF token from the request's cookie, if
// any, for embedding in a freshly rendered page (e.g. htmx's hx-headers).
func CurrentCSRFToken(r *http.Request) string {
	c, err := r.Cookie(csrfCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// ValidCSRF reports whether the request's X-CSRF-Token header matches its
// CSRF cookie.
func ValidCSRF(r *http.Request) bool {
	header := r.Header.Get(csrfHeaderName)
	if header == "" {
		return false
	}
	cookie, err := r.Cookie(csrfCookieName)
	if err != nil {
		return false
	}
	return header == cookie.Value
}
