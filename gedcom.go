package arbaso

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Gedcom struct {
	Head        map[int]Record
	Subm        map[int]Record
	Individuals map[int]Record
	Families    map[int]Record
	Notes       map[int]Record
	Sources     map[int]Record
	Style      *Style
	Calculator *Calculator
	// BaseDir is the directory ParseFilename loaded this Gedcom from,
	// used to resolve any relative paths recorded in the file against
	// the file's own location (eg. Indi.PhotoFile's "FILE" value)
	// rather than the current working directory. Left "" for a Gedcom
	// built via ParseFile directly (no filename known).
	BaseDir string
}

type Record struct {
	g   *Gedcom
	Key  string
	Val  string
	C  []Record
}

type Indi Record
type Fam  Record

// AllIndis returns every individual in the Gedcom, sorted by their
// numeric xref (ie. GEDCOM load/print order) for stable output. Used by
// whole-tree reports (eg. the "audit" CLI operation) that need to scan
// everyone rather than just a selected subtree.
func (gedcom *Gedcom) AllIndis() []*Indi {
	nums := make([]int, 0, len(gedcom.Individuals))
	for n := range gedcom.Individuals {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	out := make([]*Indi, 0, len(nums))
	for _, n := range nums {
		rec := gedcom.Individuals[n]
		out = append(out, (*Indi)(&rec))
	}
	return out
}

// AllFams returns every family in the Gedcom, sorted by numeric xref for
// stable output. See AllIndis.
func (gedcom *Gedcom) AllFams() []*Fam {
	nums := make([]int, 0, len(gedcom.Families))
	for n := range gedcom.Families {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	out := make([]*Fam, 0, len(nums))
	for _, n := range nums {
		rec := gedcom.Families[n]
		out = append(out, (*Fam)(&rec))
	}
	return out
}

func (gedcom *Gedcom) Fam(id string) (r *Fam, err error) {
	if strings.HasPrefix(id, "@F") {
		var n int
		n, err = gedcomXrefNum(id, 0)
		if err != nil { return }
		rec, ok := gedcom.Families[n]
		if !ok {
			err = fmt.Errorf("family not found: %q", id)
			return
		}
		r = (*Fam)(&rec)
		return
	}
	if strings.Contains(id, "-") {
		for n := range gedcom.Families {
			rec := gedcom.Families[n]
			for _, c := range rec.C {
				if c.Key == "_FSFTID" && c.Val == id {
					r = (*Fam)(&rec)
					return
				}
			}
		}
		err = fmt.Errorf("family not found with _FSFTID: %q", id)
		return
	}
	err = fmt.Errorf("invalid family id: %q", id)
	return
}

func (gedcom *Gedcom) Indi(id string) (r *Indi, err error) {
	if strings.HasPrefix(id, "@") && strings.HasSuffix(id, "@") && !strings.HasPrefix(id, "@I") {
		id = strings.Trim(id, "@")
	}
	if strings.HasPrefix(id, "@I") {
		var n int
		n, err = gedcomXrefNum(id, 0)
		if err != nil { return }
		rec, ok := gedcom.Individuals[n]
		if !ok {
			err = fmt.Errorf("individual not found: %q", id)
			return
		}
		r = (*Indi)(&rec)
		return
	}
	if strings.Contains(id, "-") {
		for n := range gedcom.Individuals {
			rec := gedcom.Individuals[n]
			for _, c := range rec.C {
				if c.Key == "_FSFTID" && c.Val == id {
					r = (*Indi)(&rec)
					return
				}
			}
		}
		err = fmt.Errorf("individual not found with _FSFTID: %q", id)
		return
	}
	err = fmt.Errorf("invalid individual id: %q", id)
	return
}

func ParseFilename(
	filename string,
) (
	out *Gedcom,
	err error,
) {
	var file *os.File
	file, err = os.Open(filename)
	if err != nil { return }
	out, err = ParseFile(file)
	file.Close()
	if err == nil && out != nil {
		out.BaseDir = filepath.Dir(filename)
	}
	return
}

func ParseFile(
	file *os.File,
) (
	out *Gedcom,
	err error,
) {
	out = &Gedcom{}
	var top   []Record
	var stack []*Record
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		level, key, val, e := gedcomParseLine(line)
		if e != nil {
			err = e
			return
		}
		r := Record{Key: key, Val: val}
		if level == 0 {
			top = append(top, r)
			stack = []*Record{&top[len(top)-1]}
			continue
		}
		for len(stack) > level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) < level {
			err = fmt.Errorf("invalid gedcom level jump: %q", line)
			return
		}
		parent := stack[len(stack)-1]
		parent.C = append(parent.C, r)
		stack = append(stack, &parent.C[len(parent.C)-1])
	}
	if e := scanner.Err(); e != nil {
		err = e
		return
	}

	out.Head = map[int]Record{}
	out.Subm = map[int]Record{}
	out.Individuals = map[int]Record{}
	out.Families = map[int]Record{}
	out.Notes = map[int]Record{}
	out.Sources = map[int]Record{}

	for _, r := range top {
		var n int
		switch r.Key {
		case "HEAD":
			out.Head[0] = r
		case "SUBM":
			n, err = gedcomXrefNum(r.Val, len(out.Subm))
			if err != nil { return }
			out.Subm[n] = r
		case "INDI":
			n, err = gedcomXrefNum(r.Val, len(out.Individuals))
			if err != nil { return }
			out.Individuals[n] = r
		case "FAM":
			n, err = gedcomXrefNum(r.Val, len(out.Families))
			if err != nil { return }
			out.Families[n] = r
		case "NOTE":
			n, err = gedcomXrefNum(r.Val, len(out.Notes))
			if err != nil { return }
			out.Notes[n] = r
		case "SOUR":
			n, err = gedcomXrefNum(r.Val, len(out.Sources))
			if err != nil { return }
			out.Sources[n] = r
		}
	}

	for n, r := range out.Head        { r.g = out; out.Head[n] = r }
	for n, r := range out.Subm        { r.g = out; out.Subm[n] = r }
	for n, r := range out.Individuals { r.g = out; out.Individuals[n] = r }
	for n, r := range out.Families    { r.g = out; out.Families[n] = r }
	for n, r := range out.Notes       { r.g = out; out.Notes[n] = r }
	for n, r := range out.Sources     { r.g = out; out.Sources[n] = r }

	// Repair: some GEDCOM exports (ie. getmyancestors) only set FAMC on
	// the individual, without adding the matching CHIL on the family.
	// Rebuild the missing CHIL references so Fam.Children() finds them.
	for _, indi := range out.Individuals {
		for _, c := range indi.C {
			if c.Key != "FAMC" {
				continue
			}
			famN, e := gedcomXrefNum(c.Val, -1)
			if e != nil {
				continue
			}
			fam, ok := out.Families[famN]
			if !ok {
				continue
			}
			found := false
			for _, fc := range fam.C {
				if fc.Key == "CHIL" && fc.Val == indi.Val {
					found = true
					break
				}
			}
			if !found {
				fam.C = append(fam.C, Record{Key: "CHIL", Val: indi.Val})
				out.Families[famN] = fam
			}
		}
	}

	return
}

