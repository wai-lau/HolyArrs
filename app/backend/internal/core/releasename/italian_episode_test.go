package releasename

import (
	"slices"
	"testing"
)

// Italian sites, and others, write the episode in words: "Stagione 2 Episodio
// 5". Each line says the episodes read; before this a name read as the whole
// season (pack) unless noted.
func TestItalianEpisodeWords(t *testing.T) {
	for _, tc := range []struct {
		name     string
		season   int
		episodes []int // nil: the whole season
	}{
		{"Holy.Show.Stagione.2.Episodio.5.iTA.720p", 2, []int{5}},
		{"Holy Show - Stagione 2 - Puntata 4 [1080p]", 2, []int{4}},
		{"Holy.Show.stagione_1_episodio_12", 1, []int{12}},
		{"Holy Show Stagione 3 Episodi 1-4 ITA", 3, span(1, 4)},
		{"Holy Show Stagione 3 Puntate 5-6", 3, span(5, 6)},
		{"Holy Show Stagione 2 Episodio 5v2", 2, []int{5}},
		{"Holy Show Stagione 2 Episodio 5-480p", 2, []int{5}},
		{"Holy Show Stagione 2 Episodio 5 - 720p", 2, []int{5}},
		{"Holy Show Stagione 2 Puntata 5 di 8", 2, []int{5}},
		// A last "-2" is taken for the release group.
		{"Holy Show Stagione 2 Episodio 5-2", 2, []int{5}},
		{"Holy Show Stagione 2 Ep 5", 2, []int{5}},
		{"Holy Show Stagione 2 Ep. 05 ITA", 2, []int{5}},
		{"Holy.Show.Stagione.2.E05", 2, []int{5}},
		{"Holy Show S02 Ep 05", 2, []int{5}},
		{"Holy Show Stagione 2, Episodio 5", 2, []int{5}},
		{"Holy Show [Stagione 2] [Episodio 5]", 2, []int{5}},
		{"Holy Show Stagione 2 (Puntata 5)", 2, []int{5}},
		{"Holy Show Temporada 2 Episodio 5", 2, []int{5}},
		{"Holy Show Temporada 2 Capitulo 5", 2, []int{5}},
		{"Holy Show Temporada 2 Episódio 5", 2, []int{5}},
		{"Holy Show Saison 2 Épisode 5", 2, []int{5}},
		{"Holy Show Staffel 2 Folge 5", 2, []int{5}},

		// Every episode of a run, however its end is written.
		{"Holy Show Stagione 2 Episodi 1 - 5", 2, span(1, 5)},
		{"Holy Show Temporada 2 Capítulos 5-6", 2, span(5, 6)},
		{"Holy Show Staffel 2 Folgen 1 - 3", 2, span(1, 3)},
		{"Holy Show Season 2 Episodes 1-10", 2, span(1, 10)},
		{"Holy Show Saison 2 Episodes 1 - 10", 2, span(1, 10)},
		{"Holy Show Temporada 2 Episódios 1-5", 2, span(1, 5)},
		{"Season.1.E01-E10.1080p.WEB-DL", 1, span(1, 10)},
		{"Holy Show Season 1 (E01-E10)", 1, span(1, 10)},
		{"Holy Show Staffel 1 E01-E10", 1, span(1, 10)},
		{"Holy Show Temporada 1 E01 E02 E03", 1, span(1, 3)},
		{"Holy Show S02 Ep 01-10", 2, span(1, 10)},
		{"Holy Show S02 Ep 1 - 10", 2, span(1, 10)},
		{"Holy Show S02 Ep 01-Ep 10", 2, span(1, 10)},
		{"Holy Show S02 Ep 1 to 10", 2, span(1, 10)},
		{"Holy Show S02 EP 01~12", 2, span(1, 12)},
		{"Holy Show S02 Ep 05-06", 2, span(5, 6)},
		{"Holy Show Season 2 Ep 1 - 10", 2, span(1, 10)},
		{"Holy Show Season 2 Ep 1 to 10", 2, span(1, 10)},
		{"Holy Show Stagione 2 Ep 1 - 10", 2, span(1, 10)},
		{"Holy.Show.Stagione.2.Ep.1.a.10.ITA", 2, span(1, 10)},
		{"Holy Show Saison 2 Ep 1 a 10", 2, span(1, 10)},
		{"Holy Show Stagione 2 Episodi 1 e 2", 2, span(1, 2)},
		{"Holy Show Staffel 1 Folge 1+2", 1, span(1, 2)},
		{"Holy Show Stagione 2 Episodio01-Episodio10", 2, span(1, 10)},
		{"Holy Show Saison 2 Épisode01 Épisode02 Épisode03", 2, span(1, 3)},
		// "Season 1 Episode" read as one episode before.
		{"Holy Show Season 3 Episode 1-3 1080p", 3, span(1, 3)},
		{"Holy Show Season 2 Episode 5-24 Hours", 2, []int{5}},
		{"Holy Show Season 2 Episode 5-100 Ways", 2, []int{5}},
		{"Holy Show Season 2 Episode 5-264", 2, []int{5}},
		{"Holy Show Season 2 Episode 5-2", 2, []int{5}},
		// A language may start the episode's name.
		{"Holy Show Season 1 Episode 5 - 12 Italian Meals 1080p", 1, []int{5}},
		{"Holy Show Season 1 Episode 1-7 German Spies", 1, []int{1}},
		{"Holy Show Stagione 2 Ep 01—10", 2, span(1, 10)},
		{"Holy Show Temporada 2 Capitulos 1 al 10", 2, span(1, 10)},
		{"Holy Show Season 2 Ep 1 thru 10", 2, span(1, 10)},
		{"Holy Show Stagione 2 Episodi 1-10 ITA ENG SUB 1080p", 2, span(1, 10)},
		{"Holy Show Season 2 Episode 1-10 ITA SUB 1080p", 2, span(1, 10)},

		// In doubt it stays the season, as before.
		{"Holy.Show.Stagione.2.Completa.iTA.1080p", 2, nil},
		{"Holy Show Stagione 2 1080p", 2, nil},
		{"Holy Show Stagione 1 e 2", 1, nil},
		{"Holy Show Temporada 1 e 2", 1, nil},
		{"Holy Show Stagione 1 e 2 e 3 Completa", 1, nil},
		{"Holy Show Season 4 E 20 Anos", 4, nil},
		{"Holy Show Stagione 1 [E01-E10]", 1, nil}, // square brackets are read as tags
		{"Holy Show Stagione 2 Ep 1/10", 2, nil},
		{"Holy Show Stagione 2 Ep 01_10", 2, nil},
		{"Holy Show Stagione 2 Ep 01 10", 2, nil},
		{"Holy Show Stagione 2 Ep 01 -> 10", 2, nil},
		{"Holy.Show.Stagione.2.Ep.1...10.720p", 2, nil},
		{"Holy Show Stagione 2 Ep 1 fino a 10", 2, nil},
		{"Holy Show Stagione 2 Ep 1 fino al 10", 2, nil},
		{"Holy Show Stagione 2 Ep 1 - 10 Finali", 2, nil},
		{"Holy Show Stagione 2 Episodio 5 - 24 Ore", 2, nil},
		{"Holy Show Stagione 1 Episodi 10", 1, nil},
		{"Holy Show S01 EP 2019 1080p", 1, nil},
		{"Holy Show Season 1 EP 2019", 1, nil},
		{"Holy Show Temporada 1 Capitulo 105", 1, nil},
		{"Holy Show Stagione 2 Episodio 2019", 2, nil},
	} {
		r := Parse(tc.name, Hints{}).Show
		if r == nil || !slices.Equal(r.Seasons, []int{tc.season}) || !slices.Equal(r.Episodes, tc.episodes) {
			t.Errorf("%s: got %+v, want season %d episodes %v", tc.name, r, tc.season, tc.episodes)
		}
	}
	if got := Parse("Holy.Show.Stagione.2.Episodio.5.720p", Hints{}).Title.Value; got != "Holy Show" {
		t.Errorf("title: got %q", got)
	}
	if got := Parse("Holy Show Stagioni 1-3 ITA", Hints{}); got.Show == nil || !slices.Equal(got.Show.Seasons, []int{1, 2, 3}) {
		t.Errorf("several seasons: %+v", got.Show)
	}
	// A range too wide to be one stays unread, and an episode word without a
	// season is a film's title as before.
	for _, name := range []string{"Some.Show.S01E01-E900.1080p.WEB-DL", "Star.Wars.Episodio.I.1999.iTA.1080p", "La Puntata 2005 1080p", "Episodio 3 La vendetta 2005"} {
		if got := Parse(name, Hints{}); got.Show != nil {
			t.Errorf("%s: read as a show %+v", name, got.Show)
		}
	}
}
