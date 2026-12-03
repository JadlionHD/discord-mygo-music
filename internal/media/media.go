// Package media finds what MyGo Music is playing: through the system's media
// session where one is available, and the queue MyGo writes where it isn't.
package media

// The states playback is in, as the activities say them.
const (
	Playing = "Playing"
	Paused  = "Paused"
	Stopped = "Stopped"
)

// Playback is what a media source says of the track it is on.
type Playback struct {
	Title     string
	Artist    string
	Album     string
	Status    string
	Position  float64 // seconds into the track
	Duration  float64 // seconds long
	StartTime int64   // unix seconds the track began, 0 when unknown
	EndTime   int64   // unix seconds it ends, 0 when unknown
	URL       string  // the track's page, if the source has one
	ImageURL  string  // its artwork, if the source has one
	Source    string  // where it plays, such as youtube-music
}
