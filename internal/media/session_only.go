//go:build darwin

package media

import "github.com/JadlionHD/discord-mygo-music/internal/session"

// Now is the track session.json has the queue on. macOS reports a system media
// session through an API this build doesn't bind, so the queue MyGo writes is
// what says what plays.
func Now(store *session.Store) *Playback {
	return fromSession(store)
}
