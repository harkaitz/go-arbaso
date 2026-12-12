package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/harkaitz/go-arbaso"
)

// auditHelpExtra documents the "audit" operation.
const auditHelpExtra string = `
"audit" reports, for the current selection (or - if nothing was
selected via "select:" - the whole GEDCOM file), how complete the data
is across several independent checks ("kinds"):

    portraits : has a portrait (OBJE/FILE) attached?
    fsid      : has a FamilySearch id (_FSFTID)?
    sources   : has at least one cited source (own or via a marriage)?
    notes     : were FamilySearch notes ever checked, and were any found?
    marriages : for every family in scope, is there a marriage date?
    dates     : has a birth date? a death date?
    places    : has a birth place? a death place?

Arguments (";"-separated sub-lists, since the whole thing is itself a
comma-separated key=val list):

    kinds=LIST    : ";"-separated subset of the kinds above [all of them].
    list=KIND     : instead of (or in addition to, with v=true) the
                    summary, print the individuals/families failing
                    that one check, one per line as "id  name".
    list=portraitfiles : special case: instead of gaps, print the
                    absolute portrait file path of every individual in
                    scope that DOES have one, one per line, with no
                    other text - meant to be piped into a script that
                    copies just the needed portraits somewhere else,
                    eg.:
                      arbaso -i tree.ged audit:list=portraitfiles \
                        | xargs -I{} cp {} examples/photos/
    v=BOOL        : also print the gap list for every kind in "kinds=",
                    not just the one named by "list=" (ignored for
                    list=portraitfiles).
    depth=N       : how many recent years count as "still alive" when
                    deciding whether a missing death date is worth
                    flagging under "dates" [none: death dates are
                    reported for everyone, living or not, since arbaso
                    has no reliable way to guess that on its own].
`

var auditKindNames = []string{"portraits", "fsid", "sources", "notes", "marriages", "dates", "places"}

func isAuditKind(k string) bool {
	for _, a := range auditKindNames {
		if a == k {
			return true
		}
	}
	return false
}

// auditGap is one individual/family failing a given check, formatted
// for the "list=KIND" gap listing.
type auditGap struct {
	id   string
	name string
}

func (g auditGap) String() string {
	if g.id == "" {
		return g.name
	}
	return fmt.Sprintf("%-14s %s", g.id, g.name)
}

func famShort(f *arbaso.Fam) string {
	h, _ := f.Husband()
	w, _ := f.Wife()
	hn, wn := "?", "?"
	if h != nil {
		hn = h.FullName()
	}
	if w != nil {
		wn = w.FullName()
	}
	return fmt.Sprintf("%s & %s", hn, wn)
}

func famIndiID(f *arbaso.Fam) string {
	h, _ := f.Husband()
	if h != nil {
		if fsid := h.FSID(); fsid != "" {
			return fsid
		}
	}
	w, _ := f.Wife()
	if w != nil {
		if fsid := w.FSID(); fsid != "" {
			return fsid
		}
	}
	return ""
}

func indiID(i *arbaso.Indi) string {
	if fsid := i.FSID(); fsid != "" {
		return fsid
	}
	return ""
}

// indiHasNoteInfo inspects an individual/family's own GEDCOM children for
// the "NOTE"/"_NONOTES" markers written by FamilySearch.AddNotes (see
// familysearch.go), returning whether notes were ever checked for this
// record and, if so, whether any were actually found.
func indiHasNoteInfo(children []arbaso.Record) (checked, hasNotes bool) {
	for _, c := range children {
		switch c.Key {
		case "NOTE":
			hasNotes = true
			checked = true
		case "_NONOTES":
			checked = true
		}
	}
	return
}

