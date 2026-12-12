package arbaso

import (
	"fmt"
	"strings"
)

func (i *Indi) Summary(pre string) (out string, err error) {
	var lines []string

	name := i.FullName()
	lines = append(lines, fmt.Sprintf("%s%s", pre, name))

	if fsid := i.FSID(); fsid != "" {
		lines = append(lines, fmt.Sprintf("%sFSID:  %s", pre, fsid))
	}

	if sex := i.Sex(); sex != "" {
		lines = append(lines, fmt.Sprintf("%sSex:   %s", pre, sex))
	}

	if b := i.Birth(); b.Date() != "" || b.Place() != "" {
		lines = append(lines, fmt.Sprintf("%sBorn:  %s", pre, datePlaceStr(b)))
	}

	if c := i.Christening(); c.Date() != "" || c.Place() != "" {
		lines = append(lines, fmt.Sprintf("%sChr:   %s", pre, datePlaceStr(c)))
	}

	if d := i.Death(); d.Date() != "" || d.Place() != "" {
		lines = append(lines, fmt.Sprintf("%sDied:  %s", pre, datePlaceStr(d)))
	}

	if b := i.Burial(); b.Date() != "" || b.Place() != "" {
		lines = append(lines, fmt.Sprintf("%sBuri:  %s", pre, datePlaceStr(b)))
	}

	if titles := i.SourceTitles(); len(titles) > 0 {
		lines = append(lines, fmt.Sprintf("%sSources:", pre))
		for _, t := range titles {
			lines = append(lines, fmt.Sprintf("%s  - %s", pre, t))
		}
	}

	if i.g != nil && i.g.Calculator != nil {
		if e := i.g.Calculator.ResearchEntries[i.FSID()]; e != nil {
			var extra []string
			if len(e.NoWarning) > 0 {
				extra = append(extra, fmt.Sprintf("w=%s", formatCodes(e.NoWarning)))
			}
			if len(e.NoResearch) > 0 {
				extra = append(extra, fmt.Sprintf("r=%s", formatCodes(e.NoResearch)))
			}
			if e.Score >= 0 {
				extra = append(extra, fmt.Sprintf("is=%s", formatScore(e.Score)))
			}
			if e.ParentsScore >= 0 {
				extra = append(extra, fmt.Sprintf("ps=%s", formatScore(e.ParentsScore)))
			}
			for _, key := range e.ExtraOrder {
				extra = append(extra, fmt.Sprintf("%s=%s", key, e.Extra[key]))
			}
			if len(extra) > 0 {
				lines = append(lines, fmt.Sprintf("%sResearch: %s", pre, strings.Join(extra, " ")))
			}
		}
	}

	famss, err := i.Fams()
	if err != nil { return }
	if len(famss) > 0 {
		lines = append(lines, fmt.Sprintf("%sFamily:", pre))
		for _, f := range famss {
			var s string
			s, err = f.Summary(pre+"  ", i)
			if err != nil { return }
			lines = append(lines, s)
		}
	}

	famcs, err := i.Famc()
	if err != nil { return }
	if len(famcs) > 0 {
		lines = append(lines, fmt.Sprintf("%sParents:", pre))
		for _, f := range famcs {
			var s string
			s, err = f.Summary(pre+"  ", i)
			if err != nil { return }
			lines = append(lines, s)
		}
	}

	out = strings.Join(lines, "\n")
	return
}

func (i *Indi) Short(pre string) (out string) {
	out = fmt.Sprintf("%s%s (%s)", pre, i.FullName(), i.BirthDeathPlace())
	if fsid := i.FSID(); fsid != "" {
		out += fmt.Sprintf(" [%s]", fsid)
	}
	if n := i.SourceCount(); n > 0 {
		out += fmt.Sprintf(" (%d)", n)
	}
	return
}

func (f *Fam) Summary(pre string, highlight *Indi) (out string, err error) {
	var lines []string

	mark := func(ind *Indi) string {
		if indiEqual(ind, highlight) {
			return pre + "* "
		}
		return pre + "  "
	}

	husb, e := f.Husband()
	if e != nil { err = e; return }
	if husb != nil {
		lines = append(lines, husb.Short(mark(husb)))
	}

	wife, e := f.Wife()
	if e != nil { err = e; return }
	if wife != nil {
		lines = append(lines, wife.Short(mark(wife)))
	}

	if m := f.Marriage(); m.Date() != "" || m.Place() != "" {
		lines = append(lines, fmt.Sprintf("%sMarr:  %s", pre, datePlaceStr(m)))
	}

	if titles := f.SourceTitles(); len(titles) > 0 {
		lines = append(lines, fmt.Sprintf("%sSources:", pre))
		for _, t := range titles {
			lines = append(lines, fmt.Sprintf("%s  - %s", pre, t))
		}
	}

	children, e := f.Children()
	if e != nil { err = e; return }
	for _, c := range children {
		lines = append(lines, c.Short(mark(c)+"  "))
	}

	out = strings.Join(lines, "\n")
	return
}
