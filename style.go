package arbaso

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"unicode/utf8"
)

type Style struct {
	Provinces    []string
	Towns        []string
	// Countries lists country/region names (eg. "Basque Country") at
	// which a place name is cut off on the right: anything from a
	// matching comma-separated segment onwards (including real
	// countries that come after it, eg. "Espainia"/"France") is
	// dropped. See FitPlaceFull.
	Countries    []string
	Particles    []string
	Abreviations map[string]string
	PlaceAliases map[string]string
	MaxFirstNames int
	MaxLastNames  int
	MaxBirthDeathPlace int
}

func (s *Style) LoadFile(filename string) (err error) {
	var data []byte
	data, err = os.ReadFile(filename)
	if err != nil { return }
	err = json.Unmarshal(StripJSONComments(data), s)
	return
}

func (s *Style) isParticle(w string) bool {
	for _, p := range s.Particles {
		if w == p {
			return true
		}
	}
	return false
}

func (s *Style) cutWords(words []string, max int) (o string) {
	// Keep as many whole words as fit, and only append a partial word
	// with a trailing "-" if there is room for at least one character
	// of it plus the dash.
	var fitted []string
	usedLen := 0
	cutWordIdx := -1
	for idx, w := range words {
		wlen := utf8.RuneCountInString(w)
		sep := 0
		if len(fitted) > 0 {
			sep = 1
		}
		if usedLen+sep+wlen <= max {
			fitted = append(fitted, w)
			usedLen += sep + wlen
		} else {
			cutWordIdx = idx
			break
		}
	}

	o = strings.Join(fitted, " ")

	if cutWordIdx >= 0 {
		sep := 0
		if len(fitted) > 0 {
			sep = 1
		}
		avail := max - usedLen - sep - 1
		if avail >= 1 {
			w := []rune(words[cutWordIdx])
			if avail > len(w) {
				avail = len(w)
			}
			if o != "" {
				o += " "
			}
			o += string(w[:avail]) + "-"
		}
	}

	return
}

// FitName shrinks n to max characters trying, at each level, first to
// fit by abbreviating words (via Style.Abreviations) and only when
// that is not enough, drops the rightmost word and retries. Eg. with
// max=6 and words "Juan Ygnacio Antonio" (Ygnacio abbreviating to
// "Yg."): "Juan Ygnacio Antonio" -> "Juan Yg. Antonio" -> "Juan
// Ygnacio" -> "Juan Yg." -> "Juan". If even a single word does not
// fit, it falls back to letter-cutting (Style.cutWords).
func (s *Style) FitName(n string, max int) (o string) {
	var words []string
	for _, w := range strings.Fields(n) {
		if s.isParticle(w) {
			continue
		}
		words = append(words, w)
	}

	o = strings.Join(words, " ")

	if max == 0 {
		return
	}

	if utf8.RuneCountInString(o) <= max {
		return
	}

	for level := len(words); level >= 1; level-- {
		cur := append([]string(nil), words[:level]...)
		joined := strings.Join(cur, " ")
		if utf8.RuneCountInString(joined) <= max {
			return joined
		}
		for idx, w := range cur {
			abbr, ok := s.Abreviations[w]
			if !ok {
				continue
			}
			cur[idx] = abbr
			joined = strings.Join(cur, " ")
			if utf8.RuneCountInString(joined) <= max {
				return joined
			}
		}
		if level == 1 {
			return s.cutWords(cur, max)
		}
	}

	return
}

// FitPlain truncates s to max characters without removing particles
// or applying abbreviations, cutting only at word boundaries and
// appending a trailing "-" when a word had to be cut mid-way.
func (s *Style) FitPlain(str string, max int) (o string) {
	if max == 0 {
		return str
	}
	if utf8.RuneCountInString(str) <= max {
		return str
	}
	return s.cutWords(strings.Fields(str), max)
}

// FitPlace removes everything to the left of the first word that
// matches a known town name (Style.Towns), so that long hierarchical
// place names (eg. "Province, Bigger Region, Country") are reduced
// down to the town and whatever comes after it.
func (s *Style) FitPlace(place string) (o string) {
	words := strings.Fields(place)
	idx := -1
	for i, w := range words {
		wt := strings.Trim(w, ",")
		for _, t := range s.Towns {
			if wt == t {
				idx = i
				break
			}
		}
		if idx >= 0 {
			break
		}
	}
	if idx < 0 {
		return place
	}
	return strings.Join(words[idx:], " ")
}

// ApplyAliases replaces every known PlaceAliases key found in place
// (longest keys first, so multi-word names are matched before any of
// their individual words) with its alias.
func (s *Style) ApplyAliases(place string) (o string) {
	o = place
	keys := make([]string, 0, len(s.PlaceAliases))
	for k := range s.PlaceAliases {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool {
		return len(keys[a]) > len(keys[b])
	})
	for _, k := range keys {
		o = strings.ReplaceAll(o, k, s.PlaceAliases[k])
	}
	return
}

// cutCountry drops the right-hand part of a comma-separated place
// name from the first segment that exactly matches a known
// Style.Countries entry onwards (that segment included), so eg.
// "Errezil, Gipuzkoa, Basque Country, Espainia" (after a
// "Basque Country" PlaceAliases entry/match) becomes "Errezil,
// Gipuzkoa, Basque Country": the real country after it is dropped.
func (s *Style) cutCountry(place string) (o string) {
	if len(s.Countries) == 0 {
		return place
	}
	parts := strings.Split(place, ",")
	for i, p := range parts {
		pt := strings.TrimSpace(p)
		for _, c := range s.Countries {
			if pt == c {
				return strings.TrimSpace(strings.Join(parts[:i+1], ","))
			}
		}
	}
	return place
}

// FitPlaceFull applies aliases, then cuts down to the town, then
// applies aliases again (since either step can expose names that only
// match after the other has run), then cuts off anything past a
// known country (see cutCountry).
func (s *Style) FitPlaceFull(place string) (o string) {
	o = s.ApplyAliases(place)
	o = s.FitPlace(o)
	o = s.ApplyAliases(o)
	o = s.cutCountry(o)
	return
}
