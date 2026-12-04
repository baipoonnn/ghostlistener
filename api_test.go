package main

import "testing"

func TestSettingsValidate(t *testing.T) {
	cases := []struct {
		s  Settings
		ok bool
	}{
		{Settings{GraceMinutes: 5}, true},
		{Settings{GraceMinutes: 5, ContextURI: "spotify:playlist:37i9dQZF1DXcBWIGoYBM5M"}, true},
		{Settings{GraceMinutes: 5, ContextURI: "spotify:user:exampleuser:collection"}, true},
		{Settings{GraceMinutes: 0}, false},
		{Settings{GraceMinutes: 500}, false},
		{Settings{GraceMinutes: 5, ContextURI: "https://evil.example"}, false},
		{Settings{GraceMinutes: 5, ContextURI: "spotify:track:2MLORSqi25PiSzUu0dZfqH"}, false},
	}
	for _, c := range cases {
		if got := c.s.validate() == ""; got != c.ok {
			t.Errorf("%+v: valid=%v, want %v", c.s, got, c.ok)
		}
	}
}
