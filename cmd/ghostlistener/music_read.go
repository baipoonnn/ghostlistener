package main

// Reads through the music connection: library, playlists, songs.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	librespot "github.com/devgianlu/go-librespot"
	extmetadatapb "github.com/devgianlu/go-librespot/proto/spotify/extendedmetadata"
	metadatapb "github.com/devgianlu/go-librespot/proto/spotify/metadata"
	playlist4pb "github.com/devgianlu/go-librespot/proto/spotify/playlist4"
	"github.com/devgianlu/go-librespot/spclient"
	"google.golang.org/protobuf/proto"
)

// list reads one page of a playlist or rootlist.
func list(ctx context.Context, sp *spclient.Spclient, path string, from, length int) (*playlist4pb.SelectedListContent, error) {
	q := url.Values{}
	q.Set("decorate", "revision,attributes,length,owner")
	q.Set("from", strconv.Itoa(from))
	q.Set("length", strconv.Itoa(length))
	resp, err := sp.Request(ctx, "GET", path, q, nil, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Spotify answered %s", resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var out playlist4pb.SelectedListContent
	return &out, proto.Unmarshal(b, &out)
}

func playlistImage(a *playlist4pb.ListAttributes) string {
	for _, f := range a.GetFormatAttributes() {
		if f.GetKey() == "image_url" {
			return f.GetValue()
		}
	}
	if p := a.GetPicture(); len(p) > 0 {
		return "https://i.scdn.co/image/" + hex.EncodeToString(p)
	}
	return ""
}

// Library lists the playlists in the user's library, in their order. Folders
// are flattened.
func (m *Music) Library(ctx context.Context) ([]PlaylistOption, error) {
	sp, user, err := m.client()
	if err != nil {
		return nil, err
	}
	var out []PlaylistOption
	for from := 0; from < 5000; {
		page, err := list(ctx, sp, "/playlist/v2/user/"+url.PathEscape(user)+"/rootlist", from, 500)
		if err != nil {
			return nil, err
		}
		items, meta := page.GetContents().GetItems(), page.GetContents().GetMetaItems()
		for i, it := range items {
			if !strings.HasPrefix(it.GetUri(), "spotify:playlist:") {
				continue // folder markers
			}
			o := PlaylistOption{URI: it.GetUri()}
			if i < len(meta) {
				o.Name = meta[i].GetAttributes().GetName()
				o.Image = playlistImage(meta[i].GetAttributes())
				o.TrackCount = int(meta[i].GetLength())
				o.Owner = meta[i].GetOwnerUsername()
			}
			if o.Name != "" { // no attributes: deleted or unavailable
				out = append(out, o)
			}
		}
		from += len(items)
		if !page.GetContents().GetTruncated() || len(items) == 0 {
			break
		}
	}
	return out, nil
}

// Playlist returns a playlist's header and the URIs of its songs.
func (m *Music) Playlist(ctx context.Context, id string) (PlaylistOption, []string, error) {
	sp, _, err := m.client()
	if err != nil {
		return PlaylistOption{}, nil, err
	}
	var head PlaylistOption
	var uris []string
	for from := 0; from < 10000; {
		page, err := list(ctx, sp, "/playlist/v2/playlist/"+id, from, 500)
		if err != nil {
			return head, nil, err
		}
		if from == 0 {
			a := page.GetAttributes()
			head = PlaylistOption{URI: "spotify:playlist:" + id, Name: a.GetName(), Image: playlistImage(a), TrackCount: int(page.GetLength()), Owner: page.GetOwnerUsername()}
		}
		items := page.GetContents().GetItems()
		for _, it := range items {
			if strings.HasPrefix(it.GetUri(), "spotify:track:") {
				uris = append(uris, it.GetUri())
			}
		}
		from += len(items)
		if !page.GetContents().GetTruncated() || len(items) == 0 {
			break
		}
	}
	return head, uris, nil
}

// LikedSongs returns the URIs of the user's Liked Songs.
func (m *Music) LikedSongs(ctx context.Context) ([]string, error) {
	sp, user, err := m.client()
	if err != nil {
		return nil, err
	}
	var uris []string
	token := ""
	for range 50 {
		page, err := sp.CollectionPage(ctx, user, "collection", token, 300)
		if err != nil {
			return nil, err
		}
		for _, it := range page.Items {
			if !it.IsRemoved && strings.HasPrefix(it.Uri, "spotify:track:") {
				uris = append(uris, it.Uri)
			}
		}
		if token = page.NextPageToken; token == "" {
			break
		}
	}
	return uris, nil
}

// Tracks resolves any source to the URIs of its songs: all of a playlist,
// Liked Songs or an album, an artist's top songs, a song itself.
func (m *Music) Tracks(ctx context.Context, uri string) ([]string, error) {
	kind, id, _ := strings.Cut(strings.TrimPrefix(uri, "spotify:"), ":")
	switch {
	case uri == "":
		return m.LikedSongs(ctx)
	case kind == "track":
		return []string{uri}, nil
	case kind == "playlist":
		_, uris, err := m.Playlist(ctx, id)
		return uris, err
	case kind == "album":
		var al metadatapb.Album
		if err := m.extended(ctx, uri, extmetadatapb.ExtensionKind_ALBUM_V4, &al); err != nil {
			return nil, err
		}
		var uris []string
		for _, d := range al.GetDisc() {
			for _, t := range d.GetTrack() {
				if g := t.GetGid(); len(g) == 16 {
					uris = append(uris, librespot.SpotifyIdFromGid(librespot.SpotifyIdTypeTrack, g).Uri())
				}
			}
		}
		return uris, nil
	case kind == "artist":
		var ar metadatapb.Artist
		if err := m.extended(ctx, uri, extmetadatapb.ExtensionKind_ARTIST_V4, &ar); err != nil {
			return nil, err
		}
		var uris []string
		for _, tt := range ar.GetTopTrack() {
			for _, t := range tt.GetTrack() {
				if g := t.GetGid(); len(g) == 16 {
					uris = append(uris, librespot.SpotifyIdFromGid(librespot.SpotifyIdTypeTrack, g).Uri())
				}
			}
			if len(uris) > 0 {
				break // the first country's list
			}
		}
		return uris, nil
	}
	return nil, fmt.Errorf("can't read the songs of %s", uri)
}

func (m *Music) extended(ctx context.Context, uri string, kind extmetadatapb.ExtensionKind, out proto.Message) error {
	sp, _, err := m.client()
	if err != nil {
		return err
	}
	resp, err := sp.ExtendedMetadata(ctx, &extmetadatapb.BatchedEntityRequest{EntityRequest: []*extmetadatapb.EntityRequest{{
		EntityUri: uri, Query: []*extmetadatapb.ExtensionQuery{{ExtensionKind: kind}},
	}}})
	if err != nil {
		return err
	}
	for _, item := range resp.GetExtendedMetadata() {
		for _, d := range item.GetExtensionData() {
			if d.GetHeader().GetStatusCode() == 200 && d.GetExtensionData() != nil {
				return d.GetExtensionData().UnmarshalTo(out)
			}
		}
	}
	return fmt.Errorf("Spotify had no details for %s", uri)
}

// Songs returns name, artists, album and cover for each track URI, in order,
// reading what it doesn't know yet in batches.
func (m *Music) Songs(ctx context.Context, uris []string) ([]SearchItem, error) {
	sp, _, err := m.client()
	if err != nil {
		return nil, err
	}
	m.metaMu.Lock()
	var missing []string
	for _, u := range uris {
		if _, ok := m.meta[u]; !ok {
			missing = append(missing, u)
		}
	}
	m.metaMu.Unlock()

	for len(missing) > 0 {
		n := min(len(missing), 200)
		req := &extmetadatapb.BatchedEntityRequest{}
		for _, u := range missing[:n] {
			req.EntityRequest = append(req.EntityRequest, &extmetadatapb.EntityRequest{
				EntityUri: u, Query: []*extmetadatapb.ExtensionQuery{{ExtensionKind: extmetadatapb.ExtensionKind_TRACK_V4}},
			})
		}
		missing = missing[n:]
		resp, err := sp.ExtendedMetadata(ctx, req)
		if err != nil {
			return nil, err
		}
		m.metaMu.Lock()
		for _, item := range resp.GetExtendedMetadata() {
			for _, d := range item.GetExtensionData() {
				var t metadatapb.Track
				if d.GetHeader().GetStatusCode() != 200 || d.GetExtensionData() == nil || d.GetExtensionData().UnmarshalTo(&t) != nil {
					continue
				}
				m.meta[d.GetEntityUri()] = songItem(d.GetEntityUri(), &t)
			}
		}
		m.metaMu.Unlock()
	}

	out := make([]SearchItem, 0, len(uris))
	m.metaMu.Lock()
	defer m.metaMu.Unlock()
	for _, u := range uris {
		if s, ok := m.meta[u]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func songItem(uri string, t *metadatapb.Track) SearchItem {
	var artists []string
	for _, a := range t.GetArtist() {
		artists = append(artists, a.GetName())
	}
	al := t.GetAlbum()
	s := SearchItem{
		URI:        uri,
		Name:       t.GetName(),
		Detail:     strings.Join(artists, ", "),
		AlbumName:  al.GetName(),
		DurationMS: int(t.GetDuration()),
	}
	if g := al.GetGid(); len(g) == 16 {
		s.AlbumURI = librespot.SpotifyIdFromGid(librespot.SpotifyIdTypeAlbum, g).Uri()
	}
	images := al.GetCoverGroup().GetImage()
	if len(images) == 0 {
		images = al.GetCover()
	}
	for _, img := range images {
		if s.AlbumImage == "" || img.GetSize() == metadatapb.Image_DEFAULT {
			s.AlbumImage = "https://i.scdn.co/image/" + hex.EncodeToString(img.GetFileId())
		}
	}
	s.Image = s.AlbumImage
	return s
}

// OwnerName returns a Spotify user's display name, or "" if unknown. Names are
// read once and kept.
func (m *Music) OwnerName(ctx context.Context, username string) string {
	m.metaMu.Lock()
	name, ok := m.meta["user:"+username]
	m.metaMu.Unlock()
	if ok {
		return name.Name
	}
	sp, _, err := m.client()
	if err != nil {
		return ""
	}
	resp, err := sp.Request(ctx, "GET", "/user-profile-view/v3/profile/"+url.PathEscape(username), nil, nil, nil)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var p struct {
		Name string `json:"name"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&p) != nil {
		return ""
	}
	m.metaMu.Lock()
	m.meta["user:"+username] = SearchItem{Name: p.Name}
	m.metaMu.Unlock()
	return p.Name
}

// mosaic is Spotify's cover for a playlist without a picture: the first four
// different album covers in a grid, or the first cover when there are fewer.
func mosaic(songs []SearchItem) string {
	var ids []string
	for _, s := range songs {
		_, id, ok := strings.Cut(s.AlbumImage, "/image/")
		if ok && !slices.Contains(ids, id) {
			if ids = append(ids, id); len(ids) == 4 {
				return "https://mosaic.scdn.co/640/" + strings.Join(ids, "")
			}
		}
	}
	if len(songs) > 0 {
		return songs[0].AlbumImage
	}
	return ""
}

// Cover returns a playlist's mosaic from its first songs, read once and kept.
func (m *Music) Cover(ctx context.Context, uri string) string {
	m.metaMu.Lock()
	c, ok := m.meta["cover:"+uri]
	m.metaMu.Unlock()
	if ok {
		return c.Image
	}
	sp, _, err := m.client()
	if err != nil {
		return ""
	}
	page, err := list(ctx, sp, "/playlist/v2/playlist/"+strings.TrimPrefix(uri, "spotify:playlist:"), 0, 20)
	if err != nil {
		return ""
	}
	var uris []string
	for _, it := range page.GetContents().GetItems() {
		if strings.HasPrefix(it.GetUri(), "spotify:track:") {
			uris = append(uris, it.GetUri())
		}
	}
	songs, err := m.Songs(ctx, uris)
	if err != nil {
		return ""
	}
	img := mosaic(songs)
	m.metaMu.Lock()
	m.meta["cover:"+uri] = SearchItem{Image: img}
	m.metaMu.Unlock()
	return img
}
