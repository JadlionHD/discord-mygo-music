package media

import (
	"math"
	"time"

	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

// staleAfter is how long a session.json that stops changing still speaks for
// MyGo: a player writes as it plays, so one silent this long has stopped, or
// was closed.
const staleAfter = 300 * time.Second

// fromSession is what the queue MyGo writes says plays: the track the queue
// pointer is on, and how far into it MyGo was when it last wrote.
func fromSession(store *session.Store) *Playback {
	playing, ok := store.Playing()
	if !ok {
		return nil
	}

	pos := float64(playing.Position) / 1000
	dur := float64(playing.Track.Duration) / 1000

	// A player writes as it plays: one that stopped writing has stopped, or was
	// closed, so its last track is no longer what plays. The wait is long
	// because a pause writes nothing either, and a paused track still shows.
	if time.Since(playing.Written) > staleAfter {
		return nil
	}

	// Where the track began: the moment the queue was written, less how far in
	// it was then. Reading the clock now instead would move the start with every
	// polling tick, which reads as a seek and sends the presence again and again.
	written := playing.Written.Unix()
	start := written - int64(math.Round(pos))
	p := &Playback{
		Title:     playing.Track.Name,
		Artist:    playing.Track.ArtistLine(),
		Album:     playing.Track.Album.Name,
		Status:    Playing,
		Position:  pos,
		Duration:  dur,
		StartTime: start,
		URL:       playing.Track.URL,
		ImageURL:  playing.Track.Album.ImageURL,
		Source:    playing.Track.Source,
	}
	if dur > 0 {
		p.EndTime = start + int64(math.Round(dur))
	}
	return p
}
