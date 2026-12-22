package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/parts"
	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// route: GET /api/v1/titles
// The brief list carries the same titles, names, posters, dates and slot
// states as the full list, in the same order, and nothing else.
func TestTitlesBriefMatchesFull(t *testing.T) {
	t.Parallel()
	srv, _, _ := setup(t)
	do(t, "POST", srv.URL+"/api/v1/titles", `{"id":"tmdb:693134"}`, 201)
	var full struct {
		Titles []TitleView `json:"titles"`
	}
	var brief struct {
		Titles []mediafiles.TitleBrief `json:"titles"`
	}
	fullRaw := do(t, "GET", srv.URL+"/api/v1/titles", "", 200)
	briefRaw := do(t, "GET", srv.URL+"/api/v1/titles?brief=1", "", 200)
	if err := json.Unmarshal(fullRaw, &full); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(briefRaw, &brief); err != nil {
		t.Fatal(err)
	}
	if len(brief.Titles) != len(full.Titles) || len(full.Titles) == 0 {
		t.Fatalf("brief %d titles, full %d", len(brief.Titles), len(full.Titles))
	}
	for i, f := range full.Titles {
		b := brief.Titles[i]
		if b.ID != f.ID || b.Kind != f.Kind || b.Name != f.Name || !slices.Equal(b.Artwork, f.Artwork) {
			t.Fatalf("title %d: brief %+v, full id %d %s %q %v", i, b, f.ID, f.Kind, f.Name, f.Artwork)
		}
		sameDate := func(a, b *time.Time) bool { return (a == nil) == (b == nil) && (a == nil || a.Equal(*b)) }
		if !sameDate(b.CinemaDate, f.CinemaDate) || !sameDate(b.DigitalDate, f.DigitalDate) || !sameDate(b.PhysicalDate, f.PhysicalDate) {
			t.Fatalf("title %d dates: brief %v %v %v, full %v %v %v", i, b.CinemaDate, b.DigitalDate, b.PhysicalDate, f.CinemaDate, f.DigitalDate, f.PhysicalDate)
		}
		var states []string
		for _, s := range f.Slots {
			states = append(states, s.State)
		}
		var got []string
		for _, s := range b.Slots {
			got = append(got, s.State)
		}
		if !slices.Equal(got, states) {
			t.Fatalf("title %d slot states: brief %v, full %v", i, got, states)
		}
	}
	var keys []map[string]json.RawMessage
	var wrap struct {
		Titles json.RawMessage `json:"titles"`
	}
	_ = json.Unmarshal(briefRaw, &wrap)
	_ = json.Unmarshal(wrap.Titles, &keys)
	for _, k := range keys {
		if _, ok := k["versions"]; ok {
			t.Fatal("brief list carries versions")
		}
	}
	if len(briefRaw) >= len(fullRaw) {
		t.Fatalf("brief %d bytes, full %d", len(briefRaw), len(fullRaw))
	}
	// Its own ETag answers 304 like the full list's.
	resp, err := http.Get(srv.URL + "/api/v1/titles?brief=1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if tag := resp.Header.Get("ETag"); tag != "" {
		req, _ := http.NewRequest("GET", srv.URL+"/api/v1/titles?brief=1", nil)
		req.Header.Set("If-None-Match", tag)
		again, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		again.Body.Close()
		if again.StatusCode != http.StatusNotModified {
			t.Fatalf("If-None-Match: %d, want 304", again.StatusCode)
		}
	}
}

