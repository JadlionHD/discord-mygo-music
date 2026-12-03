package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

const threeTracks = `{
  "queue": [
    {"id":"a","source":"youtube-music","name":"A Song","artists":[{"id":"1","name":"An Artist"}],
     "album":{"id":"","name":"An Album","imageUrl":"https://example.test/c.jpg"},"duration":262000,
     "url":"https://music.youtube.com/watch?v=a"}
  ],
  "at": 0,
  "shuffle": false,
  "position": 133854
}`

// storeWith writes a session.json, aged by age, and answers a store reading it.
func storeWith(t *testing.T, age time.Duration) *session.Store {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "session.json")
	if err := os.WriteFile(path, []byte(threeTracks), 0o644); err != nil {
		t.Fatal(err)
	}
	written := time.Now().Add(-age)
	if err := os.Chtimes(path, written, written); err != nil {
		t.Fatal(err)
	}
	return session.NewAt(filepath.Join(dir, "session.json"), filepath.Join(dir, "settings.json"))
}

func TestNowReadsTheQueue(t *testing.T) {
	pb := fromSession(storeWith(t, time.Second))
	if pb == nil {
		t.Fatal("fromSession found nothing in a fresh session")
	}
	if pb.Title != "A Song" || pb.Artist != "An Artist" {
		t.Fatalf("playback is %q by %q, want the queue's track", pb.Title, pb.Artist)
	}
	if pb.Status != Playing {
		t.Fatalf("status is %q, want playing", pb.Status)
	}
	if pb.Position != 133.854 {
		t.Fatalf("position is %v, want the session's milliseconds as seconds", pb.Position)
	}
	if pb.Duration != 262 {
		t.Fatalf("duration is %v, want the track's milliseconds as seconds", pb.Duration)
	}
	if pb.StartTime == 0 || pb.EndTime <= pb.StartTime {
		t.Fatalf("timeline is %d..%d, want a start and a later end", pb.StartTime, pb.EndTime)
	}
	if pb.ImageURL != "https://example.test/c.jpg" || pb.Source != "youtube-music" {
		t.Fatalf("playback is %+v, want the track's artwork and source", pb)
	}
}

func TestNowIgnoresAStaleQueue(t *testing.T) {
	// MyGo writes as it plays: a session left this long is one that stopped.
	if pb := fromSession(storeWith(t, 10*time.Minute)); pb != nil {
		t.Fatalf("fromSession answered %q from a stale session", pb.Title)
	}
}

func TestNowKeepsAPausedSessionShowing(t *testing.T) {
	// A paused player writes nothing either, and its track still shows.
	if pb := fromSession(storeWith(t, 4*time.Minute)); pb == nil {
		t.Fatal("fromSession dropped a track that may just be paused")
	}
}
