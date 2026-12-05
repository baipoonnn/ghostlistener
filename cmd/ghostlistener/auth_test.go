package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &Auth{cfg: Config{AllowedUsers: []string{"alice"}}, store: store}
	check := func(name, cookie, want string) {
		t.Helper()
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sessionCookie+"="+cookie)
		if got := a.user(r); got != want {
			t.Fatalf("%s: got user %q, want %q", name, got, want)
		}
	}
	good := a.sign("alice", time.Now().Add(time.Hour))
	check("valid", good, "alice")
	check("tampered user", "mallory"+good[len("alice"):], "")
	check("tampered mac", good[:len(good)-2]+"xx", "")
	check("expired", a.sign("alice", time.Now().Add(-time.Minute)), "")
	check("not on allowlist", a.sign("bob", time.Now().Add(time.Hour)), "")
	check("garbage", "nonsense", "")
}

// Until state is kept per user, only the linked account may use the dashboard,
// and logging out ends every session.
func TestSessionLinkedAccountAndLogout(t *testing.T) {
	store, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &Auth{cfg: Config{AllowedUsers: []string{"alice", "bob"}}, store: store}
	store.Update(func(s *State) { s.UserID = "alice" })
	req := func(cookie string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sessionCookie+"="+cookie)
		return r
	}
	alice := a.sign("alice", time.Now().Add(time.Hour))
	if got := a.user(req(a.sign("bob", time.Now().Add(time.Hour)))); got != "" {
		t.Errorf("bob got in as %q while alice is linked", got)
	}
	if got := a.user(req(alice)); got != "alice" {
		t.Fatalf("alice: got %q", got)
	}
	a.logout(httptest.NewRecorder(), httptest.NewRequest("POST", "/logout", nil))
	if got := a.user(req(alice)); got != "" {
		t.Errorf("alice's old cookie still works after logout: %q", got)
	}
}
