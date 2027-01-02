package releasename

import (
	"regexp"
	"slices"
	"strings"
)

// Number forms read only when nothing plainer in the name gives one, and
// bareRange, the anime batch form read first of all.

var (
	// reAct is "- Act 2" at the end of a [group] name, right before its tags.
	reAct = regexp.MustCompile(`(?i)\s-\s+Act\s?(\d{1,2})\s*(?:[\[(]|$)`)
	// reGluedNumber is the number of a dotted name with nothing but its
	// dashes around it: "Tales.Of.Eternia-13-The.Departure".
	reGluedNumber = regexp.MustCompile(`(\p{L})-(\d{2,3})(v\d)?-(\p{L})`)
	// rePostCounter is the file counter of a Usenet subject: "[1/8]", "(01/13)".
	rePostCounter = regexp.MustCompile(`[\[(]\d{1,4}/\d{1,4}[\])]`)
	// reYearNext is a year right after a number: "Act 2 (1993)" is a movie.
	reYearNext = regexp.MustCompile(`^[\s\[(]*(?:19|20)\d\d\b`)
	// reExtraEnd is a name that ends in a kind of extra, or in a season: the
	// number after it is not an episode of the show's first season.
	reExtraEnd = regexp.MustCompile(`(?i)\b(?:OVA|OAD|SP|Specials?|Movie|(?:NC)?OP|(?:NC)?ED|PV|CM|Menu|II|III|IV|(?:\d(?:st|nd|rd|th)|Second|Third|Fourth|Final)[\s._]+Season)[\s._]*$`)
	// bareJoin joins two episodes: "-", " to ", "&", or nothing. Only a space or
	// a dot does not: "E03.E10.Protocol" is episode 3.
	bareJoin = `(?:` + sep + `?(?:[-~–—～&+]|to)` + sep + `?)?`
	// reBareEps is reBareEp and every later episode that has its own E: "E01-E16",
	// "E01 to E16", "E01E02", "E01-E16END".
	reBareEps  = regexp.MustCompile(`(?i)\b(?:E|Ep|Episode` + sep + `?)(\d{1,4})(?:v(\d))?(` + bareJoin + `Ep?\d{1,4}(?:v\d)?(?:(?:` + bareJoin + `|` + sep + `)Ep?\d{1,4}(?:v\d)?)*)(?:END|FIN)?\b`)
	reBareNext = regexp.MustCompile(`(?i)([-~–—～]|to)?` + sep + `?Ep?(\d{1,4})(?:v(\d))?`)
	// reBareTo is the last episode as a plain number: "-16", ".to.16", "-16END".
	reBareTo = regexp.MustCompile(`(?i)^(?:[-~–—～]|` + sep + `to` + sep + `)(\d{1,4})(?:v(\d))?(END|FIN)?\b`)
	// reRunWord is a word that may stand between a run and its tags: the end of
	// a batch, or the channel or service it came from.
	reRunWord    = regexp.MustCompile(`(?i)^(?:END|Fin|Final|Complete|Batch|Netflix|Disney(?:\+|Plus)?|Coupang|Play|KBS\d?|MBC|SBS|tvN|JTBC|OCN|ENA|HQ|VIU|Viki|TVING|Wavve|iQIYI|WeTV|Youku|Kocowa|Bilibili|Subbed|Subs?|Completa|VOSTFR)$`)
	reQuotedFile = regexp.MustCompile(`"([^"]+)\.([A-Za-z0-9]{2,4})"`)
)

// actNumber reads "Show - Act 2 [1080p]" as part 2 of a mini-series, as
// "Part 2" is. "Sister Act 2" has no dash before it and stays a title.
func actNumber(s string, ok bool) (showHit, int, int, bool) {
	m := reAct.FindStringSubmatchIndex(s)
	if !ok || m == nil || atoi(s[m[2]:m[3]]) == 0 || reYearNext.MatchString(s[m[3]:]) || reExtraEnd.MatchString(s[:m[0]]) {
		return showHit{}, 0, 0, false
	}
	return episodeHit(1, []int{atoi(s[m[2]:m[3]])}), m[0], m[3], true
}

