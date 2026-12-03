// Package presence builds the activity Discord shows for what MyGo plays, as
// Discord's schema allows: lengths within bounds, an artist it accepts, and
// only web addresses where it takes addresses.
package presence

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/JadlionHD/discord-mygo-music/internal/media"
	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

// DefaultIcon is what shows when a track has no artwork Discord can fetch.
const DefaultIcon = "https://raw.githubusercontent.com/egoist/mygo-music/main/resources/icon.png"

// DownloadURL is the plugin's second button, which every activity has.
const DownloadURL = "https://music.egoist.dev/"

// Activity is what a SET_ACTIVITY frame carries.
type Activity struct {
	Type       int         `json:"type"`
	Name       string      `json:"name"`
	Details    string      `json:"details"`
	State      string      `json:"state,omitempty"`
	Assets     Assets      `json:"assets"`
	Timestamps *Timestamps `json:"timestamps,omitempty"`
	Buttons    []Button    `json:"buttons"`
	Metadata   Metadata    `json:"metadata"`
}

// Assets are the pictures an activity shows.
type Assets struct {
	LargeImage string `json:"large_image"`
	LargeText  string `json:"large_text"`
	SmallImage string `json:"small_image"`
	SmallText  string `json:"small_text"`
}

// Timestamps are where the track's progress bar starts and ends.
type Timestamps struct {
	Start int64 `json:"start"`
	End   int64 `json:"end,omitempty"`
}

// Button is a link under the activity.
type Button struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Metadata is what Discord reads to know a button's address.
type Metadata struct {
	ButtonURLs []string `json:"button_urls"`
}

// Build is the activity for what plays, with the queue item it matched and the
// source MyGo has selected, and the key that says when the activity changed.
// It answers false for playback that isn't playing, which clears the presence.
func Build(pb media.Playback, details session.Track, matched bool, activeSource string) (Activity, string, bool) {
	if pb.Status == media.Stopped || pb.Title == "" {
		return Activity{}, "", false
	}

	isPaused := pb.Status == media.Paused
	duration := max(pb.Duration, 0)
	start := pb.StartTime
	end := pb.EndTime

	if duration == 0 && matched {
		duration = float64(details.Duration) / 1000
	}
	if end <= start && duration > 0 && start > 0 {
		end = start + int64(duration)
	}

	title := fit(pb.Title, 2, 128)
	artist := pb.Artist

	state := artist
	if isPaused {
		if artist != "" {
			state = artist + " (Paused)"
		} else {
			state = "Paused"
		}
	}

	songURL := pb.URL
	if songURL == "" && matched {
		songURL = details.URL
	}
	songSource := pickSource(pb, details, matched, activeSource)
	if songURL == "" && songSource != "" {
		id := ""
		if matched {
			id = details.ID
		}
		songURL = synthesizeURL(songSource, id, pb.Title, artist)
	}
	sourceLabel := SourceLabel(songSource, songURL)

	cover := DefaultIcon
	if isWebURL(pb.ImageURL) {
		cover = pb.ImageURL
	} else if matched && isWebURL(details.Album.ImageURL) {
		cover = details.Album.ImageURL
	}

	header := title
	if artist != "" {
		header = artist + " - " + title
	}

	activity := Activity{
		Type:    2,
		Name:    fit(header, 2, 128),
		Details: title,
		Assets: Assets{
			LargeImage: cover,
			LargeText:  fit(albumText(pb.Album, title), 2, 128),
			SmallImage: DefaultIcon,
			SmallText:  "MyGo Music",
		},
	}
	// Discord turns down a state shorter than two characters, or empty.
	if len(strings.TrimSpace(state)) >= 2 {
		activity.State = fit(state, 2, 128)
	}
	if isPaused {
		activity.Assets.SmallText = "MyGo Music (Paused)"
	}

	if !isPaused && start > 0 {
		activity.Timestamps = &Timestamps{Start: start}
		if end > start {
			activity.Timestamps.End = end
		}
	}

	if sourceLabel != "" && isWebURL(songURL) && len(songURL) <= 512 {
		activity.Buttons = append(activity.Buttons, Button{
			Label: cut("Listen on "+sourceLabel, 32),
			URL:   songURL,
		})
	}
	activity.Buttons = append(activity.Buttons, Button{Label: "Download MyGo Music", URL: DownloadURL})
	for _, b := range activity.Buttons {
		activity.Metadata.ButtonURLs = append(activity.Metadata.ButtonURLs, b.URL)
	}

	// The artwork is in the key: a cover that resolves later shows at once.
	key := strings.Join([]string{
		pb.Title, artist, pb.Album, pb.Status,
		boolText(isPaused), intText(start), sourceLabel, songURL, cover,
	}, "|")
	return activity, key, true
}

// pickSource is where the track plays: the queue item's source, then the one
// MyGo has selected, then what the media session says.
func pickSource(pb media.Playback, details session.Track, matched bool, activeSource string) string {
	if matched && details.Source != "" {
		return details.Source
	}
	if activeSource != "" {
		return activeSource
	}
	lower := strings.ToLower(pb.Source)
	if pb.Source != "" && !strings.Contains(lower, "mygo") &&
		!strings.Contains(lower, "egoist") && !strings.Contains(lower, "windows") {
		return pb.Source
	}
	return ""
}

