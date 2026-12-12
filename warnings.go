package arbaso

import (
	"fmt"
	"strings"
)

// Warning codes, used as keys in Calculator.IgnoreWarnings so that
// specific warning types can be silenced per individual (by their
// FamilySearch ID), without hiding every warning about that person.
const (
	WarnDiedBeforeBirth       = 1  // death year is before birth year.
	WarnTooOldAtDeath         = 2  // lived longer than MaleLifespan/FemaleLifespan.
	WarnParentTooYoung        = 3  // parent was too young when the child was born.
	WarnParentTooOld          = 4  // parent was too old when the child was born.
	WarnParentDiedBeforeChild = 5  // parent had already died when the child was born.
	WarnChildOlderThanParent  = 6  // parent was born after the child.
	WarnMarriageBeforeBirth   = 7  // got married before being born.
	WarnMarriageTooYoung      = 8  // got married being too young.
	WarnSpouseAgeGap          = 9  // age gap between spouses too large.
	WarnTooManyChildren       = 10 // implausible number of children in one family.
	WarnWideChildbearingSpan  = 11 // too many years between a mother's first and last child.
	WarnMarriedAfterDeath     = 12 // marriage date is after a spouse's death.
	WarnSiblingsTooClose      = 13 // two siblings with full (day/month) dates born less than minSiblingGapYears apart.
	WarnUnsubstantiatedSpouse = 14 // spouse has no children, no marriage date and no source.
)

// Note on WarnSiblingsTooClose and duplicate individuals: GEDCOM
// files sometimes contain the same person recorded twice (eg. after a
// bad merge, or independently entered by two researchers under
// slightly different name spellings). One might expect
// WarnSiblingsTooClose to also compare the siblings' names to flag
// such duplicates specifically. It deliberately doesn't: siblings
// always share surnames by definition, so surname overlap is no
// evidence at all, and reliably comparing given names (spelling
// drift, Basque/Spanish name variants, word order, diacritics, ...)
// needs more than a simple heuristic to avoid false positives/
// negatives. So this warning only ever signals "same exact
// day/month/year birth date within one family", and leaves it to the
// researcher to decide, by hand, whether that's a true duplicate, a
// data error, or (rarely) real twins.

// maxChildrenPerFamily is the number of CHIL entries in a single family
// above which WarnTooManyChildren is raised.
const maxChildrenPerFamily = 15

// maxChildbearingSpan is the number of years between a mother's first and
// last child above which WarnWideChildbearingSpan is raised.
const maxChildbearingSpan = 25

// maxSpouseAgeGap is the number of years of age difference between
// spouses above which WarnSpouseAgeGap is raised, used unless
// Calculator.SpouseAgeGap overrides it.
const maxSpouseAgeGap = 25

// minSiblingGapYears is the minimum number of years expected between
// two siblings' birth years below which WarnSiblingsTooClose is
// raised. Only compared when both birth dates carry full (day/month)
// precision (see hasFullDate), since year-only GEDCOM dates can't
// tell a real twin pair or an 8-month gap from a data entry mistake.
const minSiblingGapYears = 1

// WarningNames maps each warning code to a short human-readable name,
// in code order. Used by `arbaso help` to list them.
var WarningNames = map[int]string{
	WarnDiedBeforeBirth:       "died before birth",
	WarnTooOldAtDeath:         "too old at death",
	WarnParentTooYoung:        "parent too young",
	WarnParentTooOld:          "parent too old",
	WarnParentDiedBeforeChild: "parent died before child",
	WarnChildOlderThanParent:  "child older than parent",
	WarnMarriageBeforeBirth:   "married before birth",
	WarnMarriageTooYoung:      "married too young",
	WarnSpouseAgeGap:          "large spouse age gap",
	WarnTooManyChildren:       "too many children",
	WarnWideChildbearingSpan:  "wide childbearing span",
	WarnMarriedAfterDeath:     "married after death",
	WarnSiblingsTooClose:      "siblings too close",
	WarnUnsubstantiatedSpouse: "unsubstantiated spouse",
}

