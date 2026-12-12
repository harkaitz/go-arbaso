package arbaso

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type DatePlace Record

const nameSpaces = " \t\r\n"

// -------------------------------------------------------------------

func datePlaceStr(dp DatePlace) (s string) {
	date := dp.Date()
	place := dp.Place()
	switch {
	case date != "" && place != "":
		s = fmt.Sprintf("%s, %s", date, place)
	case date != "":
		s = date
	case place != "":
		s = place
	}
	return
}

func (i *Indi) rawName() (raw string) {
	for _, c := range i.C {
		if c.Key == "NAME" {
			return c.Val
		}
	}
	return ""
}

func (i *Indi) FirstNames() (fn string) {
	fn, _ = NameSplit(i.rawName())
	fn = strings.TrimSpace(fn)
	if i.g != nil && i.g.Style != nil {
		fn = i.g.Style.FitName(fn, i.g.Style.MaxFirstNames)
	}
	return
}

func (i *Indi) LastNames() (ln string) {
	_, ln = NameSplit(i.rawName())
	ln = strings.TrimSpace(ln)
	if i.g != nil && i.g.Style != nil {
		ln = i.g.Style.FitName(ln, i.g.Style.MaxLastNames)
	}
	return
}

func (i *Indi) FullName() (full string) {
	return strings.TrimSpace(i.FirstNames() + " " + i.LastNames())
}

func NameSplit(s string) (name string, surnames string) {
	s = strings.TrimLeft(s, nameSpaces)
	idx := strings.IndexByte(s, '/')
	if idx < 0 {
		return s, ""
	}
	name = s[:idx]
	rest := strings.TrimLeft(s[idx+1:], nameSpaces)
	idx2 := strings.IndexByte(rest, '/')
	if idx2 >= 0 {
		rest = rest[:idx2]
	}
	surnames = rest
	return name, surnames
}

// -------------------------------------------------------------------

func (i *Indi) BirthDeath() (bd string) {
	birthYear, hasBirth := DateIsYear(i.Birth().Date())
	deathYear, hasDeath := DateIsYear(i.Death().Date())

	switch {
	case hasBirth && hasDeath:
		bd = fmt.Sprintf("%d-%d", birthYear, deathYear)
	case hasBirth:
		bd = fmt.Sprintf("*%d", birthYear)
	case hasDeath:
		bd = fmt.Sprintf("†%d", deathYear)
	}
	return
}

func (i *Indi) BirthDeathPlace() (bd string) {
	bd = i.BirthDeath()
	town := i.Birth().Town()
	if town != "" {
		if bd != "" {
			bd += ", "
		}
		bd += town
	}
	if i.g != nil && i.g.Style != nil {
		bd = i.g.Style.FitPlain(bd, i.g.Style.MaxBirthDeathPlace)
	}
	return
}

func (i *Indi) Birth() (dp DatePlace) {
	dp, found := i.event("BIRT")
	if !found || (dp.Date() == "" && dp.Place() == "") {
		return i.Christening()
	}
	return
}

func (i *Indi) Christening() (dp DatePlace) {
	dp, _ = i.event("CHR")
	return
}

func (i *Indi) Death() (dp DatePlace) {
	dp, _ = i.event("DEAT")
	return
}

func (i *Indi) Burial() (dp DatePlace) {
	dp, _ = i.event("BURI")
	return
}

func (dp DatePlace) Date() (date string) {
	for _, c := range dp.C {
		if c.Key == "DATE" {
			return c.Val
		}
	}
	return ""
}

func (dp DatePlace) Place() (place string) {
	for _, c := range dp.C {
		if c.Key == "PLAC" {
			place = c.Val
			break
		}
	}
	if dp.g != nil && dp.g.Style != nil {
		place = dp.g.Style.FitPlaceFull(place)
	}
	return
}

func (fp DatePlace) Town() (place string) {
	full := fp.Place()
	part := strings.SplitN(full, ",", 2)[0]
	return strings.TrimSpace(part)
}

func (fp DatePlace) Province() (place string) {
	full := fp.Place()
	parts := strings.Split(full, ",")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func (fp DatePlace) Country() (place string) {
	full := fp.Place()
	parts := strings.Split(full, ",")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-1])
}

func (i *Indi) event(key string) (dp DatePlace, found bool) {
	for _, c := range i.C {
		if c.Key == key {
			c.g = i.g
			return DatePlace(c), true
		}
	}
	return DatePlace{}, false
}

func DateIsYear(date string) (year int, isYear bool) {
	for _, word := range strings.Fields(date) {
		// Accept both plain 4-digit years (e.g. "1850", as in GEDCOM
		// dates like "12 MAR 1850") and ISO-style "YYYY-MM-DD" dates,
		// by only looking at the part before the first '-'.
		yearPart := word
		if idx := strings.IndexByte(word, '-'); idx >= 0 {
			yearPart = word[:idx]
		}
		if len(yearPart) != 4 {
			continue
		}
		isNum := true
		for _, c := range yearPart {
			if c < '0' || c > '9' {
				isNum = false
				break
			}
		}
		if !isNum {
			continue
		}
		y, err := strconv.Atoi(yearPart)
		if err != nil {
			continue
		}
		return y, true
	}
	return 0, false
}

// -------------------------------------------------------------------

// PhotoFile returns the first "1 OBJE"/"2 FILE" path recorded on i
// (see familysearch.go's FetchPortraits/GedcomPrint, which is what
// writes these), resolved to an absolute path against the owning
// Gedcom's own BaseDir (see ParseFilename) when it was recorded as
// relative. Returns "" when i has no OBJE/FILE record, or i has no
// attached Gedcom to resolve a relative path against (a standalone
// Indi not obtained via ParseFilename).
func (i *Indi) PhotoFile() string {
	if i == nil {
		return ""
	}
	for _, c := range i.C {
		if c.Key != "OBJE" {
			continue
		}
		for _, cc := range c.C {
			if cc.Key == "FILE" && cc.Val != "" {
				path := cc.Val
				if !filepath.IsAbs(path) && i.g != nil && i.g.BaseDir != "" {
					path = filepath.Join(i.g.BaseDir, path)
				}
				return path
			}
		}
	}
	return ""
}

func (i *Indi) Famc() (fams []*Fam, err error) {
	for _, c := range i.C {
		if c.Key == "FAMC" {
			var f *Fam
			f, err = i.g.Fam(c.Val)
			if err != nil { return }
			fams = append(fams, f)
		}
	}
	return
}

func (i *Indi) Fams() (fams []*Fam, err error) {
	for _, c := range i.C {
		if c.Key == "FAMS" {
			var f *Fam
			f, err = i.g.Fam(c.Val)
			if err != nil { return }
			fams = append(fams, f)
		}
	}
	return
}

func (i *Indi) Sex() (sex string) {
	for _, c := range i.C {
		if c.Key == "SEX" {
			return c.Val
		}
	}
	return ""
}

func (i *Indi) FSID() (id string) {
	for _, c := range i.C {
		if c.Key == "_FSFTID" {
			return c.Val
		}
	}
	return ""
}




