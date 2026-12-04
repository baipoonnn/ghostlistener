package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type DayStat struct {
	Date   string `json:"date"` // YYYY-MM-DD in the server's time zone
	AFKMS  int    `json:"afk_ms"`
	UserMS int    `json:"user_ms"`
}

type CountItem struct {
	Name     string `json:"name"`
	Detail   string `json:"detail,omitempty"` // artists, for tracks
	Plays    int    `json:"plays"`
	AFKPlays int    `json:"afk_plays"`
}

type Stats struct {
	Days       []DayStat   `json:"days"` // oldest first, one entry per day
	Streams    int         `json:"streams"`
	AFKStreams int         `json:"afk_streams"`
	AFKMS      int         `json:"afk_ms"`
	UserMS     int         `json:"user_ms"`
	TopTracks  []CountItem `json:"top_tracks"`
	TopArtists []CountItem `json:"top_artists"`
}

// Stats sums the play log over the last `days` days, today included.
// Reads the whole log per request; fine for a year of plays
// (~150k lines), index or SQLite if it ever gets slow.
func (s *Store) Stats(days int) (Stats, error) {
	return s.statsAt(time.Now(), days)
}

func (s *Store) statsAt(now time.Time, days int) (Stats, error) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(days - 1))
	out := Stats{Days: make([]DayStat, days)}
	index := map[string]int{}
	for i := range out.Days {
		d := start.AddDate(0, 0, i).Format(time.DateOnly)
		out.Days[i].Date, index[d] = d, i
	}
	tracks, artists := map[string]*CountItem{}, map[string]*CountItem{}
	count := func(m map[string]*CountItem, key, name, detail string, afk bool) {
		c := m[key]
		if c == nil {
			c = &CountItem{Name: name, Detail: detail}
			m[key] = c
		}
		c.Plays++
		if afk {
			c.AFKPlays++
		}
	}

	s.mu.Lock()
	f, err := os.Open(filepath.Join(s.dir, "plays.jsonl"))
	s.mu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var p Play
		if json.Unmarshal(sc.Bytes(), &p) != nil {
			continue // a torn last line after a crash; skip it
		}
		i, ok := index[p.StartedAt.In(now.Location()).Format(time.DateOnly)]
		if !ok {
			continue
		}
		afkMS := min(p.AFKMS, p.PlayedMS)
		out.Days[i].AFKMS += afkMS
		out.Days[i].UserMS += p.PlayedMS - afkMS
		out.AFKMS += afkMS
		out.UserMS += p.PlayedMS - afkMS
		out.Streams++
		if p.AFK {
			out.AFKStreams++
		}
		count(tracks, p.TrackURI, p.Name, p.Artists, p.AFK)
		for _, a := range strings.Split(p.Artists, ", ") {
			if a != "" {
				count(artists, a, a, "", p.AFK)
			}
		}
	}
	out.TopTracks, out.TopArtists = top(tracks, 10), top(artists, 10)
	return out, sc.Err()
}

func top(m map[string]*CountItem, n int) []CountItem {
	all := make([]CountItem, 0, len(m))
	for _, c := range m {
		all = append(all, *c)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Plays != all[j].Plays {
			return all[i].Plays > all[j].Plays
		}
		return all[i].Name < all[j].Name
	})
	return all[:min(n, len(all))]
}
