package arbaso

import (
	"os"
	"regexp"
)

// templateRe matches placeholders of the form %KEY_FIELD%, eg.
// %S1_name1%, %FMFF_date%, %F_place-name%, %SELF_name2%. KEY is a
// Tree key (see GetTree: F/M ancestors, C1/C2/... children,
// S1/S2/... siblings, or the literal SELF for the individual
// itself). FIELD is one of (all style-shrunk, like Summary/Short):
//   - name1       first names
//   - name2       last names
//   - name        first names + last names
//   - date        birth-death years
//   - place-name, place  birth town
//   - date_place  birth years + town (same as Indi.BirthDeathPlace)
var templateRe = regexp.MustCompile(`%([A-Z0-9]+)_(name1|name2|name|date_place|date|place-name|place)%`)

// ExpandTemplate replaces every %KEY_FIELD% placeholder found in
// content using the individuals present in t (as built by
// Indi.GetTree). Placeholders whose KEY is not present in t, or
// whose FIELD is unknown, are replaced with the empty string.
func ExpandTemplate(content string, t Tree) (out string) {
	out = templateRe.ReplaceAllStringFunc(content, func(m string) string {
		sub := templateRe.FindStringSubmatch(m)
		key, field := sub[1], sub[2]
		if key == "SELF" {
			key = ""
		}
		indi, ok := t[key]
		if !ok || indi == nil {
			return ""
		}
		switch field {
		case "name1":
			return indi.FirstNames()
		case "name2":
			return indi.LastNames()
		case "name":
			return indi.FullName()
		case "date":
			return indi.BirthDeath()
		case "place-name", "place":
			return indi.Birth().Town()
		case "date_place":
			return indi.BirthDeathPlace()
		default:
			return ""
		}
	})
	return
}

// ExpandTemplateFile reads the template at srcFile, expands its
// %KEY_FIELD% placeholders using t (see ExpandTemplate) and writes
// the result to dstFile.
func ExpandTemplateFile(srcFile, dstFile string, t Tree) (err error) {
	var data []byte
	data, err = os.ReadFile(srcFile)
	if err != nil {
		return
	}
	out := ExpandTemplate(string(data), t)
	err = os.WriteFile(dstFile, []byte(out), 0644)
	return
}
