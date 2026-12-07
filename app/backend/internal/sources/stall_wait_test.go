package sources

import (
	"context"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Release whose Downloads keep stalling (a dead VPN) is held for a wait
// that grows with each stall in a row: 1 day, then 2, 4, at most 7. It is
// never turned down for it.
func TestStalledReleaseWaitsTwoHoursThenAWeek(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, old, 50, "")))
	f := seed(t, lf.url(t))
	slot := &domain.Subject{Type: "slot", ID: f.slotID}
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, map[string]any{"choose": false}); j.State != "done" {
		t.Fatalf("first search %s", j.State)
	}
	rel := relByName(t, f, web1080)
	// stalled sets the streak the way a failed Download writes it.
	stalled := func(n int, ago time.Duration) {
		exec(t, f, "DELETE FROM release_stalls")
		if n > 0 {
			exec(t, f, "INSERT INTO release_stalls (name, count, last_at) VALUES (?, ?, ?)", web1080, n, database.FormatTime(time.Now().Add(-ago)))
		}
	}
	search := func() (mediafiles.Slot, domain.Release) {
		t.Helper()
		exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL, held_release_id = NULL WHERE id = ?", f.slotID)
		exec(t, f, "UPDATE releases SET state = 'judged', hold_until = NULL WHERE id = ?", rel.ID)
		if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, nil); j.State != "done" {
			t.Fatalf("search %s", j.State)
		}
		return slotState(t, f), relByName(t, f, web1080)
	}
	near := func(got *time.Time, want time.Duration) bool {
		return got != nil && got.Sub(time.Now().Add(want)).Abs() < 5*time.Minute
	}

	stalled(1, time.Hour)
	if sl, r := search(); sl.State != mediafiles.SlotHeld || r.State != "held" || !near(r.HoldUntil, time.Hour) {
		t.Fatalf("one stall: slot %s, release %s until %v", sl.State, r.State, r.HoldUntil)
	}
	stalled(2, 0)
	if _, r := search(); r.State != "held" || !near(r.HoldUntil, 2*time.Hour) {
		t.Fatalf("two stalls: release %s until %v", r.State, r.HoldUntil)
	}
	stalled(5, 0)
	if _, r := search(); r.State != "held" || !near(r.HoldUntil, 7*24*time.Hour) {
		t.Fatalf("five stalls: release %s until %v (cap 7 days)", r.State, r.HoldUntil)
	}
	// The wait is over: sent again.
	stalled(1, 3*time.Hour)
	if sl, _ := search(); sl.State != mediafiles.SlotChosen {
		t.Fatalf("wait over: slot %s", sl.State)
	}
}

// While a stalled Release waits out its hold, the next best Release is sent
// instead: a dead torrent must not keep the Slot from a live one for a week.
// The stalled one stays held, for when nothing else is left.
func TestStalledReleaseGivesWayToNextBest(t *testing.T) {
	old := time.Now().Add(-2 * time.Hour)
	lf := &liveFeed{}
	lf.set(feedOf(item(web1080, old, 50, ""), item(br1080, old, 50, "")))
	f := seed(t, lf.url(t))
	slot := &domain.Subject{Type: "slot", ID: f.slotID}
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, nil); j.State != "done" {
		t.Fatalf("first search %s", j.State)
	}
	first := slotState(t, f)
	if first.State != mediafiles.SlotChosen || first.ChosenReleaseID == nil {
		t.Fatalf("first search: slot %s", first.State)
	}
	top := relByID(t, f, *first.ChosenReleaseID)
	other := br1080
	if top.Name == br1080 {
		other = web1080
	}
	exec(t, f, "INSERT INTO release_stalls (name, count, last_at) VALUES (?, ?, ?)", top.Name, 5, database.FormatTime(time.Now()))
	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL, held_release_id = NULL WHERE id = ?", f.slotID)
	exec(t, f, "UPDATE releases SET state = 'judged', hold_until = NULL")
	if j := runKind(t, f, &Searcher{Store: f.s}, jobs.KindSearchSlot, slot, nil); j.State != "done" {
		t.Fatalf("second search %s", j.State)
	}
	sl := slotState(t, f)
	if sl.State != mediafiles.SlotChosen || sl.ChosenReleaseID == nil || relByID(t, f, *sl.ChosenReleaseID).Name != other {
		t.Fatalf("stalled top release: slot %s chose %v, want %s", sl.State, sl.ChosenReleaseID, other)
	}
}

func relByID(t *testing.T, f fixture, id int64) domain.Release {
	t.Helper()
	var r domain.Release
	if err := database.Get(context.Background(), f.s.Read(), "releases", id, &r); err != nil {
		t.Fatal(err)
	}
	return r
}
