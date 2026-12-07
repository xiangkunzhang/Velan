package shell

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xiangkunzhang/Velan/internal/core"
	"github.com/xiangkunzhang/Velan/internal/gateway"
	"github.com/xiangkunzhang/Velan/internal/provider/iptv"
)

const routeWalkMax = 3

type routeWalkState struct {
	active       bool
	explicitLine bool
	hops         int
	tried        map[string]struct{}
}

func (a *App) beginRouteWalk(explicitLine bool) {
	a.routeWalk = routeWalkState{
		active:       true,
		explicitLine: explicitLine,
		tried:        make(map[string]struct{}),
	}
	a.recordedPlaySuccess = false
	a.playbackWait.Reset()
}

func (a *App) stopRouteWalk() {
	a.routeWalk = routeWalkState{}
}

func (a *App) markCurrentRouteTried() {
	if a.routeWalk.tried == nil {
		a.routeWalk.tried = make(map[string]struct{})
	}
	sess := a.playerState.Session
	if sess == nil || sess.Queue == nil {
		return
	}
	if it, ok := sess.Queue.Active(); ok {
		a.routeWalk.tried[it.Ref.Source+"\x00"+it.Ref.ID] = struct{}{}
	}
}

func (a *App) currentWorkAndLine() (workKey, sourceID, lineLabel string) {
	sess := a.playerState.Session
	if sess == nil || sess.Queue == nil {
		return "", "", ""
	}
	it, ok := sess.Queue.Active()
	if !ok {
		return "", "", ""
	}
	workKey = core.WorkMemoryKey(it)
	sourceID = it.Ref.Source
	if sess.Source != nil && sess.LineIndex >= 0 && sess.LineIndex < len(sess.Source.Lines) {
		lineLabel = sess.Source.Lines[sess.LineIndex].Label
		if lineLabel == "" {
			lineLabel = sess.Source.Lines[sess.LineIndex].ID
		}
	}
	return workKey, sourceID, lineLabel
}

func (a *App) recordRealPlaybackSuccess() {
	if a.recordedPlaySuccess {
		return
	}
	a.recordedPlaySuccess = true
	a.stopRouteWalk()
	if a.sourceMemory == nil {
		return
	}
	workKey, sourceID, lineLabel := a.currentWorkAndLine()
	if workKey == "" || sourceID == "" {
		return
	}
	var elapsed time.Duration
	if a.playerState.Session != nil && !a.playerState.Session.StartedAt.IsZero() {
		elapsed = time.Since(a.playerState.Session.StartedAt)
	}
	a.sourceMemory.RecordSuccess(workKey, sourceID, lineLabel, elapsed, time.Now())
	if a.sourceMemStore != nil {
		a.sourceMemStore.Put(a.sourceMemory.Snapshot())
	}
}

func (a *App) recordPlaybackFailureMetric() {
	if a.sourceMemory == nil {
		return
	}
	workKey, sourceID, lineLabel := a.currentWorkAndLine()
	if workKey == "" || sourceID == "" {
		return
	}
	a.sourceMemory.RecordFailure(workKey, sourceID, lineLabel, time.Now())
	if a.sourceMemStore != nil {
		a.sourceMemStore.Put(a.sourceMemory.Snapshot())
	}
}

func (a *App) handlePlaybackFailure(reason string) {
	sess := a.playerState.Session
	if sess == nil {
		return
	}
	a.recordPlaybackFailureMetric()
	a.markCurrentRouteTried()

	// 1. Try next line within the same PlaySource first.
	if retry, lineIdx := sess.HandleFailure(reason); retry && sess.Source != nil {
		if lineIdx >= 0 && lineIdx < len(sess.Source.Lines) {
			line := sess.Source.Lines[lineIdx]
			sess.Source.URL = line.URL
			sess.Source.Kind = line.Kind
			sess.Source.Headers = line.Headers
		}
		if sess.Queue != nil {
			if it, ok := sess.Queue.Active(); ok {
				a.wrapPlaySourceWithGateway(sess.Source, it)
			}
		}
		if a.mpv != nil {
			if err := a.mpv.Load(sess.Source); err == nil {
				a.playEpoch = a.mpv.Epoch()
				sess.Phase = core.PhaseLoading
				sess.LastError = ""
				a.playbackWait.Reset()
				a.playbackEnd.Reset()
				a.recordedPlaySuccess = false
				a.playerState.ShowOSD(time.Now(), "线路不可用，已自动切换备用线路")
				return
			}
		}
	}

	// 2. Try cross-source routeWalk across alternative hits (unless user picked a specific line).
	if a.routeWalk.active && !a.routeWalk.explicitLine && a.routeWalk.hops < routeWalkMax {
		if a.switchToNextAltSource() {
			return
		}
	}

	sess.Phase = core.PhaseFailed
	sess.LastError = reason
}

