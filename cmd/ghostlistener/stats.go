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
	Date        string `json:"date"` // YYYY-MM-DD in the server's time zone
	AFKMS       int    `json:"afk_ms"`
	UserMS      int    `json:"user_ms"`
	AFKStreams  int    `json:"afk_streams"`
	UserStreams int    `json:"user_streams"`
}

type CountItem struct {
	URI      string `json:"uri,omitempty"`   // tracks and albums from the log; artists once looked up
	Image    string `json:"image,omitempty"` // albums from the log; the stats handler fills in the rest
	Name     string `json:"name"`
	Detail   string `json:"detail,omitempty"` // artists, for tracks and albums
	Plays    int    `json:"plays"`
	AFKPlays int    `json:"afk_plays"`
	TotalMS  int    `json:"total_ms"`
	AFKMS    int    `json:"afk_ms"`
}

type HourStat struct {
	Hour    int `json:"hour"` // 0-23 in the server's time zone
	AFKMS   int `json:"afk_ms"`
	UserMS  int `json:"user_ms"`
	Streams int `json:"streams"`
}

type DeviceStat struct {
	Name       string `json:"name"`
	Streams    int    `json:"streams"`
	AFKStreams int    `json:"afk_streams"`
	TotalMS    int    `json:"total_ms"`
	AFKMS      int    `json:"afk_ms"`
}

type RecentPlay struct {
	StartedAt  time.Time `json:"started_at"`
	Name       string    `json:"name"`
	Artists    string    `json:"artists"`
	DurationMS int       `json:"duration_ms"`
	PlayedMS   int       `json:"played_ms"`
	Device     string    `json:"device"`
	AFKMS      int       `json:"afk_ms"`
	AFK        bool      `json:"afk"`
}

type Stats struct {
	Days              []DayStat    `json:"days"` // oldest first, one entry per day
	Streams           int          `json:"streams"`
	AFKStreams        int          `json:"afk_streams"`
	AFKMS             int          `json:"afk_ms"`
	UserMS            int          `json:"user_ms"`
	UniqueTracks      int          `json:"unique_tracks"`
	UniqueArtists     int          `json:"unique_artists"`
	ActiveDays        int          `json:"active_days"`
	CurrentStreakDays int          `json:"current_streak_days"`
	LongestStreakDays int          `json:"longest_streak_days"` // within the period
	PreviousMS        int          `json:"previous_ms"`         // listening in the period before this one
	NewArtists        *int         `json:"new_artists"`         // null when the log has nothing older to compare with
	TopTracks         []CountItem  `json:"top_tracks"`
	TopArtists        []CountItem  `json:"top_artists"`
	TopAlbums         []CountItem  `json:"top_albums"`
	Hours             []HourStat   `json:"hours"`
	Devices           []DeviceStat `json:"devices"`
	Recent            []RecentPlay `json:"recent"`
}

// thisYear asks Stats for the calendar year so far, as Spotify Wrapped does.
const thisYear = 0

// Stats sums the play log over the last `days` days, today included, or over
// thisYear.
// Reads the whole log per request; fine for a year of plays
// (~150k lines), index or SQLite if it ever gets slow.
func (s *Store) Stats(days int) (Stats, error) {
	return s.statsAt(time.Now(), days)
}

