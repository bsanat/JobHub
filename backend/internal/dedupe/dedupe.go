// Package dedupe finds the same vacancy published in several places (company
// site, hh.kz, Telegram channels, aggregators) so the public feed shows it once.
// Rows are never deleted: each copy keeps its own source tracking and expiry,
// and a copy only points at the canonical posting.
package dedupe

import (
	"sort"
	"strings"
	"time"
	"unicode"
)

// Posting is the minimum a source copy needs for comparison.
type Posting struct {
	ID              string
	Source          string
	Title           string
	Company         string
	CityID          string
	Description     string
	FullDescription bool
	SeenAt          time.Time
}

// Match links a duplicate copy to the posting the feed keeps.
type Match struct {
	JobID       string
	CanonicalID string
	Score       float64
	Reason      string
}

// Thresholds are deliberately strict: showing a rare duplicate is better than
// hiding a different vacancy.
const (
	titleSame        = 0.8
	titleLoose       = 0.5
	descForUnknownCo = 0.5
	descNearCopy     = 0.85
	descDifferent    = 0.2
	window           = 60 * 24 * time.Hour
)

// SourcePriority ranks where the canonical copy should come from: the
// employer's own posting first, reposts last.
func SourcePriority(source string) int {
	provider, _, _ := strings.Cut(source, ":")
	switch provider {
	case "jobhub":
		return 100
	case "greenhouse", "lever", "smartrecruiters", "careers", "airastana", "kcell", "kzcompany", "kzcompanies", "staticcareers", "alatau", "astanahub", "qsamruk":
		return 90
	case "hh":
		return 70
	case "linkedin":
		return 60
	case "jooble", "publicapi", "demo":
		return 40
	case "telegram", "tgweb":
		return 30
	}
	return 50
}

type prepared struct {
	Posting
	titleTokens map[string]struct{}
	shingles    map[string]struct{}
	company     string
}

// Find returns one Match per duplicate copy. Postings from the native JobHub
// source are never marked as duplicates: employers own those.
func Find(postings []Posting) []Match {
	items := make([]prepared, len(postings))
	for i, p := range postings {
		items[i] = prepared{Posting: p, titleTokens: tokenSet(NormalizeTitle(p.Title)), shingles: Shingles(p.Description, 3), company: NormalizeCompany(p.Company)}
	}
	// Block by city so comparison stays near-linear; an unknown city is
	// compared with every city.
	byCity := map[string][]int{}
	for i, it := range items {
		byCity[it.CityID] = append(byCity[it.CityID], i)
	}
	parent := make([]int, len(items))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	type edge struct {
		score  float64
		reason string
	}
	best := map[[2]int]edge{}
	compare := func(i, j int) {
		if score, reason, ok := same(items[i], items[j]); ok {
			a, b := find(i), find(j)
			if a != b {
				parent[a] = b
			}
			key := [2]int{min(i, j), max(i, j)}
			if score > best[key].score {
				best[key] = edge{score, reason}
			}
		}
	}
	cities := make([]string, 0, len(byCity))
	for city := range byCity {
		cities = append(cities, city)
	}
	sort.Strings(cities)
	for _, city := range cities {
		group := byCity[city]
		for x := 0; x < len(group); x++ {
			for y := x + 1; y < len(group); y++ {
				compare(group[x], group[y])
			}
			if city != "" {
				for _, j := range byCity[""] {
					compare(group[x], j)
				}
			}
		}
	}
	clusters := map[int][]int{}
	for i := range items {
		clusters[find(i)] = append(clusters[find(i)], i)
	}
	matches := []Match{}
	for _, members := range clusters {
		if len(members) < 2 {
			continue
		}
		canonical := members[0]
		for _, m := range members[1:] {
			if better(items[m].Posting, items[canonical].Posting) {
				canonical = m
			}
		}
		for _, m := range members {
			if m == canonical || items[m].Source == "jobhub" {
				continue
			}
			e := best[[2]int{min(m, canonical), max(m, canonical)}]
			if e.reason == "" {
				e = edge{score: 0, reason: "cluster"}
				for _, other := range members {
					if got, ok := best[[2]int{min(m, other), max(m, other)}]; ok && got.score > e.score {
						e = got
					}
				}
			}
			matches = append(matches, Match{JobID: items[m].ID, CanonicalID: items[canonical].ID, Score: e.score, Reason: e.reason})
		}
	}
	sort.Slice(matches, func(a, b int) bool { return matches[a].JobID < matches[b].JobID })
	return matches
}