// spaceGluedNumber sets such a number in the title apart, so it reads as
// "- 13 -" does. The tags are left alone: "x265-10-bit" holds no episode.
func spaceGluedNumber(s string) string {
	title := s
	if i := strings.IndexAny(s, "[("); i >= 0 {
		title = s[:i]
	}
	m := reGluedNumber.FindStringSubmatchIndex(title)
	if m == nil || tagNumbers[atoi(title[m[4]:m[5]])] || HasTag(title[:m[3]]) || reExtraEnd.MatchString(title[:m[3]]) || strings.HasPrefix(strings.ToLower(title[m[8]:]), "bit") {
		return s
	}
	end := m[5]
	if m[7] > 0 {
		end = m[7]
	}
	return s[:m[3]] + " - " + s[m[4]:end] + " - " + s[m[8]:]
}

// Runs that hold every episode, or the whole show, with no season.

var (
	// wholeRunWords start a run of every episode: "All", "Complete", "Full",
	// also "The Complete" and "Complete All".
	wholeRunWords = `(?i)\b(?:The` + sep + `)?(?:Complete` + sep + `(?:All` + sep + `)?|All` + sep + `|Full` + sep + `)`
	// runDash joins the first and the last number of a run: "1-39", "1 - 39",
	// "1 ~ 39", "1 to 39".
	runDash = sep + `*(?:[-~–—～]|to)` + sep + `*`
)

var (
	// reWholeRun is "All episodes 1-39", "Complete Episodes 1 to 52", "All
	// Eps. (1-39)", "The Complete Episodes - 1 - 39", "All Episodes: 1-39v2":
	// every episode of a show that numbers them through. "All Episode 1-39" is
	// read before, as episodes of the first season.
	reWholeRun = regexp.MustCompile(wholeRunWords + `(?:Episodes|Episods|Eps\.?)` + sep + `*[-:]?` + sep + `*[(\[]?(\d{1,4})` + runDash + `(\d{1,4})(?:v\d|END)?\b`)
	// reWholeRunFirst is "Complete 1-39 Episodes" (and the misspelt "Episods").
	reWholeRunFirst = regexp.MustCompile(wholeRunWords + `(\d{1,4})` + runDash + `(\d{1,4})` + sep + `(?:Episodes?|Episods?|Eps)\b`)
	// reMoreRuns is a second range after the first: "1-13 and 14-26" holds more
	// than the first run, which is then not read. A number alone after it
	// ("1-39, 1080p", "1-39 + 2 OVAs") is no second run, unless it ends the
	// name: the group step took "-26" from "1-13 and 14-26".
	reMoreRuns = regexp.MustCompile(`(?i)^[)\]]?` + sep + `*(?:and|[+,&])` + sep + `*\d{1,4}(?:` + runDash + `\d{1,4}\b|` + sep + `*$)`)
	// reCountWord before a run, with its number, says the run is a part's:
	// "Series 2 All Episodes 1-12", "Second Season", "Vol 2". A season form has
	// not read it, so the name is left unread. The word alone may be part of
	// the show's name ("Parts Unknown", "Book Club").
	reCountWord = regexp.MustCompile(`(?i)\b(?:(?:Seasons?|Series|Saison|Staffel|Temporada|Stagione|Vol(?:ume)?|Books?|Parts?|Cours?)` +
		sep + `*(?:\d|[IVX]+\b)|(?:\d{1,2}(?:st|nd|rd|th)|Second|Third|Fourth|Fifth|Final)` + sep + `+Season)`)
	// reAllSeasons is "All Seasons", "The Complete Seasons", "Complete All
	// Seasons": the whole show. Only for a show, since a film may be called that
	// ("A Man for All Seasons"). "Complete Seasons 1-3", "(1-3)" and "I-V" name
	// the seasons; "All Seasons 1080p" does not.
	reAllSeasons = regexp.MustCompile(`(?i)\b(?:(?:The` + sep + `)?Complete` + sep + `(?:All` + sep + `)?|All` + sep + `)Seasons\b(` + sep + `*[-:(\[]?` + sep + `*(?:\d{1,2}|[IVX]+)\b)?`)
)

