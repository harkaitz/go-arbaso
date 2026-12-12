package arbaso

import (
	"encoding/json"
	"os"
)

type Calculator struct {
	MaleLifespan   int
	FemaleLifespan int
	// SpouseAgeGap overrides maxSpouseAgeGap (the number of years of
	// age difference between spouses above which WarnSpouseAgeGap is
	// raised), when set to a positive value.
	SpouseAgeGap int
	// IgnoreWarnings/IgnoreResearch map a FamilySearch ID to the list of
	// warning/research codes (see WarningNames/ResearchNames) to silence
	// for that individual. The special key "all" silences those codes
	// for every individual.
	IgnoreWarnings map[string][]int
	IgnoreResearch map[string][]int
	// ResearchEntries holds the full research-file entries (name,
	// place, and any extra free-form key=value fields), keyed by
	// FamilySearch id, as loaded by LoadIgnoreFile. Used eg. by
	// Indi.Summary to display per-individual research notes.
	ResearchEntries map[string]*IgnoreFileEntry
	// DisableWarnings/DisableResearch, when true, turn off warnings/
	// research reporting altogether (Calculator.Warnings/Research
	// return no items), regardless of IgnoreWarnings/IgnoreResearch.
	DisableWarnings bool
	DisableResearch bool
	// DefaultIndividuals lists FamilySearch ids (or GEDCOM xrefs) to
	// select automatically when the command line has no "select"
	// operation at all, so common commands (eg. "arbaso -c FILE.json
	// summary") don't need to repeat "select:ID" every time.
	DefaultIndividuals []string
	// Aliases maps a short, memorable name (eg. "CarlosII") to the
	// FamilySearch id/GEDCOM xref it stands for, so "select:=NAME" can
	// be used instead of having to remember/type the raw id. See
	// ResolveAlias and the "aliases" CLI operation (which lists these).
	Aliases map[string]string
}

// ResolveAlias looks up name in c.Aliases, returning the id it stands
// for and true if found. A nil Calculator (or one with no Aliases
// configured) always reports not found, rather than panicking.
func (c *Calculator) ResolveAlias(name string) (id string, ok bool) {
	if c == nil || c.Aliases == nil {
		return "", false
	}
	id, ok = c.Aliases[name]
	return
}

func (c *Calculator) LoadFile(filename string) (err error) {
	var data []byte
	data, err = os.ReadFile(filename)
	if err != nil { return }
	err = json.Unmarshal(StripJSONComments(data), c)
	return
}

const defaultMaxLifespan = 100

func expectedYears(birth, death int) (b int, d int) {
	b, d = birth, death
	if b <= 0 && d > 0 {
		b = d - defaultMaxLifespan
	}
	if b > 0 && d <= 0 {
		d = b + defaultMaxLifespan
	}
	if b <= 0 && d <= 0 {
		b = 1000
		d = 2050
	}
	return
}

func (i *Indi) DeathEstimate() (year int) {
	birth, _ := DateIsYear(i.Birth().Date())
	death, _ := DateIsYear(i.Death().Date())
	_, year = expectedYears(birth, death)
	return
}

func (i *Indi) BirthEstimate() (year int) {
	birth, _ := DateIsYear(i.Birth().Date())
	death, _ := DateIsYear(i.Death().Date())
	year, _ = expectedYears(birth, death)
	return
}

// TraverseAncestors walks the ancestors of i (father, mother,
// grandparents, ...) up to depth generations, calling fn for each
// one found, along with the generation it belongs to (1 for parents,
// 2 for grandparents, ...). i itself is not passed to fn. Each
// ancestor is visited at most once, even if reachable through more
// than one lineage (eg. cousin marriages), to avoid duplicate work
// and duplicate warnings.
func (c *Calculator) TraverseAncestors(i *Indi, depth int, fn func(ancestor *Indi, generation int)) {
	visited := map[string]bool{}
	var walk func(cur *Indi, gen int)
	walk = func(cur *Indi, gen int) {
		if cur == nil || gen > depth {
			return
		}
		famcs, err := cur.Famc()
		if err != nil || len(famcs) == 0 {
			return
		}
		f := famcs[0]
		if h, e := f.Husband(); e == nil && h != nil && !visited[h.Val] {
			visited[h.Val] = true
			fn(h, gen)
			walk(h, gen+1)
		}
		if w, e := f.Wife(); e == nil && w != nil && !visited[w.Val] {
			visited[w.Val] = true
			fn(w, gen)
			walk(w, gen+1)
		}
	}
	walk(i, 1)
}