// Warning reports a data inconsistency found on an individual.
type Warning struct {
	Indi    *Indi
	Code    int
	Message string
}

func (w Warning) String() string {
	short := ""
	if w.Indi != nil {
		short = w.Indi.Short("")
	}
	return fmt.Sprintf("W[%d] %s: %s", w.Code, short, w.Message)
}

const ignoreAllKey = "all"

// gedcomMonths is the set of standard GEDCOM month abbreviations,
// whose presence in a date string is what actually signals day/month
// precision (as opposed to a bare year, an approximation like "ABT
// 1850", or a year range like "BET 1518 AND 1522", none of which say
// anything about the exact day a person was born).
var gedcomMonths = map[string]bool{
	"JAN": true, "FEB": true, "MAR": true, "APR": true,
	"MAY": true, "JUN": true, "JUL": true, "AUG": true,
	"SEP": true, "OCT": true, "NOV": true, "DEC": true,
}

// hasFullDate reports whether date carries day/month precision (eg.
// "12 JUN 1850"), as opposed to just a bare/approximate/ranged year
// (eg. "1850", "ABT 1850", "BET 1518 AND 1522"), so that same-year
// checks (like WarnSiblingsTooClose) aren't fooled into flagging
// siblings that only happen to share an imprecise year.
func hasFullDate(date string) bool {
	for _, w := range strings.Fields(date) {
		if gedcomMonths[strings.ToUpper(w)] {
			return true
		}
	}
	return false
}

// codesContain reports whether code is present in codes.
func codesContain(codes []int, code int) bool {
	for _, cc := range codes {
		if cc == code {
			return true
		}
	}
	return false
}

// isIgnored tells whether warning code should be silenced for i,
// according to c.IgnoreWarnings (a map of FamilySearch ID to the list
// of warning codes to ignore for that person, plus the special "all"
// key to ignore a code for every individual).
func (c *Calculator) isIgnored(i *Indi, code int) bool {
	if i == nil {
		return true
	}
	if codesContain(c.IgnoreWarnings[ignoreAllKey], code) {
		return true
	}
	id := i.FSID()
	if id == "" {
		return false
	}
	return codesContain(c.IgnoreWarnings[id], code)
}

func (c *Calculator) warn(warnings []Warning, i *Indi, code int, message string) []Warning {
	if c.isIgnored(i, code) {
		return warnings
	}
	return append(warnings, Warning{i, code, message})
}

// spouseAgeGap returns the max allowed age gap between spouses before
// WarnSpouseAgeGap is raised, using Calculator.SpouseAgeGap if set.
func (c *Calculator) spouseAgeGap() int {
	if c.SpouseAgeGap > 0 {
		return c.SpouseAgeGap
	}
	return maxSpouseAgeGap
}

func (c *Calculator) maxLifespan(i *Indi) int {
	switch i.Sex() {
	case "M":
		if c.MaleLifespan > 0 {
			return c.MaleLifespan
		}
	case "F":
		if c.FemaleLifespan > 0 {
			return c.FemaleLifespan
		}
	}
	return defaultMaxLifespan
}