func (a *App) switchToNextAltSource() bool {
	if len(a.altSources) == 0 {
		return false
	}
	sess := a.playerState.Session
	var curKey string
	var resumePos time.Duration
	if sess != nil && sess.Queue != nil {
		if it, ok := sess.Queue.Active(); ok {
			curKey = it.Ref.Source + "\x00" + it.Ref.ID
		}
	}
	if a.playerState.Snap.Position > 1 {
		resumePos = time.Duration(a.playerState.Snap.Position * float64(time.Second))
	} else if sess != nil && sess.Source != nil && sess.Source.StartAt > 0 {
		resumePos = sess.Source.StartAt
	}

	now := time.Now()
	for _, hit := range a.altSources {
		key := hit.Item.Ref.Source + "\x00" + hit.Item.Ref.ID
		if key == curKey {
			continue
		}
		if _, seen := a.routeWalk.tried[key]; seen {
			continue
		}
		workKey := core.WorkMemoryKey(hit.Item)
		if a.sourceMemory != nil && !a.sourceMemory.IsHealthy(workKey, hit.Item.Ref.Source, "", now) {
			continue
		}
		if a.routeWalk.tried == nil {
			a.routeWalk.tried = make(map[string]struct{})
		}
		a.routeWalk.tried[key] = struct{}{}
		a.routeWalk.hops++

		nextItem := hit.Item
		if resumePos > 0 && a.history != nil {
			a.history.Record(core.WatchRecord{
				Ref:      nextItem.Ref,
				Title:    nextItem.Title,
				Position: resumePos.Seconds(),
			})
		}
		label := hit.Badge
		if label == "" {
			label = hit.SourceName
		}
		a.playerState.ShowOSD(now, fmt.Sprintf("当前源不可用，已切换至 %s", label))
		a.startQueueWithWalk(core.NewQueue([]core.Item{nextItem}, 0), false)
		return true
	}
	return false
}

func (a *App) hasAltSourcesAvailable() bool {
	if len(a.altSources) <= 1 {
		return false
	}
	sess := a.playerState.Session
	var curKey string
	if sess != nil && sess.Queue != nil {
		if it, ok := sess.Queue.Active(); ok {
			curKey = it.Ref.Source + "\x00" + it.Ref.ID
		}
	}
	for _, hit := range a.altSources {
		if hit.Item.Ref.Source+"\x00"+hit.Item.Ref.ID != curKey {
			return true
		}
	}
	return false
}

func (a *App) startQueueWithWalk(q *core.Queue, resetWalk bool) {
	if resetWalk {
		a.beginRouteWalk(false)
	}
	a.startQueue(q)
}

func (a *App) wrapPlaySourceWithGateway(src *core.PlaySource, item core.Item) {
	if a.gw == nil || !a.gw.Running() || src == nil || src.Kind == core.StreamLocalFile {
		return
	}
	if a.activeGatewayRouteID != "" {
		a.gw.UnregisterStream(a.activeGatewayRouteID)
		a.activeGatewayRouteID = ""
	}
	if !needsGatewayProxy(src, item) {
		return
	}

	var refreshFn gateway.RefreshFunc
	if strings.HasPrefix(item.Ref.Source, "fnos:") || strings.HasPrefix(item.Ref.Source, "alist:") {
		targetItem := item
		refreshFn = func(ctx context.Context) (string, map[string]string, error) {
			fresh, err := a.resolveOnlineLibSource(ctx, targetItem)
			if err != nil {
				return "", nil, err
			}
			return fresh.URL, fresh.Headers, nil
		}
	}

	proxyURL, routeID, err := a.gw.RegisterStream(gateway.StreamSpec{
		URL:        src.URL,
		Headers:    src.Headers,
		RewriteHLS: src.Rewrite || src.Kind == core.StreamHLS,
		Refresh:    refreshFn,
	})
	if err != nil {
		if a.logger != nil {
			a.logger.Printf("gateway RegisterStream failed for %s: %v", src.URL, err)
		}
		return
	}
	a.activeGatewayRouteID = routeID
	src.URL = proxyURL
	// Credentials and custom headers are now injected by the gateway per origin.
	src.Headers = nil
}

func needsGatewayProxy(src *core.PlaySource, item core.Item) bool {
	raw := strings.TrimSpace(src.URL)
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return false
	}
	if strings.HasPrefix(raw, "http://127.0.0.1:") || strings.HasPrefix(raw, "http://localhost:") {
		return false
	}
	if len(src.Headers) > 0 || src.Rewrite || src.Kind == core.StreamHLS {
		return true
	}
	return strings.HasPrefix(item.Ref.Source, "fnos:") ||
		strings.HasPrefix(item.Ref.Source, "alist:") ||
		strings.HasPrefix(item.Ref.Source, "webdav:") ||
		strings.HasPrefix(item.Ref.Source, "mediaserver:") ||
		item.Ref.Source == iptv.SourceID
}

// switchToSourceLine switches to lineIdx (or reloads it when explicit==false),
// stopping any prior reconnect walk, resetting stall/error state, wrapping through
// the gateway, and syncing playEpoch so incoming snapshots are never dropped.
func (a *App) switchToSourceLine(lineIdx int, explicit bool) {
	sess := a.playerState.Session
	if sess == nil || sess.Source == nil || lineIdx < 0 || lineIdx >= len(sess.Source.Lines) {
		return
	}
	if explicit {
		a.stopRouteWalk()
	}
	sess.Retries = 0
	sess.LastError = ""
	sess.Phase = core.PhaseLoading
	a.playbackWait.Reset()
	a.playbackEnd.Reset()
	a.recordedPlaySuccess = false

	line := sess.Source.Lines[lineIdx]
	sess.LineIndex = lineIdx
	sess.Source.URL = line.URL
	sess.Source.Kind = line.Kind
	sess.Source.Headers = line.Headers
	if sess.Queue != nil {
		if it, ok := sess.Queue.Active(); ok {
			a.wrapPlaySourceWithGateway(sess.Source, it)
		}
	}
	if a.mpv != nil {
		if err := a.mpv.Load(sess.Source); err != nil {
			a.handlePlaybackFailure(err.Error())
			return
		}
		a.playEpoch = a.mpv.Epoch()
	}
	if explicit {
		a.playerState.ShowOSD(time.Now(), "切换线路: "+line.Label)
	} else {
		a.playerState.ShowOSD(time.Now(), "重新加载直播流")
	}
}
