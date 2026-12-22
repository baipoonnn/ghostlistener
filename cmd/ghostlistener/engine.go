package main

import "time"

type Mode string

const (
	ModePlayerDown Mode = "player_down" // Soloist not connected or not paired
	ModeUnknown    Mode = "unknown"     // Web API unreachable; do nothing while blind
	ModeOff        Mode = "off"         // switched off in settings
	ModeAFK        Mode = "afk"         // our device is playing
	ModeUser       Mode = "user"        // the user is listening on another device
	ModeIdle       Mode = "idle"        // nothing playing; counting down the grace period
)

// restartCooldown stops a failing start from being retried every poll.
const restartCooldown = 2 * time.Minute

// Observation is everything one tick of the loop knows.
type Observation struct {
	Now       time.Time
	Settings  Settings
	Remote    *PlayerState // GET /me/player; nil when no device is active
	RemoteErr bool         // Web API failed this tick
	Ours      SoloistState
	OurDevice string // Soloist's device name as the Web API reports it
}

// Memory carries state between ticks.
type Memory struct {
	IdleSince    time.Time
	LastStart    time.Time
	LastTrack    string
	LastProgress int
}

type Decision struct {
	Mode  Mode
	Start bool // take over: play the chosen playlist on our device
	Pause bool // pause our device
	// StartsIn is how long until the next takeover attempt, while idle.
	StartsIn time.Duration
}

// decide is pure: same observation and memory in, same decision out.
func decide(o Observation, m *Memory) Decision {
	if !o.Ours.Connected || !o.Ours.LoggedIn {
		return Decision{Mode: ModePlayerDown}
	}
	if !o.Settings.Enabled {
		m.IdleSince = time.Time{}
		return Decision{Mode: ModeOff, Pause: o.Ours.Active && o.Ours.Status == "playing"}
	}
	if o.RemoteErr {
		return Decision{Mode: ModeUnknown}
	}

	// Trust only progress that moves: the Web API can say is_playing while a
	// player is stuck at 0 (seen with librespot in Phase 0). Moving back counts
	// too: a song on repeat, or a seek, starts the same track over.
	r := o.Remote
	playing := r != nil && r.IsPlaying && r.Item != nil
	progressing := false
	if playing {
		progressing = r.Item.URI != m.LastTrack || r.ProgressMS != m.LastProgress
		m.LastTrack, m.LastProgress = r.Item.URI, r.ProgressMS
	} else {
		m.LastTrack, m.LastProgress = "", 0
	}

	if progressing {
		m.IdleSince = time.Time{}
		if r.Device.Name == o.OurDevice {
			return Decision{Mode: ModeAFK}
		}
		return Decision{Mode: ModeUser}
	}

	if m.IdleSince.IsZero() {
		m.IdleSince = o.Now
	}
	grace := time.Duration(max(o.Settings.GraceMinutes, 1)) * time.Minute
	next := m.IdleSince.Add(grace)
	if cool := m.LastStart.Add(restartCooldown); cool.After(next) {
		next = cool
	}
	if o.Now.Before(next) {
		return Decision{Mode: ModeIdle, StartsIn: next.Sub(o.Now)}
	}
	m.LastStart = o.Now
	return Decision{Mode: ModeIdle, Start: true}
}

// countedMS is how long a track must play before Spotify counts a stream.
const countedMS = 30_000

// tracker turns player snapshots into finished plays.
type tracker struct {
	cur      *Play
	lastPos  int
	lastOurs bool
}

// observe returns a play that just ended and lasted long enough to count, or nil.
func (t *tracker) observe(now time.Time, r *PlayerState, ourDevice string) *Play {
	var done *Play
	sameTrack := t.cur != nil && r != nil && r.Item != nil && r.Item.URI == t.cur.TrackURI
	// A big jump back on the same track is a replay, so count it as a new play.
	if sameTrack && r.ProgressMS+10_000 < t.cur.PlayedMS {
		sameTrack = false
	}
	if t.cur != nil && !sameTrack {
		if t.cur.PlayedMS >= countedMS {
			done = t.cur
		}
		t.cur = nil
	}
	if r == nil || r.Item == nil {
		return done
	}
	ours := r.Device.Name == ourDevice
	if t.cur == nil {
		t.cur = &Play{
			StartedAt: now.Add(-time.Duration(r.ProgressMS) * time.Millisecond),
			TrackURI:  r.Item.URI, Name: r.Item.Name, Artists: r.Item.ArtistNames(),
			Album: r.Item.Album.Name, AlbumURI: r.Item.Album.URI, AlbumImage: midImage(r.Item.Album.Images),
			DurationMS: r.Item.DurationMS,
		}
		t.lastPos, t.lastOurs = 0, ours
	}
	// Spotify keeps the same track going when playback moves between devices,
	// so credit each stretch to the device that was playing at its start.
	if d := r.ProgressMS - t.lastPos; d > 0 && t.lastOurs {
		t.cur.AFKMS += d
	}
	t.lastPos, t.lastOurs = r.ProgressMS, ours
	t.cur.PlayedMS = max(t.cur.PlayedMS, r.ProgressMS)
	t.cur.Device = r.Device.Name
	t.cur.AFK = t.cur.AFKMS >= countedMS
	return done
}
