package arbaso

import (
	"regexp"
	"fmt"
	"sort"
	"strconv"
)

type IndiSearch struct {
	FirstNamesRgx   string
	LastNamesRgx    string

	Birth DatePlaceSearch
	Death DatePlaceSearch
}

type DatePlaceSearch struct {
	YearStart  int
	YearEnd    int
	PlaceRgx   string
}

// -------------------------------------------------------------------

func (dp DatePlace) Match(s DatePlaceSearch) (ok bool) {
	if s.YearStart != 0 || s.YearEnd != 0 {
		year, found := DateIsYear(dp.Date())
		if !found {
			return false
		}
		if s.YearStart != 0 && year < s.YearStart {
			return false
		}
		if s.YearEnd != 0 && year > s.YearEnd {
			return false
		}
	}
	if s.PlaceRgx != "" {
		matched, err := regexp.MatchString(s.PlaceRgx, dp.Place())
		if err != nil || !matched {
			return false
		}
	}
	return true
}

func (i *Indi) Match(s IndiSearch) (ok bool) {
	if s.FirstNamesRgx != "" {
		matched, err := regexp.MatchString(s.FirstNamesRgx, i.FirstNames())
		if err != nil || !matched {
			return false
		}
	}

	if s.LastNamesRgx != "" {
		matched, err := regexp.MatchString(s.LastNamesRgx, i.LastNames())
		if err != nil || !matched {
			return false
		}
	}

	if !i.Birth().Match(s.Birth) {
		return false
	}

	if !i.Death().Match(s.Death) {
		return false
	}

	return true
}

// -------------------------------------------------------------------

func (g *Gedcom) Search(s IndiSearch) (il []*Indi) {
	for n := range g.Individuals {
		rec := g.Individuals[n]
		indi := (*Indi)(&rec)
		if indi.Match(s) {
			il = append(il, indi)
		}
	}
	return
}

// -------------------------------------------------------------------

type Tree map[string]*Indi

// sortIndis orders indis by birth year (individuals with a known
// birth year first, earliest first), then alphabetically by full
// name for ties (including individuals without a known birth year).
func sortIndis(indis []*Indi) {
	sort.SliceStable(indis, func(a, b int) bool {
		ya, oka := DateIsYear(indis[a].Birth().Date())
		yb, okb := DateIsYear(indis[b].Birth().Date())
		if oka != okb {
			return oka
		}
		if oka && okb && ya != yb {
			return ya < yb
		}
		return indis[a].FullName() < indis[b].FullName()
	})
}

// siblings returns i's siblings (from its first FAMC family), ordered
// by sortIndis. When excludeSelf is true, i itself is left out of
// the result.
func (i *Indi) siblings(excludeSelf bool) (sibs []*Indi) {
	famcs, err := i.Famc()
	if err != nil || len(famcs) == 0 {
		return nil
	}
	children, err := famcs[0].Children()
	if err != nil {
		return nil
	}
	for _, c := range children {
		if excludeSelf && indiEqual(c, i) {
			continue
		}
		sibs = append(sibs, c)
	}
	sortIndis(sibs)
	return
}

// GetTree builds a map of relatives reachable from i. Ancestors are
// indexed by a string of 'F' (father) and 'M' (mother) letters (eg.
// "FF" is the father's father, "MF" the mother's father), up to
// depth generations. Children are indexed as "C1", "C2", ... (first
// family found) and siblings as "S1", "S2", ..., both ordered by
// birth year first and then alphabetically. Siblings include i
// itself unless excludeSelf is true.
func (i *Indi) GetTree(depth int, excludeSelf bool) (t Tree) {
	t = Tree{}
	t[""] = i

	var gen func(prefix string, d int)
	gen = func(prefix string, d int) {
		if d <= 0 {
			return
		}
		for _, letter := range []string{"F", "M"} {
			key := prefix + letter
			rel := i.GetRelated(key)
			if rel == nil {
				continue
			}
			t[key] = rel
			gen(key, d-1)
		}
	}
	gen("", depth)

	fams, err := i.Fams()
	if err == nil {
		var children []*Indi
		for _, f := range fams {
			c, err := f.Children()
			if err != nil {
				continue
			}
			children = append(children, c...)
		}
		sortIndis(children)
		for n, c := range children {
			t[fmt.Sprintf("C%d", n+1)] = c
		}
	}

	for n, s := range i.siblings(excludeSelf) {
		t[fmt.Sprintf("S%d", n+1)] = s
	}

	return
}

// ["FF"] Father Father, ["MF"] Mother Father, ["C1"] First child,
// ["S1"] First sibling (both ordered by birth year, then name).
func (i *Indi) GetRelated(rel string) (r *Indi) {
	cur := i
	idx := 0
	for idx < len(rel) {
		switch rel[idx] {
		case 'F':
			famcs, err := cur.Famc()
			if err != nil || len(famcs) == 0 {
				return nil
			}
			h, err := famcs[0].Husband()
			if err != nil || h == nil {
				return nil
			}
			cur = h
			idx++
		case 'M':
			famcs, err := cur.Famc()
			if err != nil || len(famcs) == 0 {
				return nil
			}
			w, err := famcs[0].Wife()
			if err != nil || w == nil {
				return nil
			}
			cur = w
			idx++
		case 'C':
			idx++
			start := idx
			for idx < len(rel) && rel[idx] >= '0' && rel[idx] <= '9' {
				idx++
			}
			if start == idx {
				return nil
			}
			n, err := strconv.Atoi(rel[start:idx])
			if err != nil {
				return nil
			}
			fams, err := cur.Fams()
			if err != nil || len(fams) == 0 {
				return nil
			}
			var children []*Indi
			for _, f := range fams {
				c, err := f.Children()
				if err != nil {
					continue
				}
				children = append(children, c...)
			}
			sortIndis(children)
			if n < 1 || n > len(children) {
				return nil
			}
			cur = children[n-1]
		case 'S':
			idx++
			start := idx
			for idx < len(rel) && rel[idx] >= '0' && rel[idx] <= '9' {
				idx++
			}
			if start == idx {
				return nil
			}
			n, err := strconv.Atoi(rel[start:idx])
			if err != nil {
				return nil
			}
			sibs := cur.siblings(false)
			if n < 1 || n > len(sibs) {
				return nil
			}
			cur = sibs[n-1]
		default:
			return nil
		}
	}
	return cur
}

