package main

import (
	"testing"
	"time"
)

func remote(device, uri string, progress int, playing bool) *PlayerState {
	r := &PlayerState{IsPlaying: playing, ProgressMS: progress, Item: &Track{URI: uri, DurationMS: 200_000}}
	r.Device.Name = device
	return r
}

func TestDecide(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ready := SoloistState{Connected: true, LoggedIn: true}
	on := Settings{Enabled: true, GraceMinutes: 5}
	m := &Memory{}
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }
	step := func(name string, o Observation, want Mode, start bool) {
		t.Helper()
		o.OurDevice = "ghost"
		if !o.Settings.Enabled && o.Settings.GraceMinutes == 0 {
			o.Settings = on
		}
		if o.Ours == (SoloistState{}) {
			o.Ours = ready
		}
		d := decide(o, m)
		if d.Mode != want || d.Start != start {
			t.Fatalf("%s: got mode=%s start=%v, want mode=%s start=%v", name, d.Mode, d.Start, want, start)
		}
	}

	step("player not paired", Observation{Now: at(0), Ours: SoloistState{Connected: true}}, ModePlayerDown, false)
	step("api down: do nothing", Observation{Now: at(0), RemoteErr: true}, ModeUnknown, false)
	step("user listening on phone", Observation{Now: at(0), Remote: remote("phone", "a", 1000, true)}, ModeUser, false)
	step("still listening", Observation{Now: at(1), Remote: remote("phone", "a", 61000, true)}, ModeUser, false)
	step("user paused: grace starts", Observation{Now: at(2), Remote: remote("phone", "a", 61000, false)}, ModeIdle, false)
	step("grace not over", Observation{Now: at(6), Remote: remote("phone", "a", 61000, false)}, ModeIdle, false)
	step("grace over: take over", Observation{Now: at(7), Remote: remote("phone", "a", 61000, false)}, ModeIdle, true)
	step("afk playing", Observation{Now: at(8), Remote: remote("ghost", "b", 5000, true)}, ModeAFK, false)
	step("afk next track", Observation{Now: at(9), Remote: remote("ghost", "c", 2000, true)}, ModeAFK, false)
	step("afk song repeats", Observation{Now: at(9), Remote: remote("ghost", "c", 1000, true)}, ModeAFK, false)
	step("afk plays on", Observation{Now: at(9), Remote: remote("ghost", "c", 2000, true)}, ModeAFK, false)
	step("afk stalls at same spot", Observation{Now: at(10), Remote: remote("ghost", "c", 2000, true)}, ModeIdle, false)
	step("stall past grace: restart", Observation{Now: at(15), Remote: remote("ghost", "c", 2000, true)}, ModeIdle, true)
	step("restart failed: cooldown", Observation{Now: at(16), Remote: nil}, ModeIdle, false)
	step("cooldown over: retry", Observation{Now: at(17), Remote: nil}, ModeIdle, true)
	step("user takes over", Observation{Now: at(18), Remote: remote("phone", "d", 1000, true)}, ModeUser, false)
	step("user stops, no device", Observation{Now: at(19), Remote: nil}, ModeIdle, false)

	m2 := &Memory{}
	d := decide(Observation{Now: t0, Settings: Settings{Enabled: false}, Ours: SoloistState{Connected: true, LoggedIn: true, Active: true, Status: "playing"}}, m2)
	if d.Mode != ModeOff || !d.Pause {
		t.Fatalf("switched off while playing: got %+v, want off + pause", d)
	}
}

func TestTracker(t *testing.T) {
	t0 := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	tr := &tracker{}
	sec := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

	if p := tr.observe(sec(0), remote("ghost", "a", 0, true), "ghost"); p != nil {
		t.Fatal("nothing has finished yet")
	}
	tr.observe(sec(40), remote("ghost", "a", 40_000, true), "ghost")
	p := tr.observe(sec(45), remote("ghost", "b", 1000, true), "ghost")
	if p == nil || p.TrackURI != "a" || !p.AFK || p.PlayedMS != 40_000 {
		t.Fatalf("track a should count as an AFK play of 40 s, got %+v", p)
	}
	if p := tr.observe(sec(50), remote("phone", "c", 5000, true), "ghost"); p != nil {
		t.Fatalf("track b played under 30 s and must not count, got %+v", p)
	}
	tr.observe(sec(90), remote("phone", "c", 45_000, true), "ghost")
	if p := tr.observe(sec(95), remote("phone", "c", 1000, true), "ghost"); p == nil || p.AFK || p.TrackURI != "c" {
		t.Fatalf("replay of c should close the first play of c as a user play, got %+v", p)
	}
	tr.observe(sec(130), remote("phone", "c", 36_000, true), "ghost")
	if p := tr.observe(sec(135), nil, "ghost"); p == nil || p.TrackURI != "c" {
		t.Fatalf("stopping should close the current play, got %+v", p)
	}

	// The user takes over mid-track: Spotify continues the same track on the phone.
	tr.observe(sec(200), remote("ghost", "d", 0, true), "ghost")
	tr.observe(sec(250), remote("ghost", "d", 50_000, true), "ghost")
	tr.observe(sec(260), remote("phone", "d", 60_000, true), "ghost")
	tr.observe(sec(300), remote("phone", "d", 100_000, true), "ghost")
	p = tr.observe(sec(305), nil, "ghost")
	if p == nil || p.AFKMS != 60_000 || !p.AFK || p.PlayedMS != 100_000 || p.Device != "phone" {
		t.Fatalf("handover mid-track: want 60 s AFK credit of 100 s, got %+v", p)
	}
}
