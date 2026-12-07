package core

import "time"

const (
	// EpisodeEndTolerance is the near-EOF window (seconds) for stalled HLS streams.
	EpisodeEndTolerance = 0.25
	// EpisodeEndWait is how long position must remain frozen near EOF to count as ended.
	EpisodeEndWait = 2 * time.Second
)

// PlaybackEnd detects streams that freeze just short of duration without emitting EOF.
type PlaybackEnd struct {
	since    time.Time
	position float64
	duration float64
}

// Check returns true once playback stays frozen within EpisodeEndTolerance of duration for >= EpisodeEndWait.
func (e *PlaybackEnd) Check(now time.Time, loaded, buffering, paused bool, position, duration float64) bool {
	if !loaded || buffering || paused || duration <= 0 || position <= 0 || duration-position > EpisodeEndTolerance {
		*e = PlaybackEnd{}
		return false
	}
	if e.since.IsZero() || position != e.position || duration != e.duration {
		e.since = now
		e.position = position
		e.duration = duration
		return false
	}
	return now.Sub(e.since) >= EpisodeEndWait
}

// Reset clears the end-detection timer.
func (e *PlaybackEnd) Reset() {
	*e = PlaybackEnd{}
}
