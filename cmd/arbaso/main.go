package main

import (
	"fmt"
	"github.com/harkaitz/go-arbaso"
	"os"
	"sort"
	"strconv"
	"strings"
)

const help string = `Usage: arbaso [CONFIG_OPTIONS...] [select:...] OPERATIONS...

Access to your genealogic database, arbaso(1) manpage for full documentation.

  select:@I...@|FSID|SEARCH,... : Select individuals by ID or name=, surname=, birth=, death=, rel=[FM], =ALIAS
  summary                       : Print a summary of selected individuals.
  sources                       : Print the full source details (title, citation, URL) for selected individuals and their marriages.
  tree:[DEPTH,STYLE]            : Print a flat CSV (;) tree.
  fan:[DEPTH,ring=N,GOPTS]                 : Generate fan graph, [GOPTS: ]
  pedigree:[DEPTH,boxw=N,boxh=N,opacity=N,siblings=BOOL,self=BOOL] : Generate ancestor tree.
  trunkgraph:[DEPTH,boxw=N,boxh=N]         : Converging graph of selected individuals to common ancestor.
  rosegraph:[DEPTH,boxw=N,boxh=N]          : Write a "rose" chart connecting the first/last selected individuals through their common ancestor as SVG.
  template:[DEPTH,i=SRC,o=DST,STYLE]       : Expand a %KEY_FIELD% template file against the first selected individual.
  warnings:[DEPTH]     : Print data inconsistencies found on the list and its ancestors.
  research:[DEPTH]     : Print pending research tasks on the list and its ancestors.
  inbreeding:[DEPTH]   : Print each selected individual's own inbreeding coefficient (kinship of their parents).
  completeness:[DEPTH] : Print each selected individual's pedigree completeness (known/possible ancestors) per generation, with average birth/marriage/death years.
  relatedness:[DEPTH]  : Print the kinship coefficient between the first and last selected individuals, plus an ancestry-depth/count quality indicator for each.
  relationship:[DEPTH] : Print how the first and last selected individuals are related (direct line, siblings, cousins, etc), plus the chain of people in between.
  researchfile:[DEPTH,o=FILE,prune=BOOL] : Generate/update a research file silencing warnings/research per individual.
  familysearch:[KEY=VAL,...] : Download a family tree from FamilySearch as GEDCOM.
  aliases                    : List the individual aliases defined in the config file ("Aliases").
  audit:[kinds=LIST,list=KIND,v=BOOL] : Report data completeness (portraits, sources, notes, marriage dates, etc) over the selection, or the whole file if nothing was selected.
  styles                     : List the embedded styles (cultures usable with style=CULTURE) and their descriptions.
  help                       : Print warning and research codes.

Graph options: o=FILE,color=MODE,title=T,subtitle=S,ratio=R
Graph style: style=CULTURE,bg=FILE,tmpl=TMPL,font=N
Environment variables: ARBASO_CONFIG, ARBASO_GEDFILE, ARBASO_RESEARCH
Copyright (c) 2026 - Harkaitz Agirre Ezama - All rights reserved.`

var operationNames = []string{
	"select", "summary", "sources", "tree", "fan", "pedigree", "trunkgraph",
	"rosegraph", "template", "warnings", "research", "inbreeding",
	"completeness", "relatedness", "relationship", "researchfile",
	"familysearch", "aliases", "styles", "help",
}

const bashCompletionScriptTmpl string = `# arbaso bash completion. Install with:
#   arbaso --bash-completion >> ~/.bashrc
# (or save its output to a file sourced from your shell rc file).
_arbaso() {
    local cur prev
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    case "$prev" in
        -i|--input|-c|--config|-r|--research)
            COMPREPLY=( $(compgen -f -- "$cur") )
            return
            ;;
    esac
    COMPREPLY=( $(compgen -W "%s" -- "$cur") )
}
complete -F _arbaso arbaso
`