// checkFam runs marriage-related checks on f, attributing warnings to
// husband and/or wife as appropriate.
func (c *Calculator) checkFam(f *Fam) (warnings []Warning) {
	husb, _ := f.Husband()
	wife, _ := f.Wife()

	children, _ := f.Children()
	if n := len(children); n > maxChildrenPerFamily {
		attrib := husb
		if attrib == nil {
			attrib = wife
		}
		warnings = c.warn(warnings, attrib, WarnTooManyChildren, fmt.Sprintf(
			"family has %d children, more than the %d expected", n, maxChildrenPerFamily))
	}

	if wife != nil && len(children) > 1 {
		first, last := 0, 0
		hasAny := false
		for _, child := range children {
			y, ok := DateIsYear(child.Birth().Date())
			if !ok {
				continue
			}
			if !hasAny {
				first, last, hasAny = y, y, true
				continue
			}
			if y < first {
				first = y
			}
			if y > last {
				last = y
			}
		}
		if hasAny {
			if span := last - first; span > maxChildbearingSpan {
				warnings = c.warn(warnings, wife, WarnWideChildbearingSpan, fmt.Sprintf(
					"had children spanning %d years (%d to %d)", span, first, last))
			}
		}
	}

	if len(children) > 1 {
		attrib := wife
		if attrib == nil {
			attrib = husb
		}
		type born struct {
			indi *Indi
			year int
		}
		var byYear []born
		for _, child := range children {
			if y, ok := DateIsYear(child.Birth().Date()); ok && hasFullDate(child.Birth().Date()) {
				byYear = append(byYear, born{child, y})
			}
		}
		for i := 0; i < len(byYear); i++ {
			for j := i + 1; j < len(byYear); j++ {
				gap := byYear[i].year - byYear[j].year
				if gap < 0 {
					gap = -gap
				}
				if gap < minSiblingGapYears {
					warnings = c.warn(warnings, attrib, WarnSiblingsTooClose, fmt.Sprintf(
						"siblings %s and %s both born %d",
						byYear[i].indi.FullName(), byYear[j].indi.FullName(), byYear[i].year))
				}
			}
		}
	}

	if husb != nil && wife != nil && len(children) == 0 && f.Marriage().Date() == "" && f.SourceCount() == 0 {
		warnings = c.warn(warnings, husb, WarnUnsubstantiatedSpouse, fmt.Sprintf(
			"couple %s and %s has no children, no marriage date and no source",
			husb.FullName(), wife.FullName()))
	}

	mYear, hasM := DateIsYear(f.Marriage().Date())
	if !hasM {
		return
	}

	hBirth, hOk := 0, false
	hDeath, hDeathOk := 0, false
	if husb != nil {
		hBirth, hOk = DateIsYear(husb.Birth().Date())
		hDeath, hDeathOk = DateIsYear(husb.Death().Date())
	}
	wBirth, wOk := 0, false
	wDeath, wDeathOk := 0, false
	if wife != nil {
		wBirth, wOk = DateIsYear(wife.Birth().Date())
		wDeath, wDeathOk = DateIsYear(wife.Death().Date())
	}

	if hOk {
		if mYear < hBirth {
			warnings = c.warn(warnings, husb, WarnMarriageBeforeBirth, fmt.Sprintf(
				"married (%d) before being born (%d)", mYear, hBirth))
		} else if age := mYear - hBirth; age < 14 {
			warnings = c.warn(warnings, husb, WarnMarriageTooYoung, fmt.Sprintf(
				"was only %d years old when getting married", age))
		}
	}
	if wOk {
		if mYear < wBirth {
			warnings = c.warn(warnings, wife, WarnMarriageBeforeBirth, fmt.Sprintf(
				"married (%d) before being born (%d)", mYear, wBirth))
		} else if age := mYear - wBirth; age < 14 {
			warnings = c.warn(warnings, wife, WarnMarriageTooYoung, fmt.Sprintf(
				"was only %d years old when getting married", age))
		}
	}
	if hDeathOk && mYear > hDeath {
		warnings = c.warn(warnings, husb, WarnMarriedAfterDeath, fmt.Sprintf(
			"married (%d) after having died (%d)", mYear, hDeath))
	}
	if wDeathOk && mYear > wDeath {
		warnings = c.warn(warnings, wife, WarnMarriedAfterDeath, fmt.Sprintf(
			"married (%d) after having died (%d)", mYear, wDeath))
	}
	if hOk && wOk {
		gap := hBirth - wBirth
		if gap < 0 {
			gap = -gap
		}
		if max := c.spouseAgeGap(); gap > max {
			warnings = c.warn(warnings, husb, WarnSpouseAgeGap, fmt.Sprintf(
				"has a %d year age gap with spouse %s", gap, wife.FullName()))
		}
	}

	return
}