// lastForms reads what is left when nothing plainer in the name gives
// numbers: "- Act 2" at the end of a [group] name, a run of every episode
// ("All Episodes 1-39") and, in a show search, the whole show ("All Seasons").
// So a season or an episode the name gives anywhere wins over them.
func lastForms(s string, anime, show bool) (showHit, int, int, bool) {
	if h, start, end, ok := actNumber(s, anime && show); ok {
		return h, start, end, true
	}
	if h, start, end, ok := wholeRun(s); ok {
		return h, start, end, true
	}
	// "All Seasons 5.1" gives no season: 5.1 is the sound.
	if m := reAllSeasons.FindStringSubmatchIndex(s); m != nil && (m[2] < 0 || reListChannels.MatchString(s[m[3]:])) && show {
		return showHit{kind: KindComplete}, m[0], m[1], true
	}
	return showHit{}, 0, 0, false
}

// wholeRun reads a run of every episode ("All Episodes 1-39"), and where it
// starts and ends in s. WholeRun marks it as a pack.
func wholeRun(s string) (showHit, int, int, bool) {
	for _, re := range []*regexp.Regexp{reWholeRun, reWholeRunFirst} {
		m := re.FindStringSubmatchIndex(s)
		if m == nil || isYearNum(s[m[2]:m[3]]) || isYearNum(s[m[4]:m[5]]) || reMoreRuns.MatchString(s[m[1]:]) ||
			reCountWord.MatchString(s[:m[0]]) {
			continue
		}
		if sp := span(atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])); len(sp) > 1 {
			return showHit{kind: KindAbsolute, n: ShowNumbers{Absolute: sp, WholeRun: true}}, m[0], m[1], true
		}
	}
	return showHit{}, 0, 0, false
}

// inWholeRun says the number at i in s is part of what looks like a run of
// every episode ("All Episodes 1 - 39"), with any second run after it ("and
// 14 - 26"). wholeRun reads it last, or leaves it unread when it refuses it
// ("Series 2 All Episodes 1 - 12"): it is no running number alone.
func inWholeRun(s string, i int) bool {
	for _, re := range []*regexp.Regexp{reWholeRun, reWholeRunFirst} {
		m := re.FindStringSubmatchIndex(s)
		if m == nil || isYearNum(s[m[2]:m[3]]) || isYearNum(s[m[4]:m[5]]) {
			continue
		}
		end := m[1]
		if more := reMoreRuns.FindStringIndex(s[end:]); more != nil {
			end += more[1]
		}
		return m[0] <= i && i < end
	}
	return false
}

// bareRange reads the running numbers of a batch that writes them without
// brackets, and where they start and end in s. It returns nil for years, a
// range that runs backwards, one that follows a season, an episode or
// another count, and a run of every episode.
func bareRange(s string) (numbers []int, start, end int) {
	m := reAnimeRange.FindStringSubmatchIndex(s)
	if m == nil || isYearNum(s[m[2]:m[3]]) {
		return nil, 0, 0
	}
	before := strings.TrimSpace(s[:m[0]])
	a, b := atoi(s[m[2]:m[3]]), atoi(s[m[4]:m[5]])
	if b <= a || reSeasonBefore.MatchString(before) || reNotRange.MatchString(before) ||
		reEpisodes.MatchString(before) || reSeasonRange.MatchString(before) || inWholeRun(s, m[2]) {
		return nil, 0, 0
	}
	return span(a, b), m[0], m[5]
}

