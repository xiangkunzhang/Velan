package core

import "time"

// PlaybackWaitLimit is how long continuous loading/buffering may stall
// without position progress before triggering recovery.
const PlaybackWaitLimit = 30 * time.Second

// PlaybackWait measures continuous wait time, resetting whenever playback
// is paused or actively advancing.
type PlaybackWait struct {
	since    time.Time
	position float64
}

// Check returns a user-facing error reason once continuous stalling reaches PlaybackWaitLimit.
func (w *PlaybackWait) Check(now time.Time, loaded, buffering, paused bool, position float64) string {
	if paused || (loaded && !buffering) {
		*w = PlaybackWait{}
		return ""
	}
	if w.since.IsZero() || position != w.position {
		w.since = now
		w.position = position
		return ""
	}
	if now.Sub(w.since) < PlaybackWaitLimit {
		return ""
	}
	if !loaded {
		return "等待画面超过 30 秒，可重试或换一条线路"
	}
	return "缓冲超过 30 秒且播放进度没有推进，可重试或换一条线路"
}

// Reset clears any pending wait measurement.
func (w *PlaybackWait) Reset() {
	*w = PlaybackWait{}
}