func gedcomParseLine(
	line string,
) (
	level int,
	key   string,
	val   string,
	err   error,
) {
	var fields []string

	fields = strings.SplitN(strings.TrimSpace(line), " ", 3)
	if len(fields) < 2 {
		err = fmt.Errorf("invalid gedcom line: %q", line)
		return
	}

	_, err = fmt.Sscanf(fields[0], "%d", &level)
	if err != nil {
		err = fmt.Errorf("invalid gedcom level: %q", line)
		return
	}

	if strings.HasPrefix(fields[1], "@") {
		// LEVEL XREF TAG
		val = fields[1]
		if len(fields) >= 3 {
			key = fields[2]
		}
	} else {
		// LEVEL TAG [VALUE]
		key = fields[1]
		if len(fields) >= 3 {
			val = fields[2]
		}
	}
	return
}

func gedcomXrefNum(xref string, fallback int) (n int, err error) {
	s := strings.Trim(xref, "@")
	i := 0
	for i < len(s) && (s[i] < '0' || s[i] > '9') {
		i++
	}
	s = s[i:]
	if s == "" {
		n = fallback
		return
	}
	_, err = fmt.Sscanf(s, "%d", &n)
	if err != nil {
		err = fmt.Errorf("invalid gedcom xref: %q", xref)
	}
	return
}
