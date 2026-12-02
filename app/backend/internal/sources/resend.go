package sources

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// Resend chooses again, for a Slot waiting as wanted, the Release it had when
// its send failed on the Downloader's side. It is the same choice as before,
// not a new pick, so it skips the Pick rules, and the grab starts again. A Slot
// that is no longer wanted (a search or a person got there first) or a Release
// turned down for it is refused with ErrBusy and nothing changes.
func (s *Searcher) Resend(ctx context.Context, slotID, releaseID int64, by domain.Actor) error {
	var rel domain.Release
	if err := database.Get(ctx, s.Store.Read(), "releases", releaseID, &rel); err != nil {
		return ErrNoRelease
	}
	if turnedDownFor(rel, slotID) {
		return fmt.Errorf("%w: the Release was turned down", ErrBusy)
	}
	err := s.Store.Write(ctx, func(tx *sql.Tx) error {
		st, err := choiceStateTx(tx, slotID)
		if err != nil {
			return err
		}
		if st != mediafiles.SlotWanted {
			return busyErr(st)
		}
		if err := passOverHeldTx(tx, slotID, rel.ID, by); err != nil {
			return err
		}
		if err := markChosenTx(tx, rel.ID, slotID, by); err != nil {
			return err
		}
		return moveSlotTx(tx, slotID, mediafiles.SlotChosen, "sent again: "+rel.Name, by, rel.ID)
	})
	if err != nil {
		return err
	}
	s.publish("slot", map[string]any{"id": slotID, "state": mediafiles.SlotChosen, "reason": "sent again: " + rel.Name})
	if s.OnChosen != nil {
		s.OnChosen(ctx, slotID, rel.ID)
	}
	return nil
}
