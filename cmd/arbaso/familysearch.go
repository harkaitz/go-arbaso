package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/harkaitz/go-arbaso"
)

// familysearchHelpExtra documents the "familysearch" operation; see the
// arbaso(1) manpage ("THE familysearch OPERATION" section) for the full
// list of key=val arguments and the config file fallback rules.
const familysearchHelpExtra string = `
See the arbaso(1) manpage, section "THE familysearch OPERATION", for
the full list of familysearch:KEY=VAL,... arguments.
`

// fsConfig holds the "FamilySearch" section of the shared arbaso.json
// configuration file.
type fsConfig struct {
	FamilySearch struct {
		Username       string   `json:"Username"`
		Password       string   `json:"Password"`
		ClientID       string   `json:"ClientID"`
		RedirectURI    string   `json:"RedirectURI"`
		Individuals    []string `json:"Individuals"`
		Files          []string `json:"Files"`
		Ascend         int      `json:"Ascend"`
		Descend        int      `json:"Descend"`
		Siblings       bool     `json:"Siblings"`
		Marriage       bool     `json:"Marriage"`
		PhotosDir      string   `json:"PhotosDir"`
		NoPhotos       bool     `json:"NoPhotos"`
		Notes          bool     `json:"Notes"`
		NotesCacheFile string   `json:"NotesCacheFile"`
		Concurrency    int      `json:"Concurrency"`
		MinRequestMs   int      `json:"MinRequestMs"`
	} `json:"FamilySearch"`
}

// loadFile reads and parses filename into c. Missing files are not an
// error: c is simply left with its zero value.
func (c *fsConfig) loadFile(filename string) (err error) {
	data, e := os.ReadFile(filename)
	if e != nil {
		if os.IsNotExist(e) {
			return nil
		}
		err = e
		return
	}
	err = json.Unmarshal(arbaso.StripJSONComments(data), c)
	return
}

func promptLine(prompt string) string {
	fmt.Fprint(os.Stderr, prompt)
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	return strings.TrimSpace(line)
}

