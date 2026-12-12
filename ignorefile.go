package arbaso

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// IgnoreFileEntry represents one line of a research/ignore file: a
// FamilySearch id with the warning/research codes to silence for that
// individual, plus the name/place shown alongside it for readability
// when editing the file by hand. Besides the well-known "w"/"r"/
// "is"/"ps" fields, arbitrary "key=value" fields are accepted and
// kept in Extra, so the file can grow free-form notes (eg. "next=ask
// aunt about this") that show up on "summary".
type IgnoreFileEntry struct {
	FSID       string
	Name       string
	Place      string
	NoWarning  []int
	NoResearch []int
	// Score is the individual's own certainty score ("is=" field):
	// how confident the research is that this individual's own data
	// (identity, dates, place) is correct. -1 means not set.
	Score int
	// ParentsScore is the certainty score of this individual's
	// parentage ("ps=" field): how confident the research is that the
	// recorded father/mother are indeed the real parents. -1 means
	// not set.
	ParentsScore int
	Extra        map[string]string
	// ExtraOrder preserves the order keys were first seen in, so
	// WriteIgnoreFile/summary output is stable instead of jumping
	// around on every run (map iteration is unordered).
	ExtraOrder []string
}

// newIgnoreFileEntry returns an entry with Score/ParentsScore marked
// as unset (-1), ready to be filled in by ParseIgnoreFile or by hand.
func newIgnoreFileEntry(fsid string) *IgnoreFileEntry {
	return &IgnoreFileEntry{FSID: fsid, Score: -1, ParentsScore: -1}
}

func formatCodes(codes []int) string {
	parts := make([]string, len(codes))
	for n, c := range codes {
		parts[n] = strconv.Itoa(c)
	}
	return strings.Join(parts, ",")
}

func parseCodes(s string) (codes []int, err error) {
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var c int
		c, err = strconv.Atoi(p)
		if err != nil {
			err = fmt.Errorf("invalid code: %q", p)
			return
		}
		codes = append(codes, c)
	}
	return
}

// formatScore renders a Score/ParentsScore value, as the empty string
// when unset (negative).
func formatScore(score int) string {
	if score < 0 {
		return ""
	}
	return strconv.Itoa(score)
}

// parseScore parses a Score/ParentsScore field, treating the empty
// string as "unset" (-1).
func parseScore(s string) (score int, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return -1, nil
	}
	score, err = strconv.Atoi(s)
	if err != nil {
		err = fmt.Errorf("invalid score: %q", s)
	}
	return
}

// ParseIgnoreFile reads a research/ignore file as written by
// GenerateIgnoreFile
// ("CODE;NAME;PLACE;w=...;r=...;is=...;ps=...;KEY=VAL;..." lines),
// returning one entry per line keyed by FamilySearch id. Blank lines
// and lines starting with "#" are skipped. A missing file is not an
// error: an empty map is returned instead.
func ParseIgnoreFile(filename string) (entries map[string]*IgnoreFileEntry, err error) {
	entries = map[string]*IgnoreFileEntry{}
	f, e := os.Open(filename)
	if e != nil {
		if os.IsNotExist(e) {
			return entries, nil
		}
		err = e
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ";")
		if strings.TrimSpace(fields[0]) == "" {
			err = fmt.Errorf("%s:%d: missing code", filename, lineNum)
			return
		}
		ent := newIgnoreFileEntry(strings.TrimSpace(fields[0]))
		if len(fields) > 1 {
			ent.Name = strings.TrimSpace(fields[1])
		}
		if len(fields) > 2 {
			ent.Place = strings.TrimSpace(fields[2])
		}
		for _, fl := range fields[3:] {
			fl = strings.TrimSpace(fl)
			if fl == "" {
				continue
			}
			key, val, hasEq := strings.Cut(fl, "=")
			if !hasEq {
				err = fmt.Errorf("%s:%d: invalid field: %q", filename, lineNum, fl)
				return
			}
			key = strings.TrimSpace(key)
			switch key {
			case "w":
				ent.NoWarning, err = parseCodes(val)
			case "r":
				ent.NoResearch, err = parseCodes(val)
			case "is":
				ent.Score, err = parseScore(val)
			case "ps":
				ent.ParentsScore, err = parseScore(val)
			default:
				ent.setExtra(key, val)
			}
			if err != nil {
				return
			}
		}
		entries[ent.FSID] = ent
	}
	err = scanner.Err()
	return
}

// setExtra records a free-form "key=value" field, keeping track of
// first-seen order for stable output.
func (e *IgnoreFileEntry) setExtra(key, val string) {
	if e.Extra == nil {
		e.Extra = map[string]string{}
	}
	if _, ok := e.Extra[key]; !ok {
		e.ExtraOrder = append(e.ExtraOrder, key)
	}
	e.Extra[key] = val
}