// checkIndi runs all the individual checks on i, returning any
// warnings found. Each warning can be individually silenced through
// c.IgnoreWarnings.
func (c *Calculator) checkIndi(i *Indi) (warnings []Warning) {
	if i == nil {
		return
	}

	birthYear, hasBirth := DateIsYear(i.Birth().Date())
	deathYear, hasDeath := DateIsYear(i.Death().Date())

	if hasBirth && hasDeath {
		if deathYear < birthYear {
			warnings = c.warn(warnings, i, WarnDiedBeforeBirth, fmt.Sprintf(
				"died (%d) before being born (%d)", deathYear, birthYear))
		} else {
			age := deathYear - birthYear
			max := c.maxLifespan(i)
			if age > max {
				warnings = c.warn(warnings, i, WarnTooOldAtDeath, fmt.Sprintf(
					"lived %d years, more than the %d expected", age, max))
			}
		}
	}

	famss, err := i.Fams()
	if err == nil {
		for _, f := range famss {
			warnings = append(warnings, c.checkFam(f)...)
		}
	}

	famcs, err := i.Famc()
	if err != nil {
		return
	}

	for _, f := range famcs {
		husb, _ := f.Husband()
		wife, _ := f.Wife()

		checkParentAge := func(parent *Indi, label string, minAge, maxAge int) {
			if parent == nil || !hasBirth {
				return
			}
			pBirth, ok := DateIsYear(parent.Birth().Date())
			if !ok {
				return
			}
			age := birthYear - pBirth
			switch {
			case age < 0:
				warnings = c.warn(warnings, parent, WarnChildOlderThanParent, fmt.Sprintf(
					"(%s) was born (%d) after %s (%d)", label, pBirth, i.FullName(), birthYear))
			case age < minAge:
				warnings = c.warn(warnings, parent, WarnParentTooYoung, fmt.Sprintf(
					"was only %d years old (%s) when %s was born", age, label, i.FullName()))
			case age > maxAge:
				warnings = c.warn(warnings, parent, WarnParentTooOld, fmt.Sprintf(
					"was %d years old (%s) when %s was born", age, label, i.FullName()))
			}
		}
		checkParentAge(husb, "father", 13, 80)
		checkParentAge(wife, "mother", 13, 50)

		checkDeadParent := func(parent *Indi, label string) {
			if parent == nil || !hasBirth {
				return
			}
			pDeath, ok := DateIsYear(parent.Death().Date())
			if !ok {
				return
			}
			if birthYear > pDeath+1 {
				warnings = c.warn(warnings, parent, WarnParentDiedBeforeChild, fmt.Sprintf(
					"%s died (%d) before %s was born (%d)", label, pDeath, i.FullName(), birthYear))
			}
		}
		checkDeadParent(husb, "father")
		checkDeadParent(wife, "mother")
	}

	return
}

// Warnings returns the warnings found on i and on all its ancestors
// up to depth generations, along with the number of ancestors (not
// counting i itself) that were analyzed. Duplicate warnings (eg. a
// marriage checked from both the husband's and the wife's side) are
// removed.
func (c *Calculator) Warnings(i *Indi, depth int) (warnings []Warning, analyzed int) {
	if c.DisableWarnings {
		return
	}
	warnings = append(warnings, c.checkIndi(i)...)
	c.TraverseAncestors(i, depth, func(a *Indi, generation int) {
		analyzed++
		warnings = append(warnings, c.checkIndi(a)...)
	})
	warnings = dedupWarnings(warnings)
	return
}

func dedupWarnings(warnings []Warning) (out []Warning) {
	seen := map[string]bool{}
	for _, w := range warnings {
		val := ""
		if w.Indi != nil {
			val = w.Indi.Val
		}
		key := fmt.Sprintf("%s|%d|%s", val, w.Code, w.Message)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, w)
	}
	return
}