// runFamilysearch implements the "familysearch" operation: it downloads a
// family tree from FamilySearch and writes it in GEDCOM format. cargs is
// the comma-split key=val list following "familysearch:" on the command
// line, same as every other operation. defaultConfig is the top-level
// -c/$ARBASO_CONFIG configuration file already resolved by main(); it is
// used as the fallback when this operation's own "c=FILE" isn't given,
// so eg. "arbaso -c FILE.json familysearch" picks up FILE.json instead of
// silently falling back to $ARBASO_CONFIG/~/.config/arbaso/arbaso.json.
func runFamilysearch(cargs []string, defaultConfig string) (err error) {
	var username, password, individuals, files, outfile, configFile string
	var clientID, redirectURI string
	var photosDir string
	var notesCacheFile string
	var stepsArg string
	ascend, descend, timeout := 4, 0, 60
	concurrency, minRequestMs := 0, 0
	noSources := true
	noPhotos := false
	var noPhotosSet bool
	var marriage, siblings, verbose, notes bool

	for _, c := range cargs {
		if c == "" {
			continue
		}
		key, val, hasKey := strings.Cut(c, "=")
		if !hasKey {
			err = fmt.Errorf("familysearch: expected key=val, got: %q", c)
			return
		}
		switch key {
		case "u":
			username = val
		case "p":
			password = val
		case "i":
			individuals = val
		case "f":
			files = val
		case "a":
			ascend, err = strconv.Atoi(val)
		case "d":
			descend, err = strconv.Atoi(val)
		case "s":
			siblings, err = strconv.ParseBool(val)
		case "m":
			marriage, err = strconv.ParseBool(val)
		case "nosources":
			noSources, err = strconv.ParseBool(val)
		case "nophotos":
			noPhotos, err = strconv.ParseBool(val)
			noPhotosSet = true
		case "notes":
			notes, err = strconv.ParseBool(val)
		case "notescache":
			notesCacheFile = val
		case "steps":
			stepsArg = val
		case "concurrency":
			concurrency, err = strconv.Atoi(val)
		case "minrequestms":
			minRequestMs, err = strconv.Atoi(val)
		case "o":
			outfile = val
		case "t":
			timeout, err = strconv.Atoi(val)
		case "v":
			verbose, err = strconv.ParseBool(val)
		case "clientid":
			clientID = val
		case "redirecturi":
			redirectURI = val
		case "c":
			configFile = val
		default:
			err = fmt.Errorf("familysearch: unknown key: %q", key)
		}
		if err != nil {
			return
		}
	}

	// Load defaults from the shared config file (missing file is fine).
	// Precedence: this operation's own "c=FILE" argument, then the
	// top-level -c/--config flag (already resolved by main(), passed in
	// as defaultConfig), then $ARBASO_CONFIG/the built-in default path.
	if configFile == "" {
		configFile = defaultConfig
	}
	if configFile == "" {
		configFile = defaultConfigFile()
	}
	var cfg fsConfig
	if err = cfg.loadFile(configFile); err != nil {
		return
	}
	fsCfg := cfg.FamilySearch

	if username == "" {
		username = fsCfg.Username
	}
	if password == "" {
		password = fsCfg.Password
	}
	if individuals == "" && len(fsCfg.Individuals) > 0 {
		individuals = strings.Join(fsCfg.Individuals, ";")
	}
	if files == "" && len(fsCfg.Files) > 0 {
		files = strings.Join(fsCfg.Files, ";")
	}
	if ascend == 4 && fsCfg.Ascend != 0 {
		ascend = fsCfg.Ascend
	}
	if descend == 0 {
		descend = fsCfg.Descend
	}
	if !siblings {
		siblings = fsCfg.Siblings
	}
	if !marriage {
		marriage = fsCfg.Marriage
	}
	if !notes {
		notes = fsCfg.Notes
	}
	if notesCacheFile == "" {
		notesCacheFile = fsCfg.NotesCacheFile
	}
	if clientID == "" {
		clientID = fsCfg.ClientID
	}
	if redirectURI == "" {
		redirectURI = fsCfg.RedirectURI
	}
	if photosDir == "" {
		photosDir = fsCfg.PhotosDir
	}
	if !noPhotosSet {
		noPhotos = fsCfg.NoPhotos
	}
	if outfile == "" {
		outfile = defaultGedFile(configFile)
	}
	if photosDir == "" {
		// Default even when noPhotos is set: FetchPortraits still needs
		// a directory to check for already-cached portraits (see the
		// "download" parameter in FetchPortraits/runFamilysearch's call
		// below), so nophotos=true doesn't also throw away portraits
		// already fetched in a past run.
		photosDir = filepath.Join(filepath.Dir(outfile), "photos")
	}

	// steps=start,ascend,descend,siblings,marriage,sources,notes,photos
	// selects exactly which of the normal pipeline phases run; an empty
	// steps= (the default) runs all of them, same as before this option
	// existed. Unknown step names are rejected so typos are caught.
	allSteps := []string{"start", "ascend", "descend", "siblings", "marriage", "sources", "notes", "photos"}
	runStep := map[string]bool{}
	for _, s := range allSteps {
		runStep[s] = true
	}
	if stepsArg != "" {
		for _, s := range allSteps {
			runStep[s] = false
		}
		for _, s := range strings.Split(stepsArg, ";") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			found := false
			for _, a := range allSteps {
				if s == a {
					found = true
					break
				}
			}
			if !found {
				err = fmt.Errorf("familysearch: unknown step: %q (valid: %s)", s, strings.Join(allSteps, ", "))
				return
			}
			runStep[s] = true
		}
	}

	if username == "" {
		username = promptLine("Enter FamilySearch username: ")
	}
	if password == "" {
		password = promptLine("Enter FamilySearch password: ")
	}

	fmt.Fprintln(os.Stderr, "Login to FamilySearch...")
	var session *arbaso.FSSession
	session, err = arbaso.NewFSSession(username, password, clientID, redirectURI, verbose, time.Duration(timeout)*time.Second)
	if err != nil {
		return
	}
	if session.Fid == "" {
		err = fmt.Errorf("could not retrieve current user, login probably failed")
		return
	}
	session.SetConcurrency(concurrency)
	if minRequestMs > 0 {
		session.SetMinRequestInterval(time.Duration(minRequestMs) * time.Millisecond)
	}

	tree := arbaso.NewFSTree(session)

	if files != "" {
		configDir := filepath.Dir(configFile)
		for _, f := range strings.Split(files, ";") {
			f = strings.TrimSpace(f)
			if f == "" {
				continue
			}
			if !filepath.IsAbs(f) {
				f = filepath.Join(configDir, f)
			}
			fmt.Fprintf(os.Stderr, "Merging %s...\n", f)
			if err = tree.MergeGedcomFile(f); err != nil {
				return
			}
		}
	}

	var start []string
	if individuals != "" {
		for _, id := range strings.Split(individuals, ";") {
			id = strings.TrimSpace(id)
			if id != "" {
				start = append(start, id)
			}
		}
	} else {
		start = []string{session.Fid}
	}

	if runStep["start"] {
		fmt.Fprintln(os.Stderr, "Downloading starting individuals...")
		if err = tree.AddIndis(start); err != nil {
			return
		}
	}

	if runStep["ascend"] {
		todo := map[string]bool{}
		for _, fid := range start {
			todo[fid] = true
		}
		done := map[string]bool{}
		for i := 0; i < ascend; i++ {
			if len(todo) == 0 {
				break
			}
			for fid := range todo {
				done[fid] = true
			}
			fmt.Fprintf(os.Stderr, "Downloading %d. of generations of ancestors...\n", i+1)
			var added map[string]bool
			added, err = tree.AddParents(todo)
			if err != nil {
				return
			}
			todo = map[string]bool{}
			for fid := range added {
				if !done[fid] {
					todo[fid] = true
				}
			}
		}
	}

	// Siblings: for every individual currently in the tree (the whole
	// ascended lineage built above, not just the starting ones), fetch
	// their parents' other children. Since the ascend loop has already
	// walked the whole line of ancestors, this single pass brings in,
	// starting from one individual: their own children, their brothers
	// and sisters, their parents' siblings (uncles/aunts), their
	// grandparents' siblings, and so on up the tree.
	if siblings && runStep["siblings"] {
		fmt.Fprintln(os.Stderr, "Downloading siblings...")
		all := map[string]bool{}
		for _, fid := range tree.AllFids() {
			all[fid] = true
		}
		if _, err = tree.AddChildren(all); err != nil {
			return
		}
	}

	// Descend: like ascend, this walks the whole tree built so far (not
	// just the starting individuals), so descendants are fetched from
	// every ancestor (and sibling) reached above too, not only from the
	// starting points.
	if runStep["descend"] {
		todo := map[string]bool{}
		for _, fid := range tree.AllFids() {
			todo[fid] = true
		}
		done := map[string]bool{}
		for i := 0; i < descend; i++ {
			if len(todo) == 0 {
				break
			}
			for fid := range todo {
				done[fid] = true
			}
			fmt.Fprintf(os.Stderr, "Downloading %d. of generations of descendants...\n", i+1)
			var added map[string]bool
			added, err = tree.AddChildren(todo)
			if err != nil {
				return
			}
			todo = map[string]bool{}
			for fid := range added {
				if !done[fid] {
					todo[fid] = true
				}
			}
		}
	}

	if marriage && runStep["marriage"] {
		fmt.Fprintln(os.Stderr, "Downloading spouses and marriage information...")
		all := map[string]bool{}
		for _, fid := range tree.AllFids() {
			all[fid] = true
		}
		if err = tree.AddSpouses(all); err != nil {
			return
		}
	}

	if !noSources && runStep["sources"] {
		fmt.Fprintln(os.Stderr, "Downloading sources...")
		if err = tree.AddSources(); err != nil {
			return
		}
	}

	if notes && runStep["notes"] {
		fmt.Fprintln(os.Stderr, "Downloading notes...")
		if notesCacheFile == "" {
			notesCacheFile = filepath.Join(configDir(), "notes_cache.json")
		}
		if err = tree.AddNotes(notesCacheFile); err != nil {
			return
		}
	}

	if runStep["photos"] && photosDir != "" {
		if !noPhotos {
			fmt.Fprintln(os.Stderr, "Downloading portraits...")
		} else {
			fmt.Fprintln(os.Stderr, "Checking for already-cached portraits (nophotos=true, not downloading)...")
		}
		gedDir, e := filepath.Abs(filepath.Dir(outfile))
		if e != nil {
			gedDir = filepath.Dir(outfile)
		}
		absPhotosDir, e := filepath.Abs(photosDir)
		if e != nil {
			absPhotosDir = photosDir
		}
		// Use a relative path only if photosDir actually lives under the
		// GEDCOM file's own directory; otherwise referencing it with
		// "../.." components would be fragile, so fall back to an
		// absolute path instead.
		linkDir := absPhotosDir
		if rel, e := filepath.Rel(gedDir, absPhotosDir); e == nil && !strings.HasPrefix(rel, "..") {
			linkDir = rel
		}
		if err = tree.FetchPortraits(photosDir, linkDir, !noPhotos); err != nil {
			return
		}
	}

	tree.ResetNum()

	out := os.Stdout
	if outfile != "" && outfile != "-" {
		if dir := filepath.Dir(outfile); dir != "" && dir != "." {
			if e := os.MkdirAll(dir, 0755); e != nil {
				err = e
				return
			}
		}
		out, err = os.Create(outfile)
		if err != nil {
			return
		}
		defer out.Close()
	}
	arbaso.GedcomPrint(out, tree, session.DisplayName, session.Lang)

	fmt.Fprintf(
		os.Stderr,
		"Downloaded %d individuals and %d families.\n",
		tree.NumIndividuals(), tree.NumFamilies(),
	)
	return
}
