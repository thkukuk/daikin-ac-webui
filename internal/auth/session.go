// Package auth implements daikin-ac-webui's single-shared-account login: password
// check, session cookies and basic brute-force throttling. There is
// intentionally no multi-user support or persistent session store — this is
// a household tool, and a restart logging everyone out is an acceptable
// trade-off for not needing a database.
package auth

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName = "daikin_ui_session"
	sessionTTL        = 24 * time.Hour

	maxFailuresBeforeLockout = 5
	lockoutDuration          = 30 * time.Second
)

// ErrLockedOut is returned by CheckPassword when the caller's address has
// failed to authenticate too many times recently.
var ErrLockedOut = errors.New("too many failed login attempts, try again later")

// Authenticator holds the single configured login credential, active
// sessions and per-source-address login failure counters.
type Authenticator struct {
	username     string
	passwordHash []byte

	mu       sync.Mutex
	sessions map[string]time.Time // token -> expiry

	failMu   sync.Mutex
	failures map[string]*failureState
}

type failureState struct {
	count      int
	lockedUtil time.Time
}

// New builds an Authenticator for the given username and bcrypt password
// hash (as produced by "daikin-ac-webui genpasswd").
func New(username, passwordHash string) *Authenticator {
	return &Authenticator{
		username:     username,
		passwordHash: []byte(passwordHash),
		sessions:     map[string]time.Time{},
		failures:     map[string]*failureState{},
	}
}

// HashPassword bcrypt-hashes a plaintext password for storage in the config
// file's auth.passwordHash field.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *Authenticator) locked(addr string) bool {
	a.failMu.Lock()
	defer a.failMu.Unlock()
	f, ok := a.failures[addr]
	return ok && time.Now().Before(f.lockedUtil)
}

func (a *Authenticator) recordFailure(addr string) {
	a.failMu.Lock()
	defer a.failMu.Unlock()
	f, ok := a.failures[addr]
	if !ok {
		f = &failureState{}
		a.failures[addr] = f
	}
	f.count++
	if f.count >= maxFailuresBeforeLockout {
		f.lockedUtil = time.Now().Add(lockoutDuration)
		f.count = 0
	}
}

func (a *Authenticator) recordSuccess(addr string) {
	a.failMu.Lock()
	defer a.failMu.Unlock()
	delete(a.failures, addr)
}

// CheckLogin verifies username/password for the request's source address,
// applying lockout after repeated failures. It returns ErrLockedOut, or an
// error for a bad username/password (the same generic error either way, to
// avoid leaking which part was wrong).
func (a *Authenticator) CheckLogin(r *http.Request, username, password string) error {
	addr := clientAddr(r)
	if a.locked(addr) {
		return ErrLockedOut
	}

	if username != a.username {
		a.recordFailure(addr)
		return errors.New("invalid username or password")
	}
	if err := bcrypt.CompareHashAndPassword(a.passwordHash, []byte(password)); err != nil {
		a.recordFailure(addr)
		return errors.New("invalid username or password")
	}
	a.recordSuccess(addr)
	return nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// NewSession creates and stores a new session token.
func (a *Authenticator) NewSession() (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	expiry := time.Now().Add(sessionTTL)

	a.mu.Lock()
	a.sessions[token] = expiry
	a.purgeExpiredLocked()
	a.mu.Unlock()

	return token, nil
}

// purgeExpiredLocked drops expired sessions. Must be called with a.mu held.
func (a *Authenticator) purgeExpiredLocked() {
	now := time.Now()
	for t, exp := range a.sessions {
		if now.After(exp) {
			delete(a.sessions, t)
		}
	}
}

// ValidSession reports whether token is a current, unexpired session.
func (a *Authenticator) ValidSession(token string) bool {
	if token == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[token]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(a.sessions, token)
		return false
	}
	return true
}

// DeleteSession removes a session (logout).
func (a *Authenticator) DeleteSession(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, token)
}

// cookiePath returns the cookie Path attribute for the given base path, so
// cookies are only sent to this application when it's served below a
// subpath of a shared reverse proxy host.
func cookiePath(basePath string) string {
	return basePath + "/"
}

// SetSessionCookie attaches a session cookie for token, scoped to basePath,
// to the response.
func SetSessionCookie(w http.ResponseWriter, token, basePath string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     cookiePath(basePath),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

// ClearSessionCookie expires the session cookie (logout).
func ClearSessionCookie(w http.ResponseWriter, basePath string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     cookiePath(basePath),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// SessionToken reads the session token from the request, if any.
func SessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}