func same(a, b prepared) (float64, string, bool) {
	if a.ID == b.ID {
		return 0, "", false
	}
	if a.Source == "jobhub" && b.Source == "jobhub" {
		return 0, "", false
	}
	if !a.SeenAt.IsZero() && !b.SeenAt.IsZero() {
		gap := a.SeenAt.Sub(b.SeenAt)
		if gap < 0 {
			gap = -gap
		}
		if gap > window {
			return 0, "", false
		}
	}
	if a.CityID != "" && b.CityID != "" && a.CityID != b.CityID {
		return 0, "", false
	}
	title := Jaccard(a.titleTokens, b.titleTokens)
	desc := Jaccard(a.shingles, b.shingles)
	hasDesc := len(a.shingles) >= 8 && len(b.shingles) >= 8
	switch {
	case a.company != "" && b.company != "" && a.company != b.company:
		return 0, "", false
	case a.company != "" && a.company == b.company && title >= titleSame:
		// Same company and role. Two long, very different texts mean two
		// separate openings that happen to share a title.
		if hasDesc && a.FullDescription && b.FullDescription && desc < descDifferent {
			return 0, "", false
		}
		return title, "company_title", true
	case title >= titleSame && hasDesc && desc >= descForUnknownCo:
		return (title + desc) / 2, "title_text", true
	case title >= titleLoose && hasDesc && desc >= descNearCopy:
		return desc, "text_copy", true
	}
	return 0, "", false
}

func better(a, b Posting) bool {
	if pa, pb := SourcePriority(a.Source), SourcePriority(b.Source); pa != pb {
		return pa > pb
	}
	if a.FullDescription != b.FullDescription {
		return a.FullDescription
	}
	if len(a.Description) != len(b.Description) {
		return len(a.Description) > len(b.Description)
	}
	if !a.SeenAt.Equal(b.SeenAt) {
		return !a.SeenAt.IsZero() && (b.SeenAt.IsZero() || a.SeenAt.Before(b.SeenAt))
	}
	return a.ID < b.ID
}

var legalForms = map[string]bool{
	"тоо": true, "ао": true, "ип": true, "оао": true, "зао": true, "ооо": true, "пао": true, "кх": true, "гкп": true, "ргп": true, "нао": true, "жшс": true, "ақ": true,
	"llp": true, "jsc": true, "llc": true, "ltd": true, "inc": true, "corp": true, "plc": true, "gmbh": true, "co": true, "company": true, "компания": true, "группа": true, "group": true,
	"kazakhstan": true, "казахстан": true, "қазақстан": true, "kz": true,
}

// NormalizeCompany drops legal forms, quotes and country suffixes:
// «ТОО "Kaspi.kz"» and "Kaspi kz LLP" both become "kaspi".
func NormalizeCompany(name string) string {
	words := words(name)
	out := words[:0]
	for _, w := range words {
		if !legalForms[w] {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

var titleNoise = map[string]bool{"м": true, "ж": true, "мж": true, "вакансия": true, "требуется": true, "срочно": true, "hiring": true, "we": true, "are": true, "ищем": true, "бос": true, "орын": true}

// NormalizeTitle lowercases, folds ё and drops gender markers and filler words.
func NormalizeTitle(title string) string {
	words := words(title)
	out := words[:0]
	for _, w := range words {
		if !titleNoise[w] {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// Shingles returns word n-grams of the first ~2000 characters of text.
func Shingles(text string, n int) map[string]struct{} {
	if len(text) > 2000 {
		text = text[:2000]
	}
	w := words(text)
	set := map[string]struct{}{}
	for i := 0; i+n <= len(w); i++ {
		set[strings.Join(w[i:i+n], " ")] = struct{}{}
	}
	return set
}

func Jaccard(a, b map[string]struct{}) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	shared := 0
	for k := range a {
		if _, ok := b[k]; ok {
			shared++
		}
	}
	return float64(shared) / float64(len(a)+len(b)-shared)
}

func tokenSet(s string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, w := range strings.Fields(s) {
		set[w] = struct{}{}
	}
	return set
}

func words(s string) []string {
	s = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(s, "ё", "е"), "Ё", "е"))
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
