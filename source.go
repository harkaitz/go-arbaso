package arbaso

import (
	"fmt"
	"strings"
)

// Source resolves a "0 @S..@ SOUR" cross-reference (eg. "@S12@") to its
// record.
func (gedcom *Gedcom) Source(id string) (r *Record, err error) {
	if !strings.HasPrefix(id, "@S") {
		err = fmt.Errorf("invalid source id: %q", id)
		return
	}
	n, e := gedcomXrefNum(id, 0)
	if e != nil {
		err = e
		return
	}
	rec, ok := gedcom.Sources[n]
	if !ok {
		err = fmt.Errorf("source not found: %q", id)
		return
	}
	r = &rec
	return
}

// SourceInfo holds the details of a single source citation resolved
// from a "SOUR" reference: Title/Citation/Url come from the resolved
// source record's own TITL/AUTH/PUBL fields (see fsPrintSource, which
// is what writes them into the GEDCOM in the first place when a tree
// is downloaded via FamilySearch - AUTH/PUBL are repurposed there to
// carry the citation text and a clickable URL respectively, since
// plain GEDCOM has no dedicated fields for either on a SOUR record).
// Fid is the record's own REFN (eg. the FamilySearch source
// description id), when present. Xref is the raw "@S..@" reference
// as cited on the individual/family, which is always set (even when
// the source record itself couldn't be resolved, in which case every
// other field is left empty) so callers always have at least
// something to display/key off of.
type SourceInfo struct {
	Xref     string
	Title    string
	Citation string
	Url      string
	Fid      string
}

// sourceInfos walks the "SOUR" references attached to rec's children
// (level 1, eg. "1 SOUR @S1@") and resolves each to a SourceInfo.
func sourceInfos(g *Gedcom, children []Record) (infos []SourceInfo) {
	if g == nil {
		return
	}
	for _, c := range children {
		if c.Key != "SOUR" {
			continue
		}
		info := SourceInfo{Xref: c.Val}
		if src, err := g.Source(c.Val); err == nil && src != nil {
			for _, sc := range src.C {
				switch sc.Key {
				case "TITL":
					info.Title = sc.Val
				case "AUTH":
					info.Citation = sc.Val
				case "PUBL":
					info.Url = sc.Val
				case "REFN":
					info.Fid = sc.Val
				}
			}
		}
		infos = append(infos, info)
	}
	return
}

// Title returns s.Title, falling back to the raw xref when the source
// record has no title (or couldn't be resolved at all).
func (s SourceInfo) String() string {
	if s.Title != "" {
		return s.Title
	}
	return s.Xref
}

// sourceTitles walks the "SOUR" references attached to rec's children
// (level 1, eg. "1 SOUR @S1@") and returns the TITL found on each
// resolved source record, falling back to the raw xref when a source
// has no title (or cannot be resolved).
func sourceTitles(g *Gedcom, children []Record) (titles []string) {
	for _, info := range sourceInfos(g, children) {
		titles = append(titles, info.String())
	}
	return
}

func sourceCount(children []Record) (n int) {
	for _, c := range children {
		if c.Key == "SOUR" {
			n++
		}
	}
	return
}

// SourceTitles returns the titles of the sources cited directly on i.
func (i *Indi) SourceTitles() []string {
	return sourceTitles(i.g, i.C)
}

// SourceCount returns the number of sources cited directly on i.
func (i *Indi) SourceCount() int {
	return sourceCount(i.C)
}

// Sources returns the full details (title, citation, URL, ...) of the
// sources cited directly on i. See SourceTitles for titles only.
func (i *Indi) Sources() []SourceInfo {
	return sourceInfos(i.g, i.C)
}

// SourceTitles returns the titles of the sources cited directly on f.
func (f *Fam) SourceTitles() []string {
	return sourceTitles(f.g, f.C)
}

// SourceCount returns the number of sources cited directly on f.
func (f *Fam) SourceCount() int {
	return sourceCount(f.C)
}

// Sources returns the full details (title, citation, URL, ...) of the
// sources cited directly on f. See SourceTitles for titles only.
func (f *Fam) Sources() []SourceInfo {
	return sourceInfos(f.g, f.C)
}