// route: GET /api/v1/titles
// brief=1 with ids answers only the asked titles, as the whole brief list
// shows them, and keeps the same Kid, removed and part filters.
func TestTitlesBriefByIDs(t *testing.T) {
	t.Parallel()
	k := newKidRig(t)
	if err := k.st.Write(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE titles SET state = 'removed' WHERE id = 9103"); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE titles SET artwork = '["poster:kite.jpg","https://img.example/kite-2.jpg"]' WHERE id IN (?, 9102)`, k.ids["Paper Kite"])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	all := fmt.Sprintf("%d,%d,%d,9101,9102,9103,9104,9105,9999", k.ids["Gentle Meadow"], k.ids["Paper Kite"], k.ids["Harbor Friends"])
	briefs := func(body []byte) map[int64]mediafiles.TitleBrief {
		var x struct {
			Titles []mediafiles.TitleBrief `json:"titles"`
		}
		if err := json.Unmarshal(body, &x); err != nil {
			t.Fatal(err)
		}
		out := map[int64]mediafiles.TitleBrief{}
		for _, b := range x.Titles {
			out[b.ID] = b
		}
		return out
	}
	whole := briefs(k.owner.call("GET", "/api/v1/titles?brief=1", "", 200))
	picked := briefs(k.owner.call("GET", fmt.Sprintf("/api/v1/titles?brief=1&ids=%d,9102,%d", k.ids["Paper Kite"], k.ids["Paper Kite"]), "", 200))
	if len(picked) != 2 {
		t.Fatalf("asked 2 titles, got %d: %v", len(picked), picked)
	}
	for id, b := range picked {
		w := whole[id]
		if len(b.Artwork) != 2 || len(b.Slots) == 0 {
			t.Fatalf("title %d: by id has artwork %v and slots %v, want two posters and its slots", id, b.Artwork, b.Slots)
		}
		got, _ := json.Marshal(b)
		want, _ := json.Marshal(w)
		if string(got) != string(want) {
			t.Fatalf("title %d: by id %s, whole list %s", id, got, want)
		}
	}
	sameNames(t, "owner by ids", namesIn(t, string(k.owner.call("GET", "/api/v1/titles?brief=1&ids="+all, "", 200)), "titles"),
		"Gentle Meadow", "Paper Kite", "Harbor Friends", "Night Courier", "Iron Verdict", "Cold Precinct", "Loud Static")
	sameNames(t, "owner by ids and kind", namesIn(t, string(k.owner.call("GET", "/api/v1/titles?brief=1&kind=show&ids="+all, "", 200)), "titles"),
		"Harbor Friends", "Cold Precinct")
	sameNames(t, "kid by ids", namesIn(t, string(k.kai.call("GET", "/api/v1/titles?brief=1&ids="+all, "", 200)), "titles"),
		"Gentle Meadow", "Paper Kite", "Harbor Friends")
	sameNames(t, "kid by allowed and blocked ids", namesIn(t, string(k.kai.call("GET", fmt.Sprintf("/api/v1/titles?brief=1&ids=%d,9101,9102,9104", k.ids["Paper Kite"]), "", 200)), "titles"),
		"Paper Kite")
	many := "1"
	for i := 2; i <= 500+1; i++ {
		many += "," + strconv.Itoa(i)
	}
	same := strings.TrimSuffix(strings.Repeat("1,", 500+1), ",")
	for _, q := range []string{"ids=9101", "brief=1&q=Iron&ids=9102", "brief=1&ids=", "brief=1&ids=x", "brief=1&ids=-4", "brief=1&ids=%2B5", "brief=1&ids=9101&ids=9102", "brief=1&ids=" + many, "brief=1&ids=" + same} {
		if code, body := k.owner.get("/api/v1/titles?" + q); code != http.StatusBadRequest {
			t.Errorf("%s: %d %.200s, want 400", q, code, body)
		}
	}
	if code, _ := k.owner.get("/api/v1/titles?brief=1&ids=" + strings.TrimSuffix(strings.Repeat("1,", 500), ",")); code != http.StatusOK {
		t.Errorf("%d ids: %d, want 200", 500, code)
	}
}

// route: GET /api/v1/titles
// With the music part off, ids does not bring an artist back.
func TestTitlesBriefByIDsKeepsPartsOff(t *testing.T) {
	t.Parallel()
	k := newKidRig(t, parts.Music)
	sameNames(t, "music off", namesIn(t, string(k.owner.call("GET", "/api/v1/titles?brief=1&ids=9102,9105", "", 200)), "titles"), "Iron Verdict")
	// Bad ids are refused even when the asked kind's part is off.
	if code, body := k.owner.get("/api/v1/titles?brief=1&kind=artist&ids=x"); code != http.StatusBadRequest {
		t.Errorf("kind=artist&ids=x with music off: %d %.200s, want 400", code, body)
	}
}