func (s *Store) statsAt(now time.Time, days int) (Stats, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	year := days == thisYear
	if year {
		days = now.YearDay()
	}
	start := today.AddDate(0, 0, -(days - 1))
	// Compare with the days just before, or with the same dates last year.
	prevStart, prevEnd := start.AddDate(0, 0, -days), start
	if year {
		prevStart, prevEnd = start.AddDate(-1, 0, 0), today.AddDate(-1, 0, 1)
	}
	out := Stats{
		Days:       make([]DayStat, days),
		Hours:      make([]HourStat, 24),
		TopTracks:  []CountItem{},
		TopArtists: []CountItem{},
		TopAlbums:  []CountItem{},
		Devices:    []DeviceStat{},
		Recent:     []RecentPlay{},
	}
	index := map[string]int{}
	for i := range out.Days {
		d := start.AddDate(0, 0, i).Format(time.DateOnly)
		out.Days[i].Date, index[d] = d, i
	}
	for h := range out.Hours {
		out.Hours[h].Hour = h
	}
	tracks, artists, albums := map[string]*CountItem{}, map[string]*CountItem{}, map[string]*CountItem{}
	older := map[string]bool{} // artists played before the period
	devices := map[string]*DeviceStat{}
	count := func(m map[string]*CountItem, key, name, detail string, afk bool, playedMS, afkMS int) {
		c := m[key]
		if c == nil {
			c = &CountItem{Name: name, Detail: detail}
			if strings.HasPrefix(key, "spotify:") {
				c.URI = key
			}
			m[key] = c
		}
		c.Plays++
		if afk {
			c.AFKPlays++
		}
		c.TotalMS += playedMS
		c.AFKMS += afkMS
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

	const maxRecent = 30
	recentBuf := make([]RecentPlay, 0, maxRecent)

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var p Play
		if json.Unmarshal(sc.Bytes(), &p) != nil {
			continue // a torn last line after a crash; skip it
		}
		local := p.StartedAt.In(now.Location())
		i, ok := index[local.Format(time.DateOnly)]
		if !ok {
			if local.Before(start) {
				for _, a := range strings.Split(p.Artists, ", ") {
					older[a] = true
				}
			}
			if !local.Before(prevStart) && local.Before(prevEnd) {
				out.PreviousMS += p.PlayedMS
			}
			continue
		}
		afkMS := min(p.AFKMS, p.PlayedMS)
		userMS := p.PlayedMS - afkMS
		out.Days[i].AFKMS += afkMS
		out.Days[i].UserMS += userMS
		out.AFKMS += afkMS
		out.UserMS += userMS
		out.Streams++
		if p.AFK {
			out.AFKStreams++
			out.Days[i].AFKStreams++
		} else {
			out.Days[i].UserStreams++
		}

		h := local.Hour()
		out.Hours[h].AFKMS += afkMS
		out.Hours[h].UserMS += userMS
		out.Hours[h].Streams++

		devName := strings.TrimSpace(p.Device)
		if devName == "" {
			devName = "Unknown device"
		}
		ds := devices[devName]
		if ds == nil {
			ds = &DeviceStat{Name: devName}
			devices[devName] = ds
		}
		ds.Streams++
		if p.AFK {
			ds.AFKStreams++
		}
		ds.TotalMS += p.PlayedMS
		ds.AFKMS += afkMS

		count(tracks, p.TrackURI, p.Name, p.Artists, p.AFK, p.PlayedMS, afkMS)
		if p.AlbumURI != "" {
			count(albums, p.AlbumURI, p.Album, p.Artists, p.AFK, p.PlayedMS, afkMS)
			albums[p.AlbumURI].Image = p.AlbumImage
		}
		for _, a := range strings.Split(p.Artists, ", ") {
			if a != "" {
				count(artists, a, a, "", p.AFK, p.PlayedMS, afkMS)
			}
		}

		rp := RecentPlay{
			StartedAt:  p.StartedAt,
			Name:       p.Name,
			Artists:    p.Artists,
			DurationMS: p.DurationMS,
			PlayedMS:   p.PlayedMS,
			Device:     devName,
			AFKMS:      afkMS,
			AFK:        p.AFK,
		}
		recentBuf = append(recentBuf, rp)
		if len(recentBuf) > maxRecent {
			recentBuf = recentBuf[len(recentBuf)-maxRecent:]
		}
	}

	out.UniqueTracks = len(tracks)
	out.UniqueArtists = len(artists)
	for _, d := range out.Days {
		if d.AFKMS+d.UserMS > 0 || d.AFKStreams+d.UserStreams > 0 {
			out.ActiveDays++
		}
	}
	out.CurrentStreakDays, out.LongestStreakDays = currentStreak(out.Days), longestStreak(out.Days)
	if len(older) > 0 {
		n := 0
		for a := range artists {
			if !older[a] {
				n++
			}
		}
		out.NewArtists = &n
	}

	out.TopTracks, out.TopArtists, out.TopAlbums = top(tracks, 15), top(artists, 15), top(albums, 15)

	out.Devices = make([]DeviceStat, 0, len(devices))
	for _, d := range devices {
		out.Devices = append(out.Devices, *d)
	}
	sort.Slice(out.Devices, func(i, j int) bool {
		if out.Devices[i].TotalMS != out.Devices[j].TotalMS {
			return out.Devices[i].TotalMS > out.Devices[j].TotalMS
		}
		return out.Devices[i].Name < out.Devices[j].Name
	})

	// Reverse recentBuf so newest plays appear first.
	for i := len(recentBuf) - 1; i >= 0; i-- {
		out.Recent = append(out.Recent, recentBuf[i])
	}
	return out, sc.Err()
}

func currentStreak(days []DayStat) int {
	if len(days) == 0 {
		return 0
	}
	end := len(days) - 1
	// If nothing has played yet today, allow the streak to count up to yesterday.
	if days[end].AFKMS+days[end].UserMS == 0 && end > 0 {
		end--
	}
	streak := 0
	for i := end; i >= 0; i-- {
		if days[i].AFKMS+days[i].UserMS == 0 {
			break
		}
		streak++
	}
	return streak
}

func longestStreak(days []DayStat) int {
	longest, run := 0, 0
	for _, d := range days {
		if d.AFKMS+d.UserMS == 0 {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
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
