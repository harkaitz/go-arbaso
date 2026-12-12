package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/harkaitz/go-arbaso"
)

// defaultGedFile returns the GEDCOM file path used by this tool when no
// explicit file is given: the value of $ARBASO_GEDFILE, the "GedFile"
// field of the given configuration file (if any), or
// ~/.config/arbaso/arbaso.ged otherwise.
func defaultGedFile(configFile string) string {
	if v := os.Getenv("ARBASO_GEDFILE"); v != "" {
		return v
	}
	if g := configGedFile(configFile); g != "" {
		return g
	}
	return filepath.Join(configDir(), "arbaso.ged")
}

// gedFileConfig holds the top-level "GedFile" field of the shared
// arbaso.json configuration file.
type gedFileConfig struct {
	GedFile string `json:"GedFile"`
}

// configGedFile reads the "GedFile" field from configFile (a missing file,
// unreadable/invalid JSON, or an unset/empty field are not errors here:
// they simply yield ""). A relative path is resolved relative to the
// configuration file's own directory.
func configGedFile(configFile string) string {
	if configFile == "" {
		return ""
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		return ""
	}
	var c gedFileConfig
	if err := json.Unmarshal(arbaso.StripJSONComments(data), &c); err != nil {
		return ""
	}
	if c.GedFile == "" {
		return ""
	}
	if !filepath.IsAbs(c.GedFile) {
		return filepath.Join(filepath.Dir(configFile), c.GedFile)
	}
	return c.GedFile
}

// defaultConfigFile returns the configuration file path used by this tool
// when no explicit file is given: the value of $ARBASO_CONFIG, or
// ~/.config/arbaso/arbaso.json otherwise.
func defaultConfigFile() string {
	if v := os.Getenv("ARBASO_CONFIG"); v != "" {
		return v
	}
	return filepath.Join(configDir(), "arbaso.json")
}

// defaultResearchFile returns the research/ignore file path used by
// this tool when no explicit file is given: the value of
// $ARBASO_RESEARCH, or ~/.config/arbaso/research.csv otherwise.
func defaultResearchFile() string {
	if v := os.Getenv("ARBASO_RESEARCH"); v != "" {
		return v
	}
	return filepath.Join(configDir(), "research.csv")
}

func configDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".config", "arbaso")
}

// joinIndiNames returns a comma-separated "Short()" description of
// each individual in list, used by dry-run summaries.
func joinIndiNames(list []*arbaso.Indi) string {
	names := make([]string, 0, len(list))
	for _, indi := range list {
		names = append(names, strings.TrimSpace(indi.Short("")))
	}
	return strings.Join(names, ", ")
}

// dryRunSummary formats the one-line "[dry-run] ..." message printed
// instead of actually rendering a chart, when --dry-run is set.
func dryRunSummary(op string, depth int, color string, dst string, list []*arbaso.Indi) string {
	names := make([]string, 0, len(list))
	for _, indi := range list {
		names = append(names, strings.TrimSpace(indi.Short("")))
	}
	dstDesc := dst
	if dstDesc == "" {
		dstDesc = "an auto-generated temp file (o= is unset)"
	}
	colorDesc := ""
	if color != "" {
		colorDesc = fmt.Sprintf(" with color=%s", color)
	}
	return fmt.Sprintf("[dry-run] %s: would render %d generations for %d individual(s) (%s)%s to %s",
		op, depth, len(list), strings.Join(names, ", "), colorDesc, dstDesc)
}

// tempSVGFile creates a new empty temporary ".svg" file (named
// "arbaso-PREFIX-*.svg" under the OS temp dir) and returns its path,
// closing the file immediately: callers just overwrite it afterwards.
// Used by "fan"/"pedigree" when no o=DST was given, so the operation
// still succeeds and the generated path is printed instead.
func tempSVGFile(prefix string) (path string, err error) {
	f, err := os.CreateTemp("", "arbaso-"+prefix+"-*.svg")
	if err != nil {
		return
	}
	path = f.Name()
	err = f.Close()
	return
}
