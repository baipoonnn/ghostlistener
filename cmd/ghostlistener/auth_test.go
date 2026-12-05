package main

import (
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