// QuotedFile is the video file a Usenet subject quotes next to its file
// counter ("[1/8] \"[Group] Show - 02 [1080p].mkv\""). The words around it
// win when they say anything the file's name does not ("Second Season").
func QuotedFile(name string) (string, bool) {
	c := rePostCounter.FindStringIndex(name)
	if c == nil || strings.Count(name, `"`) != 2 {
		return "", false
	}
	m := reQuotedFile.FindStringSubmatchIndex(name)
	if m == nil || c[0] > m[0] && c[0] < m[1] || !isVideoExt(name[m[4]:m[5]]) {
		return "", false
	}
	file := name[m[2]:m[5]]
	known := strings.Fields(CleanName("x " + file))
	for _, w := range strings.Fields(CleanName("x " + rePostCounter.ReplaceAllString(name[:m[0]]+" "+name[m[1]:], " "))) {
		if w != "yenc" && !slices.Contains(known, w) {
			return "", false
		}
	}
	return file, true
}

// bareEpisodes reads episodes with no season before them. "E01-E16" is a run,
// for each end says it is an episode. "E01-16" is one only when it starts at 1
// and the tags follow: "E05-24" may be episode 5 of 24, and the 3 of "E01-3",
// shorter than the 01, the start of its name. On a file, "E01-16" may
// be episode 1 of 16, and stays that one. fix is the highest version's.
func bareEpisodes(s string, file bool) (eps []int, fix, start, end int, ok bool) {
	m := reBareEp.FindStringSubmatchIndex(s)
	if r := reBareEps.FindStringSubmatchIndex(s); r != nil && (m == nil || r[0] <= m[0]) {
		eps, fix = []int{atoi(s[r[2]:r[3]])}, showHit{}.version(s, r[4:6]).fix
		for _, x := range reBareNext.FindAllStringSubmatch(s[r[6]:r[7]], -1) {
			last, n := eps[len(eps)-1], atoi(x[2])
			switch {
			case n <= last || n-eps[0] > 2000:
				continue
			case x[1] == "":
				last = n - 1
			}
			for ; last < n; last++ {
				eps = append(eps, last+1)
			}
			fix = max(fix, atoi(x[3])-1)
		}
		return eps, fix, r[0], r[1], true
	}
	if m == nil {
		return nil, 0, 0, 0, false
	}
	eps, fix, start, end = []int{atoi(s[m[2]:m[3]])}, showHit{}.version(s, m[4:6]).fix, m[0], m[1]
	t := reBareTo.FindStringSubmatchIndex(s[end:])
	if t == nil || file || eps[0] != 1 {
		return eps, fix, start, end, true
	}
	num, rest := s[end+t[2]:end+t[3]], s[end+t[1]:]
	last := atoi(num)
	if last < 2 || last > 500 || len(num) < m[3]-m[2] || isYearNum(num) || tagNumbers[last] || reListChannels.MatchString(rest) ||
		t[6] < 0 && !tagsNext(rest) {
		return eps, fix, start, end, true
	}
	return span(1, last), max(fix, showHit{}.version(s[end:], t[4:6]).fix), start, end + t[1], true
}

// tagsNext says the name ends here or goes on with its tags. A language or a
// run word may start an episode's name ("E01-7.German.Spies"), so the word
// after it decides.
func tagsNext(rest string) bool {
	for {
		rest = strings.TrimLeft(rest, " ._-[]()")
		w := reListNext.FindString(rest)
		if !reRunWord.MatchString(w) && !isLangWord(w) {
			return knownNext(rest)
		}
		rest = rest[len(w):]
	}
}