func main() {
	var err error

	// Error manager.
	defer func() {
		if err != nil {
			fmt.Fprintf(os.Stderr, "arbaso: error: %v\n", err.Error())
			os.Exit(1)
		}
	}()

	// Parse command line arguments. (hand-rolled, no external flag
	// library: just -h/--help, -i/--input=FILE, -c/--config=FILE,
	// -r/--research=FILE, --dry-run, --bash-completion, all optionally
	// given as "-i FILE"/"-iFILE"/"--input FILE"/"--input=FILE"; the
	// first non-flag argument (or "--") ends flag parsing and whatever
	// remains is the OPERATIONS list.)
	var hFlag, dryRunFlag, bashCompFlag bool
	var iFlag, cFlag, rFlag string
	var args []string
	rawArgs := os.Args[1:]
	for idx := 0; idx < len(rawArgs); idx++ {
		a := rawArgs[idx]
		takeVal := func(short byte, long string) (val string, matched bool) {
			switch {
			case a == "--"+long:
				matched = true
				idx++
				if idx < len(rawArgs) {
					val = rawArgs[idx]
				} else {
					err = fmt.Errorf("--%s: missing argument", long)
				}
			case strings.HasPrefix(a, "--"+long+"="):
				matched = true
				val = a[len("--"+long+"="):]
			case short != 0 && len(a) >= 2 && a[0] == '-' && a[1] == short:
				matched = true
				if len(a) > 2 {
					val = a[2:]
				} else {
					idx++
					if idx < len(rawArgs) {
						val = rawArgs[idx]
					} else {
						err = fmt.Errorf("-%c: missing argument", short)
					}
				}
			}
			return
		}
		switch {
		case a == "-h" || a == "--help":
			hFlag = true
		case a == "--dry-run":
			dryRunFlag = true
		case a == "--bash-completion":
			bashCompFlag = true
		case a == "--":
			args = append(args, rawArgs[idx+1:]...)
			idx = len(rawArgs)
		default:
			if val, matched := takeVal('i', "input"); matched {
				iFlag = val
			} else if val, matched := takeVal('c', "config"); matched {
				cFlag = val
			} else if val, matched := takeVal('r', "research"); matched {
				rFlag = val
			} else if strings.HasPrefix(a, "-") && a != "-" {
				err = fmt.Errorf("unknown flag: %q", a)
			} else {
				args = append(args, a)
			}
		}
		if err != nil {
			return
		}
	}
	if hFlag {
		fmt.Println(help)
		return
	}
	if bashCompFlag {
		fmt.Printf(bashCompletionScriptTmpl, bashCompletionWords())
		return
	}

	// "styles" needs neither a GEDCOM nor a config file.
	if len(args) > 0 {
		rest := args[:0:0]
		for _, arg := range args {
			if cmd, _, _ := strings.Cut(arg, ":"); cmd == "styles" {
				err = listStyles()
				if err != nil {
					return
				}
				continue
			}
			rest = append(rest, arg)
		}
		if len(rest) == 0 {
			return
		}
		args = rest
	}

	// Defaults from the shared ARBASO_GEDFILE / ARBASO_CONFIG environment.
	// Config file is resolved first, since the gedcom file's own default
	// may come from its "GedFile" field.
	explicitCalc := cFlag != ""
	if cFlag == "" {
		cFlag = defaultConfigFile()
	}
	if iFlag == "" {
		iFlag = defaultGedFile(cFlag)
	}
	if rFlag == "" {
		rFlag = defaultResearchFile()
	}

	if iFlag == "" {
		fmt.Println(help)
		os.Exit(1)
	}

	var calculator arbaso.Calculator
	var style arbaso.Style
	haveCalc := explicitCalc
	if !haveCalc {
		if _, e := os.Stat(cFlag); e == nil {
			haveCalc = true
		}
	}
	if haveCalc {
		err = calculator.LoadFile(cFlag)
		if err != nil {
			return
		}
		err = style.LoadFile(cFlag)
		if err != nil {
			return
		}
	}
	if rFlag != "" {
		err = calculator.LoadIgnoreFile(rFlag)
		if err != nil {
			return
		}
	}

	if len(args) == 0 {
		fmt.Println(help)
		os.Exit(1)
	}

	// "familysearch" (its first run, before any GEDCOM has even been
	// downloaded yet) and "help" don't need an existing GEDCOM file, so a
	// missing iFlag (eg. the default/config-file path, not yet created)
	// is only an error for operations that actually need to look
	// individuals up in it.
	needsGedcom := false
	for _, arg := range args {
		cmd, _, _ := strings.Cut(arg, ":")
		if cmd != "familysearch" && cmd != "help" {
			needsGedcom = true
			break
		}
	}

	var gedcom *arbaso.Gedcom
	if needsGedcom {
		gedcom, err = arbaso.ParseFilename(iFlag)
		if err != nil {
			return
		}
	} else if _, e := os.Stat(iFlag); e == nil {
		gedcom, err = arbaso.ParseFilename(iFlag)
		if err != nil {
			return
		}
	} else {
		gedcom = &arbaso.Gedcom{}
	}
	// Always attach the style/calculator, even when no calc config was
	// found: their zero values impose no restrictions, but this lets
	// operations such as 'tree=...,firstnames:N,...' override the
	// style limits for a single command regardless of config presence.
	gedcom.Style = &style
	gedcom.Calculator = &calculator

	var list []*arbaso.Indi

	// If the command line has no "select" operation at all, fall back
	// to the config file's "DefaultIndividuals", so common commands
	// don't need to repeat "select:ID" every time.
	hasSelect := false
	for _, arg := range args {
		cmd, _, _ := strings.Cut(arg, ":")
		if cmd == "select" {
			hasSelect = true
			break
		}
	}
	if !hasSelect {
		for _, id := range calculator.DefaultIndividuals {
			indi, e := gedcom.Indi(id)
			if e == nil {
				list = append(list, indi)
			}
		}
	}

	for argi := 0; argi < len(args); argi++ {
		arg := args[argi]
		cmd, argStr, _ := strings.Cut(arg, ":")
		var cargs []string
		if argStr != "" {
			cargs = strings.Split(argStr, ",")
		}

		switch cmd {
		case "select":
			if len(cargs) < 1 {
				err = fmt.Errorf("select: missing argument")
				return
			}
			var searchArgs []string
			var relArgs []string
			var selected []*arbaso.Indi
			for _, a := range cargs {
				key, val, isSearch := strings.Cut(a, "=")
				if isSearch && key == "" {
					// "=ALIAS": look up a configured individual alias
					// (see Calculator.Aliases/the "aliases" operation)
					// instead of a raw id/xref.
					id, ok := calculator.ResolveAlias(val)
					if !ok {
						err = fmt.Errorf("select: unknown alias: %q", val)
						return
					}
					var indi *arbaso.Indi
					indi, err = gedcom.Indi(id)
					if err != nil {
						return
					}
					selected = append(selected, indi)
					continue
				}
				if isSearch && key == "rel" {
					relArgs = append(relArgs, val)
					continue
				}
				if isSearch && isSearchKey(key) {
					searchArgs = append(searchArgs, a)
					continue
				}
				var indi *arbaso.Indi
				indi, err = gedcom.Indi(a)
				if err != nil {
					return
				}
				selected = append(selected, indi)
			}
			if len(searchArgs) > 0 {
				var s arbaso.IndiSearch
				s, err = parseSearch(searchArgs)
				if err != nil {
					return
				}
				selected = append(selected, gedcom.Search(s)...)
			}
			if len(relArgs) > 0 {
				for _, indi := range selected {
					for _, rel := range relArgs {
						r := indi.GetRelated(rel)
						if r != nil {
							list = append(list, r)
						}
					}
				}
			} else {
				list = append(list, selected...)
			}
		case "summary":
			for n, indi := range list {
				if n > 0 {
					fmt.Println()
				}
				var summary string
				summary, err = indi.Summary("")
				if err != nil {
					return
				}
				fmt.Println(summary)
			}
		case "sources":
			printSources := func(label string, infos []arbaso.SourceInfo) {
				if len(infos) == 0 {
					return
				}
				fmt.Printf("  %s:\n", label)
				for _, s := range infos {
					fmt.Printf("    - %s\n", s.String())
					if s.Citation != "" {
						fmt.Printf("        %s\n", s.Citation)
					}
					if s.Url != "" {
						fmt.Printf("        %s\n", s.Url)
					}
					if s.Fid != "" {
						fmt.Printf("        ref: %s\n", s.Fid)
					}
				}
			}
			for n, indi := range list {
				if n > 0 {
					fmt.Println()
				}
				fmt.Println(indi.Short(""))
				printSources("own sources", indi.Sources())
				famss, e := indi.Fams()
				if e != nil {
					err = e
					return
				}
				for _, f := range famss {
					label := "marriage"
					if husb, _ := f.Husband(); husb != nil && husb.Val != indi.Val {
						label = fmt.Sprintf("marriage to %s", husb.FullName())
					} else if wife, _ := f.Wife(); wife != nil && wife.Val != indi.Val {
						label = fmt.Sprintf("marriage to %s", wife.FullName())
					}
					printSources(label, f.Sources())
				}
			}
		case "tree":
			var depth int
			depth, err = intOption(cargs, "tree", "depth", 7)
			if err != nil {
				return
			}
			excludeSelfSibling := false
			firstNames, lastNames, placeMax := style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					// Bare positional: DEPTH already consumed above;
					// STYLE positional isn't implemented, ignore.
					continue
				}
				switch key {
				case "depth":
					// already handled above
				case "style":
					// STYLE positional alias: not implemented yet, ignore.
				case "firstnames":
					firstNames, err = strconv.Atoi(val)
				case "lastnames":
					lastNames, err = strconv.Atoi(val)
				case "place":
					placeMax, err = strconv.Atoi(val)
				case "excludeself":
					excludeSelfSibling, err = strconv.ParseBool(val)
				default:
					err = fmt.Errorf("tree: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			origFirstNames, origLastNames, origPlaceMax := style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace
			style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace = firstNames, lastNames, placeMax
			for _, indi := range list {
				t := indi.GetTree(depth, excludeSelfSibling)
				keys := make([]string, 0, len(t))
				for k := range t {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					label := k
					if label == "" {
						label = "SELF"
					}
					fmt.Printf("%s;%s;%s;%s;%s\n", label, t[k].FirstNames(), t[k].LastNames(), t[k].BirthDeathPlace(), t[k].FSID())
				}
			}
			style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace = origFirstNames, origLastNames, origPlaceMax
		case "fan":
			if len(list) == 0 {
				err = fmt.Errorf("fan: no individual selected")
				return
			}
			var depth int
			depth, err = intOption(cargs, "fan", "depth", 6)
			if err != nil {
				return
			}
			font, ring := 0, 0
			tmpl, dst, color, bg, style, ratio, title, subtitle := "", "", "", "", "", "", "", ""
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					continue
				}
				switch key {
				case "depth":
					// already handled above
				case "font":
					font, err = strconv.Atoi(val)
				case "ring":
					ring, err = strconv.Atoi(val)
				case "tmpl":
					tmpl = val
				case "o":
					dst = val
				case "color":
					color = val
				case "bg":
					bg = val
				case "style":
					style = val
				case "title":
					title = val
				case "subtitle":
					subtitle = val
				case "ratio":
					ratio = val
				default:
					err = fmt.Errorf("fan: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			if depth > 10 {
				err = fmt.Errorf("fan: depth %d exceeds the maximum of 10", depth)
				return
			}
			err = validateColorMode("fan", color)
			if err != nil {
				return
			}
			if dryRunFlag {
				fmt.Println(dryRunSummary("fan", depth, color, dst, list))
				break
			}
			autoDst := dst == ""
			if autoDst {
				dst, err = tempSVGFile("fan")
				if err != nil {
					return
				}
			}
			err = os.WriteFile(dst, []byte(list[0].FanSVG(depth, tmpl, font, ring, color, bg, style, title, subtitle, arbaso.ParsePageRatio(ratio), nil)), 0644)
			if err != nil {
				return
			}
			fmt.Println(dst)
		case "pedigree":
			if len(list) == 0 {
				err = fmt.Errorf("pedigree: no individual selected")
				return
			}
			var depth int
			depth, err = intOption(cargs, "pedigree", "depth", 6)
			if err != nil {
				return
			}
			font, boxW, boxH := 0, 0, 0
			tmpl, dst, bg, ratio := "", "", "", ""
			title, subtitle, color, style := "", "", "", ""
			opacity := 1.0
			showSiblings, showSelf := true, true
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					continue
				}
				switch key {
				case "depth":
					// already handled above
				case "font":
					font, err = strconv.Atoi(val)
				case "boxw":
					boxW, err = strconv.Atoi(val)
				case "boxh":
					boxH, err = strconv.Atoi(val)
				case "tmpl":
					tmpl = val
				case "o":
					dst = val
				case "bg":
					bg = val
				case "style":
					style = val
				case "color":
					color = val
				case "opacity":
					opacity, err = strconv.ParseFloat(val, 64)
				case "title":
					title = val
				case "subtitle":
					subtitle = val
				case "ratio":
					ratio = val
				case "siblings":
					showSiblings, err = strconv.ParseBool(val)
				case "self":
					showSelf, err = strconv.ParseBool(val)
				default:
					err = fmt.Errorf("pedigree: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			if depth > 9 {
				err = fmt.Errorf("pedigree: depth %d exceeds the maximum of 9", depth)
				return
			}
			err = validateColorMode("pedigree", color)
			if err != nil {
				return
			}
			if dryRunFlag {
				fmt.Println(dryRunSummary("pedigree", depth, color, dst, list[:1]))
				break
			}
			autoDst := dst == ""
			if autoDst {
				dst, err = tempSVGFile("pedigree")
				if err != nil {
					return
				}
			}
			err = os.WriteFile(dst, []byte(list[0].PedigreeSVG(depth, tmpl, boxW, boxH, font, color, bg, style, opacity, showSiblings, showSelf, title, subtitle, arbaso.ParsePageRatio(ratio), nil)), 0644)
			if err != nil {
				return
			}
			fmt.Println(dst)
		case "template":
			if len(list) == 0 {
				err = fmt.Errorf("template: no individual selected")
				return
			}
			depth := 7
			excludeSelfSibling := false
			firstNames, lastNames, placeMax := style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace
			var src, dst string
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					depth, err = strconv.Atoi(c)
					if err != nil {
						err = fmt.Errorf("template: invalid depth: %q", c)
						return
					}
					continue
				}
				switch key {
				case "depth":
					depth, err = strconv.Atoi(val)
				case "i":
					src = val
				case "o":
					dst = val
				case "firstnames":
					firstNames, err = strconv.Atoi(val)
				case "lastnames":
					lastNames, err = strconv.Atoi(val)
				case "place":
					placeMax, err = strconv.Atoi(val)
				case "excludeself":
					excludeSelfSibling, err = strconv.ParseBool(val)
				default:
					err = fmt.Errorf("template: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			if src == "" || dst == "" {
				err = fmt.Errorf("template: missing i=SRC and/or o=DST argument")
				return
			}
			origFirstNames, origLastNames, origPlaceMax := style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace
			style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace = firstNames, lastNames, placeMax
			t := list[0].GetTree(depth, excludeSelfSibling)
			err = arbaso.ExpandTemplateFile(src, dst, t)
			style.MaxFirstNames, style.MaxLastNames, style.MaxBirthDeathPlace = origFirstNames, origLastNames, origPlaceMax
			if err != nil {
				return
			}
		case "warnings":
			var depth int
			depth, err = intOption(cargs, "warnings", "depth", 7)
			if err != nil {
				return
			}
			for _, indi := range list {
				warnings, analyzed := calculator.Warnings(indi, depth)
				fmt.Printf("W %s: analyzed %d ancestors\n", indi.Short(""), analyzed)
				for _, w := range warnings {
					fmt.Println(w.String())
				}
			}
		case "research":
			var depth int
			depth, err = intOption(cargs, "research", "depth", 7)
			if err != nil {
				return
			}
			for _, indi := range list {
				items, analyzed := calculator.Research(indi, depth)
				fmt.Printf("R %s: analyzed %d ancestors\n", indi.Short(""), analyzed)
				for _, r := range items {
					fmt.Println(r.String())
				}
			}
		case "inbreeding":
			if len(list) == 0 {
				err = fmt.Errorf("inbreeding: no individual selected")
				return
			}
			var depth int
			depth, err = intOption(cargs, "inbreeding", "depth", 20)
			if err != nil {
				return
			}
			for _, indi := range list {
				f := indi.InbreedingCoefficientDepth(depth)
				fmt.Printf("%s: F = %.4f%% (%.6f)\n", indi.Short(""), f*100, f)
			}
		case "completeness":
			if len(list) == 0 {
				err = fmt.Errorf("completeness: no individual selected")
				return
			}
			var depth int
			depth, err = intOption(cargs, "completeness", "depth", 10)
			if err != nil {
				return
			}
			fmtYear := func(y float64) string {
				if y == 0 {
					return "-"
				}
				return fmt.Sprintf("%.0f", y)
			}
			for n, indi := range list {
				if n > 0 {
					fmt.Println()
				}
				fmt.Printf("%s: pedigree completeness\n", indi.Short(""))
				entries := indi.AncestryCompleteness(depth)
				var knownTotal, possibleTotal int
				for _, g := range entries {
					knownTotal += g.Known
					possibleTotal += g.Possible
					fmt.Printf("  gen %2d: %6d / %-6d (%5.1f%%)  avg birth %-5s avg marriage %-5s avg death %-5s\n",
						g.Generation, g.Known, g.Possible, g.Percent(),
						fmtYear(g.AvgBirth), fmtYear(g.AvgMarriage), fmtYear(g.AvgDeath))
				}
				if possibleTotal > 0 {
					fmt.Printf("  overall: %d / %d (%.1f%%)\n", knownTotal, possibleTotal, 100*float64(knownTotal)/float64(possibleTotal))
				}
			}
		case "relatedness":
			if len(list) < 2 {
				err = fmt.Errorf("relatedness: need at least 2 selected individuals")
				return
			}
			depth, err2 := intOption(cargs, "relatedness", "depth", 20)
			if err2 != nil {
				err = err2
				return
			}
			a, b := list[0], list[len(list)-1]
			k := arbaso.KinshipDepth(a, b, depth)
			fmt.Printf("%s and %s: kinship coefficient = %.4f%% (%.6f)\n", a.FullName(), b.FullName(), k*100, k)
			depthA, countA := a.AncestryStats(depth)
			depthB, countB := b.AncestryStats(depth)
			fmt.Printf("  %s: ancestry known to %d generations deep (%d ancestors)\n", a.FullName(), depthA, countA)
			fmt.Printf("  %s: ancestry known to %d generations deep (%d ancestors)\n", b.FullName(), depthB, countB)
		case "relationship":
			if len(list) < 2 {
				err = fmt.Errorf("relationship: need at least 2 selected individuals")
				return
			}
			depth, err3 := intOption(cargs, "relationship", "depth", 20)
			if err3 != nil {
				err = err3
				return
			}
			a, b := list[0], list[len(list)-1]
			rel, found := arbaso.FindRelationship(a, b, depth)
			if !found {
				fmt.Printf("%s and %s: no common ancestor found within %d generations\n", a.FullName(), b.FullName(), depth)
				break
			}
			fmt.Printf(
				"%s and %s: %s\n  common ancestor: %s (%s), %d generations from %s, %d generations from %s\n",
				a.FullName(), b.FullName(), rel.Describe(a.FullName(), b.FullName()),
				rel.Common.FullName(), rel.Common.FSID(),
				rel.DepthA, a.FullName(), rel.DepthB, b.FullName(),
			)
			fmt.Println(a.Short("  "))
			for _, p := range rel.ChainA {
				fmt.Println(p.Short("  -> "))
			}
			if len(rel.ChainB) > 0 {
				for n := len(rel.ChainB) - 2; n >= 0; n-- {
					fmt.Println(rel.ChainB[n].Short("  <- "))
				}
				fmt.Println(b.Short("  "))
			}
		case "rosegraph":
			if len(list) < 2 {
				err = fmt.Errorf("rosegraph: need at least 2 selected individuals")
				return
			}
			var depth int
			depth, err = intOption(cargs, "rosegraph", "depth", 40)
			if err != nil {
				return
			}
			font, boxW, boxH := 0, 0, 0
			tmpl, dst, bg, style, ratio := "", "", "", "", ""
			color, title, subtitle := "", "", ""
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					continue
				}
				switch key {
				case "depth":
					// already handled above
				case "font":
					font, err = strconv.Atoi(val)
				case "boxw":
					boxW, err = strconv.Atoi(val)
				case "boxh":
					boxH, err = strconv.Atoi(val)
				case "tmpl":
					tmpl = val
				case "o":
					dst = val
				case "bg":
					bg = val
				case "style":
					style = val
				case "color":
					color = val
				case "title":
					title = val
				case "subtitle":
					subtitle = val
				case "ratio":
					ratio = val
				default:
					err = fmt.Errorf("rosegraph: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			err = validateColorMode("rosegraph", color)
			if err != nil {
				return
			}
			if dryRunFlag {
				fmt.Println(dryRunSummary("rosegraph", depth, color, dst, []*arbaso.Indi{list[0], list[len(list)-1]}))
				break
			}
			autoDst := dst == ""
			if autoDst {
				dst, err = tempSVGFile("rosegraph")
				if err != nil {
					return
				}
			}
			a, b := list[0], list[len(list)-1]
			svg := arbaso.RoseGraphSVG(a, b, depth, tmpl, boxW, boxH, font, color, bg, style, title, subtitle, arbaso.ParsePageRatio(ratio), nil)
			if svg == "" {
				err = fmt.Errorf("rosegraph: no common ancestor found between %s and %s within %d generations", a.FullName(), b.FullName(), depth)
				return
			}
			err = os.WriteFile(dst, []byte(svg), 0644)
			if err != nil {
				return
			}
			fmt.Println(dst)
		case "trunkgraph":
			if len(list) < 2 {
				err = fmt.Errorf("trunkgraph: need at least 2 selected individuals")
				return
			}
			var depth int
			depth, err = intOption(cargs, "trunkgraph", "depth", 40)
			if err != nil {
				return
			}
			font, boxW, boxH := 0, 0, 0
			tmpl, dst, bg, style, ratio := "", "", "", "", ""
			color, title, subtitle := "", "", ""
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					continue
				}
				switch key {
				case "depth":
					// already handled above
				case "font":
					font, err = strconv.Atoi(val)
				case "boxw":
					boxW, err = strconv.Atoi(val)
				case "boxh":
					boxH, err = strconv.Atoi(val)
				case "tmpl":
					tmpl = val
				case "o":
					dst = val
				case "bg":
					bg = val
				case "style":
					style = val
				case "color":
					color = val
				case "title":
					title = val
				case "subtitle":
					subtitle = val
				case "ratio":
					ratio = val
				default:
					err = fmt.Errorf("trunkgraph: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			err = validateColorMode("trunkgraph", color)
			if err != nil {
				return
			}
			if dryRunFlag {
				fmt.Println(dryRunSummary("trunkgraph", depth, color, dst, []*arbaso.Indi{list[0], list[len(list)-1]}))
				break
			}
			autoDst := dst == ""
			if autoDst {
				dst, err = tempSVGFile("trunkgraph")
				if err != nil {
					return
				}
			}
			a, b := list[0], list[len(list)-1]
			svg := arbaso.TrunkGraphSVG(a, b, depth, tmpl, boxW, boxH, font, color, bg, style, title, subtitle, arbaso.ParsePageRatio(ratio), nil)
			if svg == "" {
				err = fmt.Errorf("trunkgraph: no common ancestor found between %s and %s within %d generations", a.FullName(), b.FullName(), depth)
				return
			}
			err = os.WriteFile(dst, []byte(svg), 0644)
			if err != nil {
				return
			}
			fmt.Println(dst)
		case "researchfile":
			if len(list) == 0 {
				err = fmt.Errorf("researchfile: no individual selected")
				return
			}
			var depth int
			depth, err = intOption(cargs, "researchfile", "depth", 7)
			if err != nil {
				return
			}
			dst := rFlag
			prune := false
			for _, c := range cargs {
				if c == "" {
					continue
				}
				key, val, hasKey := strings.Cut(c, "=")
				if !hasKey {
					continue
				}
				switch key {
				case "depth":
					// already handled above
				case "o":
					dst = val
				case "prune":
					prune, err = strconv.ParseBool(val)
				default:
					err = fmt.Errorf("researchfile: unknown key: %q", key)
				}
				if err != nil {
					return
				}
			}
			if dst == "" {
				err = fmt.Errorf("researchfile: missing o=FILE argument")
				return
			}
			if dryRunFlag {
				fmt.Printf("[dry-run] researchfile: would (re)generate %d generations for %d individual(s) (%s) to %s (prune=%v)\n",
					depth, len(list), joinIndiNames(list), dst, prune)
				break
			}
			var removed []string
			removed, err = calculator.GenerateIgnoreFile(list, depth, dst, prune)
			if err != nil {
				return
			}
			if len(removed) > 0 {
				fmt.Printf("researchfile: pruned %d stale entries (no longer in the GEDCOM): %s\n",
					len(removed), strings.Join(removed, ", "))
			}
		case "familysearch":
			if dryRunFlag {
				fmt.Printf("[dry-run] familysearch: would download/update a GEDCOM file (args: %s)\n", strings.Join(cargs, ","))
				break
			}
			err = runFamilysearch(cargs, cFlag)
			if err != nil {
				return
			}
		case "aliases":
			names := make([]string, 0, len(calculator.Aliases))
			for name := range calculator.Aliases {
				names = append(names, name)
			}
			sort.Strings(names)
			if len(names) == 0 {
				fmt.Println("No aliases defined (see \"Aliases\" in the config file).")
				break
			}
			for _, name := range names {
				id := calculator.Aliases[name]
				desc := ""
				if indi, e := gedcom.Indi(id); e == nil && indi != nil {
					desc = " (" + indi.Short("") + ")"
				}
				fmt.Printf("%s = %s%s\n", name, id, desc)
			}
		case "audit":
			if err = runAudit(gedcom, list, cargs); err != nil {
				return
			}
		case "help":
			fmt.Println("Warning codes:")
			for n := 1; ; n++ {
				name, ok := arbaso.WarningNames[n]
				if !ok {
					break
				}
				fmt.Printf("  [%d] %s\n", n, name)
			}
			fmt.Println("Research codes:")
			for n := 1; ; n++ {
				name, ok := arbaso.ResearchNames[n]
				if !ok {
					break
				}
				fmt.Printf("  [%d] %s\n", n, name)
			}
		default:
			err = fmt.Errorf("unknown operation: %q", cmd)
			return
		}
	}
}

func bashCompletionWords() string {
	// Top-level flags (see the hand-rolled parser in main(), above)
	// first, then every operation name (":"-suffixed, since they all
	// take a "key=val,..." argument, except "help" which doesn't).
	words := []string{
		"-h", "--help", "-i", "--input", "-c", "--config", "-r", "--research",
		"--dry-run", "--bash-completion",
	}
	for _, name := range operationNames {
		if name == "help" {
			words = append(words, name)
			continue
		}
		words = append(words, name+":")
	}
	return strings.Join(words, " ")
}

// intOption returns the integer value of key=N among cargs, falling
// back to the first bare (non "key=value") argument found in cargs
// (the traditional positional DEPTH-style argument), and finally to
// def if neither is present. An explicit key=N always wins over a
// bare positional value, regardless of which comes first in cargs.
func intOption(cargs []string, opName, key string, def int) (int, error) {
	val := def
	haveKey := false
	bareIdx := -1
	for i, c := range cargs {
		if c == "" {
			continue
		}
		k, v, hasKey := strings.Cut(c, "=")
		if !hasKey {
			if bareIdx == -1 {
				bareIdx = i
			}
			continue
		}
		if k == key {
			n, err := strconv.Atoi(v)
			if err != nil {
				return 0, fmt.Errorf("%s: invalid %s: %q", opName, key, v)
			}
			val = n
			haveKey = true
		}
	}
	if !haveKey && bareIdx != -1 {
		n, err := strconv.Atoi(cargs[bareIdx])
		if err != nil {
			return 0, fmt.Errorf("%s: invalid %s: %q", opName, key, cargs[bareIdx])
		}
		val = n
	}
	return val, nil
}

// validColorModes lists the color modes understood by wedgeFill
// (svg.go), used both by fan/pedigree/rosegraph/trunkgraph charts.
func validColorModes() []string {
	return []string{
		"town", "province", "country", "sources", "siblings",
		"children", "marriage", "warnings", "research", "gender",
		"inbreeding",
	}
}

// validateColorMode returns a clear error (with a "did you mean"
// suggestion when a close match exists) if mode is a non-empty
// string that isn't one of validColorModes(). An empty mode is
// always accepted (meaning "no coloring").
func validateColorMode(op, mode string) error {
	if mode == "" {
		return nil
	}
	modes := validColorModes()
	for _, m := range modes {
		if m == mode {
			return nil
		}
	}
	suggestion := closestOption(mode, modes, 3)
	if suggestion != "" {
		return fmt.Errorf("%s: unknown color mode %q: did you mean %q? (valid modes: %s)",
			op, mode, suggestion, strings.Join(modes, ", "))
	}
	return fmt.Errorf("%s: unknown color mode %q (valid modes: %s)", op, mode, strings.Join(modes, ", "))
}

// closestOption returns the option in options with the smallest
// Levenshtein distance to s, as long as that distance is <= maxDist,
// or "" if no option is close enough.
func closestOption(s string, options []string, maxDist int) string {
	best := ""
	bestDist := maxDist + 1
	for _, o := range options {
		d := levenshtein(s, o)
		if d < bestDist {
			bestDist = d
			best = o
		}
	}
	return best
}

// levenshtein computes the classic edit distance between a and b.
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	dp := make([]int, lb+1)
	for j := range dp {
		dp[j] = j
	}
	for i := 1; i <= la; i++ {
		prev := dp[0]
		dp[0] = i
		for j := 1; j <= lb; j++ {
			tmp := dp[j]
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			dp[j] = min3(dp[j]+1, dp[j-1]+1, prev+cost)
			prev = tmp
		}
	}
	return dp[lb]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

func isSearchKey(key string) bool {
	switch key {
	case "name", "surname", "birth", "death":
		return true
	default:
		return false
	}
}

func parseSearch(cargs []string) (s arbaso.IndiSearch, err error) {
	for _, c := range cargs {
		key, val, hasEq := strings.Cut(c, "=")
		switch key {
		case "name":
			if !hasEq || val == "" {
				err = fmt.Errorf("search: name: missing regex")
				return
			}
			s.FirstNamesRgx = val
		case "surname":
			if !hasEq || val == "" {
				err = fmt.Errorf("search: surname: missing regex")
				return
			}
			s.LastNamesRgx = val
		case "birth":
			s.Birth, err = parseDatePlaceSearch(strings.Split(val, ":"))
			if err != nil {
				return
			}
		case "death":
			s.Death, err = parseDatePlaceSearch(strings.Split(val, ":"))
			if err != nil {
				return
			}
		default:
			err = fmt.Errorf("search: unknown key: %q", key)
			return
		}
	}
	return
}

func parseDatePlaceSearch(parts []string) (d arbaso.DatePlaceSearch, err error) {
	if len(parts) >= 1 && parts[0] != "" {
		d.YearStart, err = strconv.Atoi(parts[0])
		if err != nil {
			err = fmt.Errorf("search: invalid year: %q", parts[0])
			return
		}
	}
	if len(parts) >= 2 && parts[1] != "" {
		d.YearEnd, err = strconv.Atoi(parts[1])
		if err != nil {
			err = fmt.Errorf("search: invalid year: %q", parts[1])
			return
		}
	}
	if len(parts) >= 3 {
		d.PlaceRgx = parts[2]
	}
	return
}