// runAudit implements the "audit" operation: see auditHelpExtra.
func runAudit(gedcom *arbaso.Gedcom, list []*arbaso.Indi, cargs []string) (err error) {
	kindsArg := strings.Join(auditKindNames, ";")
	var listKind string
	var verbose bool

	for _, c := range cargs {
		if c == "" {
			continue
		}
		key, val, hasKey := strings.Cut(c, "=")
		if !hasKey {
			err = fmt.Errorf("audit: expected key=val, got: %q", c)
			return
		}
		switch key {
		case "kinds":
			kindsArg = val
		case "list":
			listKind = val
		case "v":
			verbose, err = strconv.ParseBool(val)
		case "depth":
			// Reserved, see auditHelpExtra; not used yet.
		default:
			err = fmt.Errorf("audit: unknown key: %q", key)
		}
		if err != nil {
			return
		}
	}

	var kinds []string
	for _, k := range strings.Split(kindsArg, ";") {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !isAuditKind(k) {
			err = fmt.Errorf("audit: unknown kind: %q (valid: %s)", k, strings.Join(auditKindNames, ", "))
			return
		}
		kinds = append(kinds, k)
	}

	if listKind != "" && listKind != "portraitfiles" && !isAuditKind(listKind) {
		err = fmt.Errorf("audit: unknown list=%q (valid: %s, portraitfiles)", listKind, strings.Join(auditKindNames, ", "))
		return
	}

	// Scope: whatever was select:ed, or the whole tree if nothing was.
	indis := list
	if len(indis) == 0 {
		indis = gedcom.AllIndis()
	}

	// list=portraitfiles is a special raw mode: no summary, no other
	// kinds, just the paths of portraits that exist, for scripting.
	if listKind == "portraitfiles" {
		for _, indi := range indis {
			if p := indi.PhotoFile(); p != "" {
				fmt.Println(p)
			}
		}
		return
	}

	// Families in scope: every FAMS of every individual in scope,
	// deduped by xref, if the selection was scoped; the whole tree's
	// families otherwise.
	var fams []*arbaso.Fam
	if len(list) == 0 {
		fams = gedcom.AllFams()
	} else {
		seen := map[string]bool{}
		for _, indi := range indis {
			ifams, _ := indi.Fams()
			for _, f := range ifams {
				if !seen[f.Val] {
					seen[f.Val] = true
					fams = append(fams, f)
				}
			}
		}
	}

	type kindResult struct {
		kind         string
		known, total int
		gaps         []auditGap
		// extra is set for the two-part kinds ("dates", "places"): if
		// non-empty, it's printed instead of a single known/total line.
		extra string
	}
	var results []kindResult

	for _, kind := range kinds {
		switch kind {
		case "portraits":
			r := kindResult{kind: kind, total: len(indis)}
			for _, indi := range indis {
				if indi.PhotoFile() != "" {
					r.known++
				} else {
					r.gaps = append(r.gaps, auditGap{indiID(indi), indi.Short("")})
				}
			}
			results = append(results, r)
		case "fsid":
			r := kindResult{kind: kind, total: len(indis)}
			for _, indi := range indis {
				if indi.FSID() != "" {
					r.known++
				} else {
					r.gaps = append(r.gaps, auditGap{"", indi.Short("")})
				}
			}
			results = append(results, r)
		case "sources":
			r := kindResult{kind: kind, total: len(indis)}
			for _, indi := range indis {
				if indi.SourceCount() > 0 {
					r.known++
				} else {
					r.gaps = append(r.gaps, auditGap{indiID(indi), indi.Short("")})
				}
			}
			results = append(results, r)
		case "notes":
			r := kindResult{kind: kind, total: len(indis)}
			var checkedCount, foundCount int
			for _, indi := range indis {
				checked, found := indiHasNoteInfo(indi.C)
				if checked {
					checkedCount++
				}
				if found {
					foundCount++
				} else {
					r.gaps = append(r.gaps, auditGap{indiID(indi), indi.Short("")})
				}
			}
			r.known = foundCount
			r.extra = fmt.Sprintf("(checked: %d/%d)", checkedCount, len(indis))
			results = append(results, r)
		case "marriages":
			r := kindResult{kind: kind, total: len(fams)}
			for _, f := range fams {
				if f.Marriage().Date() != "" {
					r.known++
				} else {
					r.gaps = append(r.gaps, auditGap{famIndiID(f), famShort(f)})
				}
			}
			results = append(results, r)
		case "dates":
			var birthKnown, deathKnown int
			var birthGaps, deathGaps []auditGap
			for _, indi := range indis {
				if indi.Birth().Date() != "" {
					birthKnown++
				} else {
					birthGaps = append(birthGaps, auditGap{indiID(indi), indi.Short("")})
				}
				if indi.Death().Date() != "" {
					deathKnown++
				} else {
					deathGaps = append(deathGaps, auditGap{indiID(indi), indi.Short("")})
				}
			}
			results = append(results,
				kindResult{kind: "dates(birth)", known: birthKnown, total: len(indis), gaps: birthGaps},
				kindResult{kind: "dates(death)", known: deathKnown, total: len(indis), gaps: deathGaps},
			)
		case "places":
			var birthKnown, deathKnown int
			var birthGaps, deathGaps []auditGap
			for _, indi := range indis {
				if indi.Birth().Place() != "" {
					birthKnown++
				} else {
					birthGaps = append(birthGaps, auditGap{indiID(indi), indi.Short("")})
				}
				if indi.Death().Place() != "" {
					deathKnown++
				} else {
					deathGaps = append(deathGaps, auditGap{indiID(indi), indi.Short("")})
				}
			}
			results = append(results,
				kindResult{kind: "places(birth)", known: birthKnown, total: len(indis), gaps: birthGaps},
				kindResult{kind: "places(death)", known: deathKnown, total: len(indis), gaps: deathGaps},
			)
		}
	}

	fmt.Printf("Audit of %d individuals / %d families:\n", len(indis), len(fams))
	for _, r := range results {
		pct := 0.0
		if r.total > 0 {
			pct = 100 * float64(r.known) / float64(r.total)
		}
		line := fmt.Sprintf("  %-14s: %5d/%-5d (%5.1f%%)", r.kind, r.known, r.total, pct)
		if r.extra != "" {
			line += " " + r.extra
		}
		fmt.Println(line)
	}

	printGaps := func(r kindResult) {
		if len(r.gaps) == 0 {
			return
		}
		fmt.Printf("  Missing %s:\n", r.kind)
		for _, g := range r.gaps {
			fmt.Printf("    %s\n", g.String())
		}
	}

	if listKind != "" {
		base := listKind
		for _, r := range results {
			if r.kind == base || strings.HasPrefix(r.kind, base+"(") {
				printGaps(r)
			}
		}
	} else if verbose {
		for _, r := range results {
			printGaps(r)
		}
	}
	return
}