// WriteIgnoreFile writes entries to filename, one per line sorted by
// FamilySearch id, in the
// "CODE;NAME;PLACE;w=...;r=...;is=...;ps=...;KEY=VAL;..." format
// understood by ParseIgnoreFile.
func WriteIgnoreFile(filename string, entries map[string]*IgnoreFileEntry) (err error) {
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	f, err := os.Create(filename)
	if err != nil {
		return
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, id := range ids {
		e := entries[id]
		fmt.Fprintf(w, "%s;%-50s;%-30s;w=%s;r=%s;is=%s;ps=%s",
			e.FSID, e.Name, e.Place, formatCodes(e.NoWarning), formatCodes(e.NoResearch),
			formatScore(e.Score), formatScore(e.ParentsScore))
		for _, key := range e.ExtraOrder {
			fmt.Fprintf(w, ";%s=%s", key, e.Extra[key])
		}
		fmt.Fprintln(w)
	}
	return w.Flush()
}

// LoadIgnoreFile reads filename (format as written by
// GenerateIgnoreFile) and merges its "w"/"r" codes into
// c.IgnoreWarnings/c.IgnoreResearch (per FamilySearch id, additively,
// same effect as listing them under the config file's
// "IgnoreWarnings"/"IgnoreResearch" sections). The full entries (name,
// place, and any extra free-form fields) are kept in
// c.ResearchEntries, keyed by FamilySearch id, so eg. "summary" can
// display them. A missing file is not an error.
func (c *Calculator) LoadIgnoreFile(filename string) (err error) {
	entries, err := ParseIgnoreFile(filename)
	if err != nil || len(entries) == 0 {
		return
	}
	if c.IgnoreWarnings == nil {
		c.IgnoreWarnings = map[string][]int{}
	}
	if c.IgnoreResearch == nil {
		c.IgnoreResearch = map[string][]int{}
	}
	if c.ResearchEntries == nil {
		c.ResearchEntries = map[string]*IgnoreFileEntry{}
	}
	for id, e := range entries {
		if len(e.NoWarning) > 0 {
			c.IgnoreWarnings[id] = append(c.IgnoreWarnings[id], e.NoWarning...)
		}
		if len(e.NoResearch) > 0 {
			c.IgnoreResearch[id] = append(c.IgnoreResearch[id], e.NoResearch...)
		}
		c.ResearchEntries[id] = e
	}
	return
}

// collectWithAncestors returns indi and all its ancestors up to depth
// generations, deduplicated by FamilySearch id (individuals without
// one are skipped, since they can't be referenced from an ignore
// file), in a stable discovery order.
func collectWithAncestors(c *Calculator, indi *Indi, depth int) (out []*Indi) {
	seen := map[string]bool{}
	add := func(i *Indi) {
		if i == nil {
			return
		}
		id := i.FSID()
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, i)
	}
	add(indi)
	c.TraverseAncestors(indi, depth, func(a *Indi, generation int) {
		add(a)
	})
	return
}

// GenerateIgnoreFile builds (or incrementally updates) a research/
// ignore file at filename, for indis and all their ancestors up to
// depth generations. Individuals already present in an existing file
// keep their "w"/"r"/"is"/"ps"/extra fields untouched (so manual
// edits survive re-runs); only their displayed name/place is
// refreshed. Newly found individuals are appended with empty w/r and
// unset is/ps, ready to be filled in by hand.
//
// If prune is true, entries whose FamilySearch id can no longer be
// found anywhere in the GEDCOM (eg. the individual was deleted, or
// merged away) are dropped instead of being left behind forever; the
// list of removed FamilySearch ids is returned so the caller can
// report it. Without prune, such stale entries are simply left as-is
// (this is also what happens for entries outside the current
// selection/depth, even though they still exist in the GEDCOM).
func (c *Calculator) GenerateIgnoreFile(indis []*Indi, depth int, filename string, prune bool) (removed []string, err error) {
	entries, err := ParseIgnoreFile(filename)
	if err != nil {
		return
	}

	for _, indi := range indis {
		for _, i := range collectWithAncestors(c, indi, depth) {
			id := i.FSID()
			e, ok := entries[id]
			if !ok {
				e = newIgnoreFileEntry(id)
				entries[id] = e
			}
			e.Name = i.FullName()
			e.Place = i.BirthDeathPlace()
		}
	}

	if prune && len(indis) > 0 && indis[0].g != nil {
		g := indis[0].g
		for id := range entries {
			if _, e := g.Indi(id); e != nil {
				removed = append(removed, id)
				delete(entries, id)
			}
		}
		sort.Strings(removed)
	}

	err = WriteIgnoreFile(filename, entries)
	return
}
