package presence

import (
	"strings"
	"testing"

	"github.com/JadlionHD/discord-mygo-music/internal/media"
	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

func playing(title, artist string) media.Playback {
	return media.Playback{
		Title:     title,
		Artist:    artist,
		Album:     "An Album",
		Status:    media.Playing,
		Duration:  200,
		StartTime: 1_700_000_000,
		EndTime:   1_700_000_200,
		Source:    "youtube-music",
		ImageURL:  "https://example.test/cover.jpg",
		URL:       "https://music.youtube.com/watch?v=abc",
	}
}

func TestStoppedPlaybackClearsThePresence(t *testing.T) {
	if _, _, ok := Build(media.Playback{Status: media.Stopped}, session.Track{}, false, ""); ok {
		t.Fatal("Build made an activity for stopped playback")
	}
	if _, _, ok := Build(media.Playback{Title: ""}, session.Track{}, false, ""); ok {
		t.Fatal("Build made an activity for a track with no title")
	}
}

func TestEmptyArtistLeavesStateOut(t *testing.T) {
	// Discord turns an activity down with Code 4000 for an empty or one-letter state.
	for _, artist := range []string{"", " "} {
		activity, _, ok := Build(playing("A Song", artist), session.Track{}, false, "")
		if !ok {
			t.Fatal("Build made no activity")
		}
		if activity.State != "" {
			t.Fatalf("state is %q for artist %q, want it left out", activity.State, artist)
		}
	}
}

func TestStateKeepsTheArtist(t *testing.T) {
	activity, _, _ := Build(playing("A Song", "An Artist"), session.Track{}, false, "")
	if activity.State != "An Artist" {
		t.Fatalf("state is %q, want the artist", activity.State)
	}
}

func TestPausedSaysSoAndDropsTimestamps(t *testing.T) {
	pb := playing("A Song", "An Artist")
	pb.Status = media.Paused
	activity, key, ok := Build(pb, session.Track{}, false, "")
	if !ok {
		t.Fatal("Build made no activity for paused playback")
	}
	if activity.State != "An Artist (Paused)" {
		t.Fatalf("state is %q, want it marked paused", activity.State)
	}
	if activity.Timestamps != nil {
		t.Fatal("a paused activity has timestamps, which would keep counting")
	}
	if strings.Contains(key, "Playing") {
		t.Fatalf("key %q doesn't say the track is paused", key)
	}
}

func TestLocalCoverFallsBackToTheDefaultIcon(t *testing.T) {
	pb := playing("A Song", "An Artist")
	pb.ImageURL = "file:///music/cover.jpg"
	activity, _, _ := Build(pb, session.Track{}, false, "")
	if activity.Assets.LargeImage != DefaultIcon {
		t.Fatalf("large image is %q, want the default icon", activity.Assets.LargeImage)
	}
}

func TestHttpCoverIsKept(t *testing.T) {
	pb := playing("A Song", "An Artist")
	activity, _, _ := Build(pb, session.Track{}, false, "")
	if activity.Assets.LargeImage != "https://example.test/cover.jpg" {
		t.Fatalf("large image is %q, want the track's own", activity.Assets.LargeImage)
	}
}

func TestCoverIsInTheKey(t *testing.T) {
	pb := playing("A Song", "An Artist")
	_, first, _ := Build(pb, session.Track{}, false, "")

	pb.ImageURL = ""
	_, second, _ := Build(pb, session.Track{}, false, "")
	if first == second {
		t.Fatal("the key didn't change when the artwork did, so a resolved cover would never show")
	}
}

func TestButtons(t *testing.T) {
	activity, _, _ := Build(playing("A Song", "An Artist"), session.Track{}, false, "")
	if len(activity.Buttons) != 2 {
		t.Fatalf("got %d buttons, want the source and the download", len(activity.Buttons))
	}
	if activity.Buttons[0].Label != "Listen on YouTube Music" {
		t.Fatalf("first button is %q, want a YouTube Music link", activity.Buttons[0].Label)
	}
	if activity.Buttons[1].Label != "Download MyGo Music" || activity.Buttons[1].URL != DownloadURL {
		t.Fatalf("last button is %+v, want the download", activity.Buttons[1])
	}
	if len(activity.Metadata.ButtonURLs) != len(activity.Buttons) {
		t.Fatal("metadata doesn't list the buttons' addresses")
	}
}

func TestLocalSourceHasNoListenButton(t *testing.T) {
	pb := playing("A Song", "An Artist")
	pb.Source = "local"
	pb.URL = ""
	activity, _, _ := Build(pb, session.Track{}, false, "local")
	if len(activity.Buttons) != 1 || activity.Buttons[0].Label != "Download MyGo Music" {
		t.Fatalf("got buttons %+v, want only the download", activity.Buttons)
	}
}

func TestSynthesizesAYouTubeLinkFromTheQueueID(t *testing.T) {
	pb := playing("A Song", "An Artist")
	pb.URL = ""
	details := session.Track{ID: "OWDcn7hl16A", Source: "youtube-music"}
	activity, _, _ := Build(pb, details, true, "")
	if activity.Buttons[0].URL != "https://music.youtube.com/watch?v=OWDcn7hl16A" {
		t.Fatalf("button is %q, want the track's page from its id", activity.Buttons[0].URL)
	}
}

func TestLongTextIsCutWithinDiscordLimits(t *testing.T) {
	activity, _, _ := Build(playing(strings.Repeat("T", 400), strings.Repeat("A", 400)), session.Track{}, false, "")
	if len([]rune(activity.Details)) != 128 {
		t.Fatalf("details is %d characters, want 128", len([]rune(activity.Details)))
	}
	if len([]rune(activity.State)) != 128 {
		t.Fatalf("state is %d characters, want 128", len([]rune(activity.State)))
	}
	if !strings.HasSuffix(activity.Details, "...") {
		t.Fatal("a cut title doesn't say it was cut")
	}
	if len([]rune(activity.Assets.LargeText)) > 128 || len([]rune(activity.Name)) > 128 {
		t.Fatal("an activity text is longer than Discord takes")
	}
	if len([]rune(activity.Buttons[0].Label)) > 32 || len(activity.Buttons[0].URL) > 512 {
		t.Fatal("a button is longer than Discord takes")
	}
}

func TestShortTitleIsPadded(t *testing.T) {
	activity, _, _ := Build(playing("A", "An Artist"), session.Track{}, false, "")
	if len([]rune(activity.Details)) < 2 {
		t.Fatalf("details is %q, and Discord turns down one character", activity.Details)
	}
}

func TestSourceLabel(t *testing.T) {
	cases := map[string]string{
		"https://music.youtube.com/watch?v=x": "YouTube Music",
		"https://open.spotify.com/track/x":    "Spotify",
		"https://music.163.com/#/song?id=x":   "NetEase",
		"http://127.0.0.1:8080/song":          "",
		"file:///music/song.mp3":              "",
	}
	for page, want := range cases {
		if got := SourceLabel("youtube-music", page); got != want {
			t.Fatalf("SourceLabel for %q is %q, want %q", page, got, want)
		}
	}
	if got := SourceLabel("local", "https://music.youtube.com/watch?v=x"); got != "" {
		t.Fatalf("a local track got the label %q, and there is nothing to listen on", got)
	}
}