// SourceLabel is the service's name, as the button says it. A source whose
// address is on this machine, or isn't a web page, has no label: there is
// nothing to listen on.
func SourceLabel(source, page string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	u := strings.TrimSpace(page)

	switch s {
	case "local", "file", "offline", "library", "my-computer":
		return ""
	}
	if !isWebURL(u) {
		return ""
	}
	lower := strings.ToLower(u)
	if strings.Contains(lower, "localhost") || strings.Contains(lower, "127.0.0.1") || strings.Contains(lower, "::1") {
		return ""
	}

	// The address says more than the source's name does.
	switch {
	case strings.Contains(lower, "music.youtube.com"):
		return "YouTube Music"
	case strings.Contains(lower, "youtube.com"), strings.Contains(lower, "youtu.be"):
		return "YouTube"
	case strings.Contains(lower, "spotify.com"):
		return "Spotify"
	case strings.Contains(lower, "163.com"), strings.Contains(lower, "music.126.net"):
		return "NetEase"
	case strings.Contains(lower, "bilibili.com"):
		return "Bilibili"
	case strings.Contains(lower, "soundcloud.com"):
		return "SoundCloud"
	case strings.Contains(lower, "music.apple.com"):
		return "Apple Music"
	case strings.Contains(lower, "bandcamp.com"):
		return "Bandcamp"
	case strings.Contains(lower, "deezer.com"):
		return "Deezer"
	case strings.Contains(lower, "tidal.com"):
		return "Tidal"
	case strings.Contains(lower, "qq.com"):
		return "QQ Music"
	}

	switch {
	case s == "youtube-music" || s == "ytmusic":
		return "YouTube Music"
	case s == "youtube":
		return "YouTube"
	case s == "spotify" || s == "mygotify":
		return "Spotify"
	case strings.Contains(s, "netease") || s == "163" || s == "cloudmusic":
		return "NetEase"
	case s == "bilibili":
		return "Bilibili"
	case s == "soundcloud":
		return "SoundCloud"
	case s == "apple" || s == "applemusic":
		return "Apple Music"
	case s == "bandcamp":
		return "Bandcamp"
	case s == "deezer":
		return "Deezer"
	case s == "tidal":
		return "Tidal"
	case strings.Contains(s, "qqmusic") || s == "qq":
		return "QQ Music"
	}

	switch s {
	case "", "web", "stream", "unknown", "http", "https", "mpris", "mediaremote":
		return ""
	}
	if strings.Contains(s, "mygo") {
		return ""
	}
	return cut(titleCase(strings.TrimSpace(dashRun.ReplaceAllString(source, " "))), 20)
}

// synthesizeURL is the page a track plays on, for the sources whose addresses
// follow from an id, and a search for it when there is no id.
func synthesizeURL(source, id, title, artist string) string {
	s := strings.ToLower(strings.TrimSpace(source))
	q := url.QueryEscape(strings.TrimSpace(title + " " + artist))

	switch {
	case s == "youtube-music" || s == "ytmusic" || s == "youtube":
		if id != "" {
			return "https://music.youtube.com/watch?v=" + id
		}
		return "https://music.youtube.com/search?q=" + q
	case s == "spotify" || s == "mygotify":
		if id != "" {
			return "https://open.spotify.com/track/" + id
		}
		return "https://open.spotify.com/search/" + q
	case strings.Contains(s, "netease") || s == "163" || s == "cloudmusic":
		if id != "" {
			return "https://music.163.com/#/song?id=" + id
		}
		return "https://music.163.com/#/search/m/?s=" + q + "&type=1"
	case s == "bilibili":
		if id != "" {
			return "https://www.bilibili.com/video/" + id
		}
		return "https://search.bilibili.com/all?keyword=" + q
	}
	return ""
}

// DirectURL says whether a page is one a listener lands on the track itself,
// rather than a search for it.
func DirectURL(page string) bool {
	return directURL.MatchString(page)
}

var directURL = regexp.MustCompile(`watch\?v=|/track/|/song\?id=|/video/`)

var dashRun = regexp.MustCompile(`[-_]+`)

func albumText(album, title string) string {
	if album != "" {
		return album
	}
	return title
}

func isWebURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

// fit keeps text between the shortest and longest Discord takes: padded to the
// shortest, and cut to the longest, marked with an ellipsis.
func fit(text string, shortest, longest int) string {
	runes := []rune(text)
	if len(runes) > longest {
		runes = append(runes[:longest-3], '.', '.', '.')
	}
	for len(runes) < shortest {
		runes = append(runes, ' ')
	}
	return string(runes)
}

func cut(text string, longest int) string {
	runes := []rune(text)
	if len(runes) <= longest {
		return text
	}
	return string(runes[:longest])
}

func titleCase(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		r := []rune(w)
		words[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return strings.Join(words, " ")
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func intText(n int64) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}
