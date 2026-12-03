package session

import (
	"os"
	"testing"
)

// queue is a session.json with three tracks, shuffled, on the second one.
const queue = `{
  "queue": [
    {"id":"a","source":"youtube-music","name":"First Song","artists":[{"id":"1","name":"Artist One"}],
     "album":{"id":"","name":"","imageUrl":""},"duration":200000,"url":"https://music.youtube.com/watch?v=a"},
    {"id":"b","source":"youtube-music","name":"DEMON'S SHOT","artists":[{"id":"2","name":"Aiobahn"},{"id":"3","name":"DEMONDICE"}],
     "album":{"id":"","name":"","imageUrl":"https://i.ytimg.com/vi/b/hq.jpg"},"duration":262000,"url":"https://music.youtube.com/watch?v=b"},
    {"id":"c","source":"spotify","name":"Third Song (Official Video)","artists":[{"id":"4","name":"Artist Three"}],
     "album":{"id":"","name":"An Album","imageUrl":""},"duration":180000,"url":""}
  ],
  "order": [2, 1, 0],
  "at": 0,
  "shuffle": true,
  "position": 133854
}`

func loadStore(t *testing.T, session, settings string) *Store {
	t.Helper()
	dir := t.TempDir()
	write(t, dir+"/session.json", session)
	if settings != "" {
		write(t, dir+"/settings.json", settings)
	}
	return &Store{
		sessionPath:  dir + "/session.json",
		settingsPath: dir + "/settings.json",
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlayingFollowsShuffleOrder(t *testing.T) {
	store := loadStore(t, queue, "")
	playing, ok := store.Playing()
	if !ok {
		t.Fatal("Playing found no track")
	}
	// order[0] is 2, so the pointer at 0 plays the third track.
	if playing.Name != "Third Song (Official Video)" || playing.ID != "c" {
		t.Fatalf("Playing is %q (%s), want the track order[0] names", playing.Name, playing.ID)
	}
	if playing.Position != 133854 {
		t.Fatalf("position is %d, want 133854", playing.Position)
	}
}

func TestPlayingWithoutShuffleUsesAt(t *testing.T) {
	unshuffled := `{"queue":[{"name":"A"},{"name":"B"}],"at":1,"shuffle":false}`
	store := loadStore(t, unshuffled, "")
	playing, ok := store.Playing()
	if !ok || playing.Name != "B" {
		t.Fatalf("Playing is %q (found %v), want B", playing.Name, ok)
	}
}

func TestPlayingAbsentWithoutQueue(t *testing.T) {
	if _, ok := loadStore(t, `{"queue":[],"at":0}`, "").Playing(); ok {
		t.Fatal("Playing found a track in an empty queue")
	}
	if _, ok := loadStore(t, ``, "").Playing(); ok {
		t.Fatal("Playing found a track in an empty file")
	}
}

func TestDetailsMatchesAroundPointer(t *testing.T) {
	store := loadStore(t, queue, `{"source":"youtube-music"}`)
	// The pointer is on "Third Song", but the queue holds this one right after.
	details, ok := store.Details("DEMON'S SHOT", "Aiobahn, DEMONDICE", false)
	if !ok {
		t.Fatal("Details found no match for a track in the queue")
	}
	if details.ID != "b" {
		t.Fatalf("Details matched %s, want b", details.ID)
	}
}

func TestDetailsIgnoresPunctuationAndAsides(t *testing.T) {
	store := loadStore(t, queue, "")
	// session.json has it as "Third Song (Official Video)".
	if details, ok := store.Details("third song", "artist three", false); !ok || details.ID != "c" {
		t.Fatalf("Details matched %q (found %v), want the third track", details.ID, ok)
	}
}

func TestDetailsRejectsADifferentArtist(t *testing.T) {
	store := loadStore(t, queue, "")
	if details, ok := store.Details("DEMON'S SHOT", "Someone Else Entirely", false); ok {
		t.Fatalf("Details matched %q despite the artist differing", details.ID)
	}
}

func TestActiveSourceReadsSettings(t *testing.T) {
	store := loadStore(t, queue, `{"language":"system","source":"spotify"}`)
	if got := store.ActiveSource(false); got != "spotify" {
		t.Fatalf("ActiveSource is %q, want spotify", got)
	}
}
