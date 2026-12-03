// Package session reads what MyGo Music writes to disk: the queue it is
// playing from, where it is in that queue, and which source it is on.
package session

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Artist is who made a track.
type Artist struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Album is what a track is on.
type Album struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl"`
}

// Track is a queue item of session.json.
type Track struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"`
	Name     string   `json:"name"`
	Artists  []Artist `json:"artists"`
	Album    Album    `json:"album"`
	Duration int64    `json:"duration"` // milliseconds
	URL      string   `json:"url"`
}

// ArtistLine is the artists' names, as one line.
func (t Track) ArtistLine() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// Data is session.json: the queue, the order it plays in, and how far in the
// track at the pointer MyGo is.
type Data struct {
	Queue    []Track `json:"queue"`
	Order    []int   `json:"order"`
	At       int     `json:"at"`
	Shuffle  bool    `json:"shuffle"`
	Position int64   `json:"position"` // milliseconds
}

// Store reads session.json and settings.json, keeping the last read of each
// until the file changes.
type Store struct {
	sessionPath  string
	settingsPath string

	mu            sync.Mutex
	data          *Data
	dataModTime   time.Time
	source        string
	sourceModTime time.Time
}

// New reads from the places MyGo keeps its state on this system.
func New() *Store {
	dir := Dir()
	return &Store{
		sessionPath:  dir + string(os.PathSeparator) + "session.json",
		settingsPath: dir + string(os.PathSeparator) + "settings.json",
	}
}

// NewAt reads from the given files, for a caller that knows where they are.
func NewAt(sessionPath, settingsPath string) *Store {
	return &Store{sessionPath: sessionPath, settingsPath: settingsPath}
}

// Session answers session.json, or nil before MyGo writes one. force reads it
// again even if the file says it hasn't changed, for a caller waiting on a
// queue that's about to be written.
func (s *Store) Session(force bool) *Data {
	s.mu.Lock()
	defer s.mu.Unlock()

	modTime, ok := modTimeOf(s.sessionPath)
	if !ok {
		return nil
	}
	if !force && s.data != nil && modTime.Equal(s.dataModTime) {
		return s.data
	}
	var data Data
	if !readJSON(s.sessionPath, &data) {
		return s.data
	}
	s.data, s.dataModTime = &data, modTime
	return s.data
}

// ActiveSource is the source MyGo's settings have selected, such as
// youtube-music, or "" before it has one.
func (s *Store) ActiveSource(force bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	modTime, ok := modTimeOf(s.settingsPath)
	if !ok {
		return s.source
	}
	if !force && s.source != "" && modTime.Equal(s.sourceModTime) {
		return s.source
	}
	var settings struct {
		Source string `json:"source"`
	}
	if !readJSON(s.settingsPath, &settings) {
		return s.source
	}
	s.source, s.sourceModTime = settings.Source, modTime
	return s.source
}

// Playing is the track the queue pointer is on, which is the one MyGo plays,
// with how far into it MyGo was when it last wrote the session.
type Playing struct {
	Track
	Position int64     // milliseconds
	Written  time.Time // when session.json said so
}

// Playing answers the queue pointer's track, or false before MyGo writes a
// queue.
func (s *Store) Playing() (Playing, bool) {
	data := s.Session(false)
	if data == nil {
		return Playing{}, false
	}
	idx := data.At
	if data.Shuffle && idx >= 0 && idx < len(data.Order) {
		idx = data.Order[idx]
	}
	if idx < 0 || idx >= len(data.Queue) {
		return Playing{}, false
	}
	if data.Queue[idx].Name == "" {
		return Playing{}, false
	}
	s.mu.Lock()
	written := s.dataModTime
	s.mu.Unlock()
	return Playing{Track: data.Queue[idx], Position: data.Position, Written: written}, true
}

// Details is the queue item a title and artist name, which is the one with the
// album artwork and the page to listen on when the media session doesn't say.
// It looks around the queue pointer first, then scores the whole queue. force
// reads session.json again, for a caller waiting on the write that follows a
// track starting.
func (s *Store) Details(title, artist string, force bool) (Track, bool) {
	data := s.Session(force)
	if data == nil || len(data.Queue) == 0 {
		return Track{}, false
	}
	activeSource := s.ActiveSource(force)
	nTitle, nArtist := normalize(title), normalize(artist)
	cTitle := cleanTitle(title)

	for _, testAt := range []int{data.At, data.At + 1, data.At - 1, data.At + 2, data.At - 2} {
		if testAt < 0 {
			continue
		}
		idx := testAt
		if data.Shuffle && idx < len(data.Order) {
			idx = data.Order[idx]
		}
		if idx >= len(data.Queue) {
			continue
		}
		cur := data.Queue[idx]
		if cur.Name == "" {
			continue
		}
		curTitle, curClean := normalize(cur.Name), cleanTitle(cur.Name)
		curArtist := normalize(cur.ArtistLine())

		titleMatch := curTitle == nTitle ||
			(cTitle != "" && curClean == cTitle) ||
			(nTitle != "" && strings.Contains(curTitle, nTitle)) ||
			(curTitle != "" && strings.Contains(nTitle, curTitle))
		artistMatch := nArtist == "" || curArtist == "" ||
			strings.Contains(curArtist, nArtist) || strings.Contains(nArtist, curArtist)

		// A known active source is worth more than a loose title match.
		if titleMatch && artistMatch &&
			(activeSource == "" || cur.Source == "" || cur.Source == activeSource || curTitle == nTitle) {
			return cur, true
		}
	}

	best, bestScore := Track{}, 0
	for _, cur := range data.Queue {
		if cur.Name == "" {
			continue
		}
		curTitle, curClean := normalize(cur.Name), cleanTitle(cur.Name)
		curArtist := normalize(cur.ArtistLine())

		bothArtists := len(nArtist) >= 2 && len(curArtist) >= 2
		artistMatch := !bothArtists || strings.Contains(curArtist, nArtist) || strings.Contains(nArtist, curArtist)
		if !artistMatch {
			continue
		}
		sourceMatches := activeSource == "" || cur.Source == "" || cur.Source == activeSource

		score := 0
		switch {
		case curTitle == nTitle && artistMatch:
			score = pick(sourceMatches, 100, 70)
		case cTitle != "" && curClean == cTitle && artistMatch:
			score = pick(sourceMatches, 90, 65)
		case cTitle != "" && (strings.Contains(curClean, cTitle) || strings.Contains(cTitle, curClean)) && artistMatch:
			score = pick(sourceMatches, 80, 55)
		case curTitle == nTitle:
			score = pick(sourceMatches, 70, 50)
		}
		if score > bestScore {
			best, bestScore = cur, score
		}
	}
	if bestScore >= 65 {
		return best, true
	}
	return Track{}, false
}

func pick(ok bool, when, otherwise int) int {
	if ok {
		return when
	}
	return otherwise
}

// normalize keeps only letters and digits, lowercased, so that the same title
// written with different punctuation compares equal.
func normalize(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}

// bracketNotes are the titles' asides that aren't part of the title, such as
// "(Official Video)" or "[feat. Someone]".
var bracketNotes = regexp.MustCompile(`(?i)\s*[\(\[](feat\.?|ft\.?|official|video|mv|audio|remix|lyrics?|full version).*?[\)\]]`)

func cleanTitle(text string) string {
	if text == "" {
		return ""
	}
	return normalize(bracketNotes.ReplaceAllString(text, ""))
}

func modTimeOf(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

func readJSON(path string, into any) bool {
	b, err := os.ReadFile(path)
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		return false
	}
	return json.Unmarshal(b, into) == nil
}
