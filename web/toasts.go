package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	toastLifetime   = 3400 * time.Millisecond
	toastQueueLimit = 4
	toastBrokenMin  = 8
)

type toastItem struct {
	kicker string
	title  string
	sub    string
	color  core.Color
	glow   core.Color
}

type toastQueue struct {
	queue   []toastItem
	current *toastItem
	until   time.Time
}

// eventToasts returns the toasts a new run raises, in the design's order.
func eventToasts(e GameEvent) []toastItem {
	var out []toastItem
	if e.Kind == "success" && e.Fix {
		out = append(out, toastItem{kicker: "力挽狂澜", title: e.Repo + " / " + e.Workflow + " 修好了",
			sub: "+40 XP", color: gGreen, glow: core.RGBA(0x3FB950, 0.18)})
	}
	if e.LevelUp > 0 {
		out = append(out, toastItem{kicker: "工地升级", title: fmt.Sprintf("%s 升到 LV%d", e.Repo, e.LevelUp),
			sub: "大楼加盖一层", color: gYellow, glow: core.RGBA(0xE3B341, 0.18)})
	}
	if e.Kind == "success" && (e.Combo == 10 || e.Combo == 20 || e.Combo == 30) {
		out = append(out, toastItem{kicker: "连击", title: fmt.Sprintf("%d 连击！", e.Combo),
			sub: fmt.Sprintf("全组织连续 %d 次成功", e.Combo), color: gYellow, glow: core.RGBA(0xE3B341, 0.18)})
	}
	if e.Record {
		out = append(out, toastItem{kicker: "新纪录", title: "最快 " + e.Workflow + " · " + fmtDur(e.DurationSec),
			sub: e.Repo, color: gBlue, glow: core.RGBA(0x4493F8, 0.18)})
	}
	if e.Kind == "failure" && e.BrokenCombo >= toastBrokenMin {
		out = append(out, toastItem{kicker: "连击中断", title: fmt.Sprintf("%d 连击被打断", e.BrokenCombo),
			sub: e.Repo + " / " + e.Workflow + " 失败", color: gRed, glow: core.RGBA(0xF85149, 0.18)})
	}
	if e.BossKill {
		// The kill is a default-branch success, so the event's branch is the one that turned green.
		where := e.Repo
		if e.Branch != "" {
			where += " 的 " + e.Branch
		}
		out = append(out, toastItem{kicker: "BOSS 击杀", title: "击败了" + e.BossName,
			sub: where + " 恢复绿色 · +60 XP", color: gPurple, glow: core.RGBA(0xAB7DF8, 0.18)})
	}
	return out
}

func questToast(quest GameQuest) toastItem {
	return toastItem{kicker: "每日任务完成", title: quest.Title, sub: fmt.Sprintf("+%d 金币", quest.Reward), color: gYellow, glow: core.RGBA(0xE3B341, 0.18)}
}

// eventKey names one outcome of one attempt of a run, so a re-run that ends as an earlier attempt did is still news.
func eventKey(e GameEvent) string {
	return fmt.Sprintf("%s/%d/%s", e.ID, e.Attempt, e.Kind)
}

// seenEventLimit bounds how many event keys a long-lived page remembers.
const seenEventLimit = 4096

// freshEvents returns the events not seen before, oldest first, and the keys to remember for the next snapshot with the snapshot each was last seen in: every key seen so far, because the server's short event list can drop an event and bring it back later, and a returning event is not news. Past seenEventLimit keys it forgets the ones seen longest ago, never the recent ones that may come back.
func freshEvents(events []GameEvent, seen map[string]int) ([]GameEvent, map[string]int) {
	var fresh []GameEvent
	snapshot := 0
	for _, at := range seen {
		snapshot = max(snapshot, at)
	}
	snapshot++
	next := make(map[string]int, len(seen)+len(events))
	for key, at := range seen {
		next[key] = at
	}
	// The feed is the newest few events, newest first, so it can shrink without news, when a run goes back to the queue, a running run is cancelled or a repository leaves: older events the page never had then come in at its end. Unseen events listed after the oldest one the last snapshot also listed came in that way and are not news.
	end := len(events)
	for i := len(events) - 1; i >= 0; i-- {
		if at, ok := seen[eventKey(events[i])]; ok && at == snapshot-1 {
			end = i
			break
		}
	}
	for i := end - 1; i >= 0; i-- {
		key := eventKey(events[i])
		if _, ok := seen[key]; !ok {
			fresh = append(fresh, events[i])
		}
	}
	for _, e := range events {
		next[eventKey(e)] = snapshot
	}
	if len(next) > seenEventLimit {
		forgetOldest(next, len(next)-seenEventLimit*3/4)
	}
	return fresh, next
}

// forgetOldest drops at least n of the keys seen longest ago; keys last seen in the same snapshot go together.
func forgetOldest(seen map[string]int, n int) {
	ats := make([]int, 0, len(seen))
	for _, at := range seen {
		ats = append(ats, at)
	}
	slices.Sort(ats)
	cutoff := ats[n-1]
	for key, at := range seen {
		if at <= cutoff {
			delete(seen, key)
		}
	}
}

// newlyDone returns the quests that completed since the last snapshot and the quest keys done now, each with the JST day, as "2006-01-02", it was done on. Quests reset at JST midnight and carry no date, and a page may see no snapshot between the reset and the next completion, so a quest done on a day other than the one remembered toasts again; a quest no longer done is forgotten.
func newlyDone(quests []GameQuest, done map[string]string, day string) ([]GameQuest, map[string]string) {
	var fresh []GameQuest
	next := map[string]string{}
	for _, quest := range quests {
		if !quest.Done {
			continue
		}
		if done[quest.Key] != day {
			fresh = append(fresh, quest)
		}
		next[quest.Key] = day
	}
	return fresh, next
}

// questDay is the JST day of the server's time the snapshot's quests were counted at.
func questDay(snapshot Snapshot) string {
	at := snapshot.Observatory.To
	if at.IsZero() {
		at = snapshot.FetchedAt
	}
	return at.In(jstZone).Format("2006-01-02")
}

// enqueueToasts adds toasts and keeps only the newest few.
func enqueueToasts(q toastQueue, items ...toastItem) toastQueue {
	q.queue = append(q.queue, items...)
	if len(q.queue) > toastQueueLimit {
		q.queue = q.queue[len(q.queue)-toastQueueLimit:]
	}
	return q
}

// advanceToasts drops an expired toast and shows the next queued one.
func advanceToasts(q toastQueue, now time.Time) (toastQueue, bool) {
	changed := false
	if q.current != nil && now.After(q.until) {
		q.current = nil
		changed = true
	}
	if q.current == nil && len(q.queue) > 0 {
		next := q.queue[0]
		q.queue = q.queue[1:]
		q.current = &next
		q.until = now.Add(toastLifetime)
		changed = true
	}
	return q, changed
}
