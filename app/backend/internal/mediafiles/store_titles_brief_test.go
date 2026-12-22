package mediafiles

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/database"
)

// Asked by id, only those titles' slots are read; nil reads every movie's.
func TestBriefSlotStatesReadsAskedTitlesOnly(t *testing.T) {
	t.Parallel()
	s, _ := openTest(t, database.Options{})
	a := statsFile(t, s, "movie", "Alpha", Quality{}, map[string]any{})
	b := statsFile(t, s, "movie", "Beta", Quality{}, map[string]any{}, map[string]any{})
	c := statsFile(t, s, "movie", "Gamma", Quality{}, map[string]any{})
	statsFile(t, s, "show", "Delta", Quality{}, map[string]any{})
	keys := func(ids []int64) []int64 {
		got, err := briefSlotStates(context.Background(), s, ids)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Sorted(maps.Keys(got))
	}
	if got := keys(nil); !slices.Equal(got, []int64{a, b, c}) {
		t.Fatalf("whole library: slots of %v, want %v", got, []int64{a, b, c})
	}
	if got := keys([]int64{a, b}); !slices.Equal(got, []int64{a, b}) {
		t.Fatalf("asked %v: slots of %v", []int64{a, b}, got)
	}
	if got := keys([]int64{}); len(got) != 0 {
		t.Fatalf("asked none: slots of %v", got)
	}
	all, err := briefSlotStates(context.Background(), s, []int64{b})
	if err != nil {
		t.Fatal(err)
	}
	if len(all[b]) != 2 || all[b][0].State != string(SlotInLibrary) {
		t.Fatalf("Beta slots %v, want two %q", all[b], SlotInLibrary)
	}
}
