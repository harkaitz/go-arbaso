package arbaso

import (
	"fmt"
	"time"
)

// Research codes, used as keys in Calculator.IgnoreResearch so that
// specific research-pending types can be silenced per individual (by
// their FamilySearch ID), the same way warning codes work.
const (
	ResearchMissingParents    = 1 // no FAMC (parents' family) found.
	ResearchNoSources         = 2 // no SOUR citation anywhere on the record.
	ResearchMissingBirth      = 3 // no usable birth date.
	ResearchMissingDeath      = 4 // no death date, even though surely deceased by now.
	ResearchMissingFSID       = 5 // no FamilySearch ID (_FSFTID) linked.
	ResearchMissingMarriage   = 6 // has a spouse family (FAMS) but no marriage date.
	ResearchMissingBirthPlace = 7 // has a birth year but no birth place.
	ResearchOneParentMissing  = 8 // FAMC known but only one of HUSB/WIFE is set.
	ResearchNoSiblings        = 9 // FAMC known but i is the only child in it.
	ResearchMissingScore      = 10 // no "is=" certainty score set in the research file.
)

// ResearchNames maps each research code to a short human-readable name,
// in code order. Used by `arbaso help` to list them.
var ResearchNames = map[int]string{
	ResearchMissingParents:    "missing parents",
	ResearchNoSources:         "no sources",
	ResearchMissingBirth:      "missing birth date",
	ResearchMissingDeath:      "missing death date",
	ResearchMissingFSID:       "missing FamilySearch ID",
	ResearchMissingMarriage:   "missing marriage date",
	ResearchMissingBirthPlace: "missing birth place",
	ResearchOneParentMissing:  "only one parent known",
	ResearchNoSiblings:        "no siblings",
	ResearchMissingScore:      "not yet scored (is=)",
}

// Research reports a pending research task on an individual.
type Research struct {
	Indi    *Indi
	Code    int
	Message string
}

func (r Research) String() string {
	// ResearchMissingMarriage messages already name both spouses, so
	// skip the usual "indi: " prefix to avoid repeating the name.
	if r.Code == ResearchMissingMarriage {
		return fmt.Sprintf("R[%d] %s", r.Code, r.Message)
	}
	short := ""
	if r.Indi != nil {
		short = r.Indi.Short("")
	}
	return fmt.Sprintf("R[%d] %s: %s", r.Code, short, r.Message)
}

// isResearchIgnored tells whether research code should be silenced
// for i, according to c.IgnoreResearch (a map of FamilySearch ID to
// the list of research codes to ignore for that person, plus the
// special "all" key to ignore a code for every individual).
func (c *Calculator) isResearchIgnored(i *Indi, code int) bool {
	if i == nil {
		return true
	}
	if codesContain(c.IgnoreResearch[ignoreAllKey], code) {
		return true
	}
	id := i.FSID()
	if id == "" {
		return false
	}
	return codesContain(c.IgnoreResearch[id], code)
}

func (c *Calculator) research(items []Research, i *Indi, code int, message string) []Research {
	if c.isResearchIgnored(i, code) {
		return items
	}
	return append(items, Research{i, code, message})
}

func (i *Indi) hasSource() bool {
	for _, c := range i.C {
		if c.Key == "SOUR" {
			return true
		}
		for _, c2 := range c.C {
			if c2.Key == "SOUR" {
				return true
			}
		}
	}
	return false
}

// checkIndiResearch runs all the research checks on i, returning the
// pending tasks found.
func (c *Calculator) checkIndiResearch(i *Indi) (items []Research) {
	if i == nil {
		return
	}

	famcs, err := i.Famc()
	if err != nil || len(famcs) == 0 {
		items = c.research(items, i, ResearchMissingParents, "missing parents")
	}

	if !i.hasSource() {
		items = c.research(items, i, ResearchNoSources, "no sources")
	}

	if i.FSID() == "" {
		items = c.research(items, i, ResearchMissingFSID, "missing FamilySearch ID")
	} else if e := c.ResearchEntries[i.FSID()]; e == nil || e.Score < 0 {
		items = c.research(items, i, ResearchMissingScore, "not yet scored (is=) in the research file")
	}

	birthYear, hasBirth := DateIsYear(i.Birth().Date())
	_, hasDeath := DateIsYear(i.Death().Date())

	if !hasBirth {
		items = c.research(items, i, ResearchMissingBirth, "missing birth date")
	}

	if !hasDeath && hasBirth {
		max := c.maxLifespan(i)
		if birthYear+max < time.Now().Year() {
			items = c.research(items, i, ResearchMissingDeath, "missing death date, even though surely deceased")
		}
	}

	if hasBirth && i.Birth().Place() == "" {
		items = c.research(items, i, ResearchMissingBirthPlace, "missing birth place")
	}

	famss, err := i.Fams()
	if err == nil {
		for _, f := range famss {
			if f.Marriage().Date() == "" {
				husb, _ := f.Husband()
				wife, _ := f.Wife()
				spouse := husb
				if spouse == nil || indiEqual(spouse, i) {
					spouse = wife
				}
				msg := fmt.Sprintf("missing marriage date for %s", i.Short(""))
				if spouse != nil {
					a, b := i.Short(""), spouse.Short("")
					if b < a {
						a, b = b, a
					}
					msg = fmt.Sprintf("missing marriage date between %s and %s", a, b)
				}
				items = c.research(items, i, ResearchMissingMarriage, msg)
				break
			}
		}
	}

	for _, f := range famcs {
		husb, _ := f.Husband()
		wife, _ := f.Wife()
		if (husb == nil) != (wife == nil) {
			items = c.research(items, i, ResearchOneParentMissing, "only one parent known")
			break
		}
	}

	for _, f := range famcs {
		children, err := f.Children()
		if err == nil && len(children) <= 1 {
			items = c.research(items, i, ResearchNoSiblings, "no siblings")
			break
		}
	}

	return
}

// Research returns the pending research tasks found on i and on all
// its ancestors up to depth generations, along with the number of
// ancestors (not counting i itself) that were analyzed.
func (c *Calculator) Research(i *Indi, depth int) (items []Research, analyzed int) {
	if c.DisableResearch {
		return
	}
	items = append(items, c.checkIndiResearch(i)...)
	c.TraverseAncestors(i, depth, func(a *Indi, generation int) {
		analyzed++
		items = append(items, c.checkIndiResearch(a)...)
	})
	items = dedupResearch(items)
	return
}

func dedupResearch(items []Research) (out []Research) {
	seen := map[string]bool{}
	for _, r := range items {
		val := ""
		// ResearchMissingMarriage messages already identify both
		// spouses (in a stable, sorted order), so the same family
		// would otherwise be reported once per spouse; drop the
		// individual from the key to collapse those duplicates.
		if r.Indi != nil && r.Code != ResearchMissingMarriage {
			val = r.Indi.Val
		}
		key := fmt.Sprintf("%s|%d|%s", val, r.Code, r.Message)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return
}
