package sources

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A Slot wanted again after its send failed is given the same Release once more
// and the grab starts. A Slot that moved on, or a Release turned down, is refused.
func TestResendChoosesTheEarlierReleaseAgain(t *testing.T) {
	lf := &liveFeed{}
	lf.set(feedOf(item(br1080, time.Now().Add(-time.Hour), 10, "")))
	f := seed(t, lf.url(t))
	ctx := context.Background()
	sr := &Searcher{Store: f.s}
	runKind(t, f, sr, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slotID}, nil)
	rel := relByName(t, f, br1080)
	var picked []int64
	sr.OnChosen = func(_ context.Context, _, id int64) { picked = append(picked, id) }

	// Still chosen: nothing to send again.
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); !errors.Is(err, ErrBusy) || len(picked) != 0 {
		t.Fatalf("a chosen Slot: %v, picked %v", err, picked)
	}
	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL, last_reason = 'not sent: the Downloader did not answer'")
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); err != nil {
		t.Fatal(err)
	}
	sl := slotState(t, f)
	if sl.State != mediafiles.SlotChosen || sl.ChosenReleaseID == nil || *sl.ChosenReleaseID != rel.ID || len(picked) != 1 || picked[0] != rel.ID {
		t.Fatalf("slot %s %v, picked %v", sl.State, sl.ChosenReleaseID, picked)
	}

	exec(t, f, "UPDATE slots SET state = 'wanted', chosen_release_id = NULL")
	if err := sr.TurnDown(ctx, rel.ID, "bad audio", domain.System); err != nil {
		t.Fatal(err)
	}
	if err := sr.Resend(ctx, f.slotID, rel.ID, domain.System); !errors.Is(err, ErrBusy) || len(picked) != 1 {
		t.Fatalf("a turned-down Release: %v, picked %v", err, picked)
	}
	if st := slotState(t, f).State; st != mediafiles.SlotWanted {
		t.Fatalf("slot %s after a refused re-send", st)
	}
}
