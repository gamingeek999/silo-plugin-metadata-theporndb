// Package names reads what a downloaded video's file name says about it.
package names

import (
	"regexp"
	"strings"
	"unicode"
)

// Name is a file name taken apart, as Silo passes it on: without extension and
// mostly without its resolution.
type Name struct {
	Source    string // studio or uploader: "Vixen", "samplemodel"
	ID        string // the source's own number: "107213", "60123456789ab"
	Title     string
	Date      string // YYYY-MM-DD, in "vixen.26.05.26.title" names only
	PimpBunny bool   // marked as downloaded from PimpBunny
}

var (
	tagRE  = regexp.MustCompile(`(?i)(\s*\[[^\]]*\]|\s*\(\d\)|\s+\d{3,4}p)$`)
	siteRE = regexp.MustCompile(`(?i)^(pornhub|fansdb)\s*-\s*`)
	// Long names are cut short, marker included: "… Glass Walls Pim".
	bunnyRE    = regexp.MustCompile(`(?i)[\s_]+pimpb\w*$`)
	bunnyCutRE = regexp.MustCompile(`\s+(Pim|Pimp)$`)
	idRE       = regexp.MustCompile(`^(.{1,60}?)\s+#(\S+)(?:\s+s\d+)?\s+-\s+(.+)$`)
	releaseRE  = regexp.MustCompile(`(?i)^([a-z0-9]+)[ .](\d\d)[ .](\d\d)[ .](\d\d)[ .](.+?)(?:[ .]xxx\b.*)?$`)
	networkRE  = regexp.MustCompile(`(?i)\s*\((onlyfans|fansly|manyvids)\)$`)
	sourceRE   = regexp.MustCompile(`^(.{1,40}?)\s+-\s+(.+)$`)
)

const cutLength = 70

func Parse(s string) Name {
	s = strings.Join(strings.Fields(s), " ")
	for {
		t := strings.TrimSpace(tagRE.ReplaceAllString(s, ""))
		if t == s || t == "" {
			break
		}
		s = t
	}
	var n Name
	if bunnyRE.MatchString(s) {
		n.PimpBunny, s = true, bunnyRE.ReplaceAllString(s, "")
	} else if len(s) >= cutLength && bunnyCutRE.MatchString(s) {
		n.PimpBunny, s = true, bunnyCutRE.ReplaceAllString(s, "")
	}
	s = siteRE.ReplaceAllString(s, "")
	if m := idRE.FindStringSubmatch(s); m != nil {
		n.Source, n.ID, s = m[1], m[2], m[3]
	} else if m := releaseRE.FindStringSubmatch(s); m != nil {
		n.Source, n.Date, s = m[1], "20"+m[2]+"-"+m[3]+"-"+m[4], m[5]
	} else if m := sourceRE.FindStringSubmatch(s); m != nil {
		n.Source, s = m[1], m[2]
	}
	n.Source = networkRE.ReplaceAllString(n.Source, "")
	// "Name - Title_Name_1080p" repeats the source at the end.
	if n.Source != "" && !n.PimpBunny {
		if words := strings.Fields(s); len(words) > 1 {
			for k := 1; k <= 3 && k < len(words); k++ {
				if Squash(strings.Join(words[len(words)-k:], "")) == Squash(n.Source) {
					s = strings.TrimRight(strings.Join(words[:len(words)-k], " "), " -")
					break
				}
			}
		}
	}
	n.Title = strings.TrimSpace(s)
	return n
}

// Squash keeps only letters and digits, in lower case.
func Squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

var apostrophes = strings.NewReplacer("'", "", "’", "", "‘", "", "`", "")

// Words are the words of a title in lower case, without punctuation.
func Words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(apostrophes.Replace(s)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Similarity is 1 for the same words and 0 for none in common.
func Similarity(a, b string) float64 {
	x, y := Words(a), Words(b)
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	count := map[string]int{}
	for _, w := range x {
		count[w]++
	}
	shared := 0
	for _, w := range y {
		if count[w] > 0 {
			count[w]--
			shared++
		}
	}
	return 2 * float64(shared) / float64(len(x)+len(y))
}

// SameTitle reports whether a listed title is the one in the file name. The
// source's name may be missing from either, as in "Title - samplemodel". Short
// titles ("Try Me") are shared by many videos, so they are never enough.
func (n Name) SameTitle(listed string) bool {
	return len(Words(n.Title)) >= 4 && n.TitleSimilarity(listed) >= 0.9
}

func (n Name) TitleSimilarity(listed string) float64 {
	best := Similarity(n.Title, listed)
	if n.Source != "" {
		best = max(best, Similarity(n.Title+" "+n.Source, listed), Similarity(n.Title, listed+" "+n.Source))
	}
	return best
}
