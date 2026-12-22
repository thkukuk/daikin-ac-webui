package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func testAuthenticator(t *testing.T) *Authenticator {
	t.Helper()
	hash, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	return New("admin", hash)
}

func requestFrom(remoteAddr string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/login", nil)
	r.RemoteAddr = remoteAddr
	return r
}

func TestCheckLogin(t *testing.T) {
	a := testAuthenticator(t)
	r := requestFrom("10.0.0.1:1234")

	if err := a.CheckLogin(r, "admin", "wrong"); err == nil {
		t.Fatal("expected error for wrong password")
	}
	if err := a.CheckLogin(r, "nobody", "correct-horse"); err == nil {
		t.Fatal("expected error for wrong username")
	}
	if err := a.CheckLogin(r, "admin", "correct-horse"); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
}

func TestCheckLoginLockout(t *testing.T) {
	a := testAuthenticator(t)
	r := requestFrom("10.0.0.2:1234")

	for i := 0; i < maxFailuresBeforeLockout; i++ {
		if err := a.CheckLogin(r, "admin", "wrong"); err == nil {
			t.Fatalf("attempt %d: expected error", i)
		}
	}

	// The address should now be locked out, even with the correct password.
	if err := a.CheckLogin(r, "admin", "correct-horse"); err != ErrLockedOut {
		t.Fatalf("err = %v, want ErrLockedOut", err)
	}

	// A different address is unaffected.
	other := requestFrom("10.0.0.3:1234")
	if err := a.CheckLogin(other, "admin", "correct-horse"); err != nil {
		t.Fatalf("other address: expected success, got %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	a := testAuthenticator(t)

	if a.ValidSession("bogus") {
		t.Fatal("bogus token should not be valid")
	}

	token, err := a.NewSession()
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if !a.ValidSession(token) {
		t.Fatal("freshly created session should be valid")
	}

	a.DeleteSession(token)
	if a.ValidSession(token) {
		t.Fatal("deleted session should no longer be valid")
	}
}

func TestValidCSRF(t *testing.T) {
	token, err := NewCSRFToken()
	if err != nil {
		t.Fatalf("NewCSRFToken: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/devices/x/power", nil)
	r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})
	r.Header.Set(csrfHeaderName, token)
	if !ValidCSRF(r) {
		t.Fatal("matching cookie/header should be valid")
	}

	r.Header.Set(csrfHeaderName, "wrong")
	if ValidCSRF(r) {
		t.Fatal("mismatched header should be invalid")
	}

	r2 := httptest.NewRequest(http.MethodPost, "/devices/x/power", nil)
	if ValidCSRF(r2) {
		t.Fatal("request with neither cookie nor header should be invalid")
	}
}
