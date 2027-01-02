package library

import (
	"testing"

	"github.com/HolyArrs/holyarrs/app/backend/internal/mediafiles"
)

// A video in an extras folder is an extra to show scans, except in the
// specials folders, or when the release name reader takes its name for a
// season 0 episode, in any of the shapes it reads: a special wherever it sits.
func TestShowExtra(t *testing.T) {
	cases := []struct {
		rel, specials string
		want          bool
	}{
		{"Extras/Lab Show - Behind the Lab.mkv", "", true},
		{"Extras/Lab Show - Behind the Lab.mkv", "Extras", false},
		{"Specials/Lab Show - Behind the Lab.mkv", "", false},
		{"Specials/Extras/Making Of.mkv", "", true},
		{"Extras/S01 - Inside Episode 1.mkv", "", true},
		{"Extras/Lab.Show.S01E01.Featurette.mkv", "", true},
		{"Extras/Lab Show - S00E01 - Behind the Lab.mkv", "", false},
		{"Season 1/Featurettes/Lab.Show.s0e1.mkv", "", false},
		{"Extras/Lab.Show.S00.E01.mkv", "", false},
		{"Extras/Lab Show S00 E01.mkv", "", false},
		{"Extras/Lab Show - S00-E01.mkv", "", false},
		{"Extras/Lab Show S00Ep01.mkv", "", false},
		{"Extras/Lab Show - Season 0 Episode 1.mkv", "", false},
		{"Extras/Lab Show - 0x01 - Behind the Lab.mkv", "", false},
		{"Extras/Lab Show - 1x01 - Inside.mkv", "", true},
		{"Extras/Lab Show - Episode 1 Commentary.mkv", "", true},
		{"Lab Show - Behind the Lab.mkv", "", false},
	}
	for _, c := range cases {
		if got := ShowExtra(c.rel, c.specials); got != c.want {
			t.Errorf("ShowExtra(%q, %q) = %v, want %v", c.rel, c.specials, got, c.want)
		}
	}
}

// The specials folder is named as the naming settings write it on disk, also
// while new seasons get no folders.
func TestSpecialsDir(t *testing.T) {
	for _, folders := range []bool{true, false} {
		ns := mediafiles.NamingSettings{SpecialsFolder: "Extras?", SeasonFolders: folders}
		if got := SpecialsDir(ns); got != "Extras" {
			t.Errorf("season folders %v: %q", folders, got)
		}
	}
}
