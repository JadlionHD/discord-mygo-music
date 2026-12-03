//go:build !windows && !darwin

package media

import (
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/JadlionHD/discord-mygo-music/internal/session"
)

// playerctlFormat asks for every field on one line, tab separated, as
// playerctl answers a player's metadata.
const playerctlFormat = "{{playerName}}\t{{status}}\t{{position}}\t{{mpris:length}}\t{{title}}\t{{artist}}\t{{album}}\t{{mpris:artUrl}}"

// Now is what MyGo plays, from MPRIS2 through playerctl, or from the queue
// MyGo writes when no player answers.
func Now(store *session.Store) *Playback {
	if p := fromPlayerctl(); p != nil {
		return p
	}
	return fromSession(store)
}

func fromPlayerctl() *Playback {
	out, err := exec.Command("playerctl", "metadata", "--format", playerctlFormat).Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) < 6 {
			continue
		}
		player, status := parts[0], parts[1]
		if !strings.Contains(strings.ToLower(player), "mygo") && !strings.Contains(strings.ToLower(player), "egoist") {
			continue
		}
		pos := microsToSeconds(parts[2])
		dur := microsToSeconds(parts[3])
		start := time.Now().Unix() - int64(math.Round(pos))
		p := &Playback{
			Title:     parts[4],
			Artist:    parts[5],
			Status:    status,
			Position:  pos,
			Duration:  dur,
			StartTime: start,
			Source:    player,
		}
		if len(parts) > 6 {
			p.Album = parts[6]
		}
		if len(parts) > 7 {
			p.ImageURL = parts[7]
		}
		if dur > 0 {
			p.EndTime = start + int64(math.Round(dur))
		}
		return p
	}
	return nil
}

// microsToSeconds reads a playerctl time, which counts microseconds.
func microsToSeconds(text string) float64 {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0
	}
	return float64(n) / 1_000_000
}