// "Season 1 Episode 5", and the same in words other languages use:
// "Stagione 1 Episodio 5", "Staffel 1 Folge 5", "S02 Ep 05". A lone "E" counts
// only glued to its number: "Stagione 1 e 2" is two seasons. The groups are
// the season word, season, gap, episode word (one for several in the next),
// episode and version.
var reSeasonEpisode = regexp.MustCompile(`(?i)\b(?:(Season|Stagione|Saison|Temporada|Staffel)` + sep + `?|S)(\d{1,3})([\s._,()\[\]-]{0,4})` +
	`(?:((Episodi|Episodios|Epis[oó]dios|[EÉ]pisodes|Puntate|Cap[ií]tulos|Folgen)|Episodio|Epis[oó]dio|[EÉ]pisode|Puntata|Cap[ií]tulo|Folge|Ep\.?)` + sep + `?|E)` +
	`(\d{1,4})(?:v(\d))?\b`)

// reMoreEp is what may name more episodes after the first: a joiner, maybe
// "E" or the episode word again, and a number.
var reMoreEp = regexp.MustCompile(`(?i)^(?:[\s._]*?(->|[-–—~+&,/]|à|(?:to|thru|al|fino[\s._]al?|a|bis|e|y|und|et|and)\b)[\s._]*|[\s._]+)` +
	`((?:Episodio|Epis[oó]dio|[EÉ]pisode|Puntata|Cap[ií]tulo|Folge|Ep?\.?)[\s._]*)?(\d{1,4})(?:v\d)?\b`)

// seasonEpisode reads a season and its episodes written out. It reads nothing,
// leaving the season, when it can't tell which episodes the name means.
func seasonEpisode(s string) (showHit, int, int, bool) {
	var none showHit
	m := reSeasonEpisode.FindStringSubmatchIndex(s)
	if m == nil {
		return none, 0, 0, false
	}
	group := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return s[m[2*i]:m[2*i+1]]
	}
	season, word, first := strings.ToLower(group(1)), strings.ToLower(group(4)), atoi(group(6))
	short := len(word) <= 3 // "Ep", "Ep." or "E"
	if season == "" && (!short || word == "" || group(3) == "") {
		return none, 0, 0, false // after a bare S only "S02 Ep 05"
	}
	// "Season 1 Episode 5" was read before the other words were, so it still
	// is when what follows says nothing.
	old := season == "season" && word == "episode" && strings.Trim(group(3), " ._-") == ""
	// "Episodio 2019" is a year, and "Temporada 1 Capitulo 105" may be episode 5.
	if !old && isYearNum(group(6)) || strings.HasPrefix(word, "cap") && first >= 100 {
		return none, 0, 0, false
	}
	eps, end := []int{first}, m[1]
	for {
		x := reMoreEp.FindStringSubmatch(s[end:])
		if x == nil {
			break
		}
		rest, n, last := s[end+len(x[0]):], atoi(x[3]), eps[len(eps)-1]
		if x[2] == "" && (isYearNum(x[3]) || n == 264 || n == 265) { // a year or a codec
			break
		}
		// A number with nothing joining it ("Ep 01 10") may end a run.
		bare := x[1] == "" && x[2] == ""
		if bare && (n <= last || !tagsNext(rest)) {
			break
		}
		var add []int
		if !bare && n > last && (x[2] != "" || tagsNext(rest)) {
			switch strings.ToLower(x[1]) {
			case "-", "–", "—", "~", "to", "thru", "al", "a", "à", "bis":
				add = span(last+1, n)
			case "":
				add = []int{n}
			default: // "and", and the ranges not read ("1 fino al 10"): two in a row only
				if n == last+1 {
					add = []int{n}
				}
			}
		}
		if add == nil {
			if old {
				break
			}
			return none, 0, 0, false
		}
		eps, end = append(eps, add...), end+len(x[0])
	}
	if group(5) != "" && len(eps) == 1 {
		return none, 0, 0, false // "Episodi 10" may count them
	}
	return episodeHit(atoi(group(2)), eps).version(s, m[14:16]), m[0], end, true
}
