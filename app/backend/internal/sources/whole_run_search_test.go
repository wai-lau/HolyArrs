package sources

import (
	"context"
	"database/sql"
	"net/url"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/jobs"
	domain "github.com/HolyArrs/holyarrs/app/backend/internal/core/model"
)

// A run of every episode ("All Episodes 1-4") is a pack. One whose episodes
// are of two seasons holds several seasons and is refused while those are not
// taken; one of a single season is taken as its season pack, and an episode
// search refuses it.
func TestSearchWholeRunIsAPack(t *testing.T) {
	const one, two = "Copper.Valley.All.Episodes.1-3.1080p.WEB-DL.H.264-QUILL", "Copper.Valley.All.Episodes.1-4.1080p.WEB-DL.H.264-QUILL"
	ts := &tvServer{answer: func(url.Values) []string { return []string{one, two} }}
	// Running numbers through both seasons, as a show's are counted.
	running := func(f showFix) {
		for n, label := range []string{"S01E01", "S01E02", "S01E03", "S02E01", "S02E02"} {
			if err := f.s.Write(context.Background(), func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE items SET numbers = json_set(numbers, '$.absolute', ?) WHERE id = ?", n+1, f.items[label])
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	f := seedShow(t, ts.start(t), nil)
	running(f)
	sr := &Searcher{Store: f.s, OnChosen: func(context.Context, int64, int64) {}}
	j := runKind(t, f.fixture, sr, jobs.KindSearchSeason, &domain.Subject{Type: "part", ID: f.parts[1]}, map[string]any{"version_id": f.verID})
	if j.State != "done" {
		t.Fatalf("job %s %+v", j.State, j.Error)
	}
	if r := relByName(t, f.fixture, two); !hasCode(r, "match.several_seasons") {
		t.Fatalf("two seasons: %s %v", r.State, reasonCodes(r))
	}
	if r := relByName(t, f.fixture, one); r.State != "chosen" || len(PickSlots(r)) != 3 {
		t.Fatalf("one season: %s %v %v", r.State, PickSlots(r), reasonCodes(r))
	}

	f = seedShow(t, ts.start(t), nil)
	running(f)
	j = runKind(t, f.fixture, &Searcher{Store: f.s}, jobs.KindSearchSlot, &domain.Subject{Type: "slot", ID: f.slots["S01E02"]}, nil)
	if j.State != "done" {
		t.Fatalf("episode search: job %s %+v", j.State, j.Error)
	}
	if r := relByName(t, f.fixture, one); !hasCode(r, "match.season_pack") {
		t.Fatalf("a whole run in an episode search: %s %v", r.State, reasonCodes(r))
	}
}
