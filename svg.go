package arbaso

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// bgMimeForPath returns the MIME type svgBackgroundImage should embed
// path's contents as, based on its extension ("" for anything not a
// recognized .jpg/.jpeg/.png).
func bgMimeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	}
	return ""
}

// svgBackgroundImageBytes base64-encodes data (raw .jpg/.jpeg/.png
// bytes, already known to be of the given mime type) and returns a
// <clipPath>-clipped <image> element covering the full canvas height
// (width x height), suitable for inserting right after the canvas's
// own background <rect> (so it draws on top of it, behind everything
// else). The image is scaled to exactly fill height (vertical fit,
// data's own aspect ratio preserved) and horizontally centered; an
// explicit <clipPath> (rather than relying on the SVG root element's
// own default overflow:hidden, which not every renderer/embedding
// context honors, eg. some <img>/inline-HTML usages) then crops
// whatever spills past the canvas's own left/right edges when data's
// aspect ratio is wider than width/height, so the image never
// actually grows the chart's own bounds. opacity (0-1) sets the
// image's own opacity, letting the chart's content remain legible on
// top of a busy background; <= 0 or > 1 defaults to fully opaque (1).
// Returns "" (and logs nothing) when data is empty or isn't decodable
// as an image, so a bad background value just silently falls back to
// the plain white background rather than aborting the whole chart.
func svgBackgroundImageBytes(data []byte, mime string, width, height, opacity float64) string {
	if len(data) == 0 || mime == "" {
		return ""
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return ""
	}
	if opacity <= 0 || opacity > 1 {
		opacity = 1
	}
	drawW := height * float64(cfg.Width) / float64(cfg.Height)
	x := (width - drawW) / 2
	encoded := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	fmt.Fprintf(&b, `<clipPath id="bgClip"><rect x="0" y="0" width="%.1f" height="%.1f"/></clipPath>`+"\n", width, height)
	fmt.Fprintf(&b, `<image x="%.1f" y="0" width="%.1f" height="%.1f" opacity="%.2f" clip-path="url(#bgClip)" href="data:%s;base64,%s"/>`+"\n",
		x, drawW, height, opacity, mime, encoded)
	return b.String()
}

// svgBackgroundImage reads path (a .jpg/.jpeg or .png file) and
// renders it as a full-height, left/right-cropped background image
// via svgBackgroundImageBytes (see there for the fit/clipping/opacity
// behavior). Returns "" when path is blank, unreadable, or not a
// recognized image type.
func svgBackgroundImage(path string, width, height, opacity float64) string {
	if path == "" {
		return ""
	}
	mime := bgMimeForPath(path)
	if mime == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return svgBackgroundImageBytes(data, mime, width, height, opacity)
}

// resolveBG turns bg (a "bg=" CLI/caller value) plus its own
// defaultBytes/defaultMime (the package's embedded default background
// for this particular chart type, see embed.go) into the background
// markup FanSVG/PedigreeSVG should insert: bg == "" uses the default
// embedded image, bg == "none" disables any background entirely, and
// any other value is treated as a file path (see svgBackgroundImage).
// opacity is forwarded as-is to svgBackgroundImageBytes/
// svgBackgroundImage (see there).
func resolveBG(bg string, defaultBytes []byte, defaultMime string, width, height, opacity float64) string {
	switch bg {
	case "":
		return svgBackgroundImageBytes(defaultBytes, defaultMime, width, height, opacity)
	case "none":
		return ""
	default:
		return svgBackgroundImage(bg, width, height, opacity)
	}
}


// svgDefaultPageRatio is landscape A4 (297:210mm), the default page
// ratio every report chart (FanSVG/PedigreeSVG/RoseGraphSVG) is
// padded to fit, see fitSVGToRatio.
const svgDefaultPageRatio = 297.0 / 210.0

// ParsePageRatio turns a "ratio=" CLI/caller value into a width/height
// ratio for fitSVGToRatio: "" (the default) is landscape A4
// (svgDefaultPageRatio); "portrait" is portrait A4 (its reciprocal);
// "none" disables fitting entirely (0, see fitSVGToRatio); anything
// else is parsed as a bare "W:H" or "W/H" ratio (eg. "4:3", "1.33"),
// falling back to the landscape A4 default on a malformed value
// rather than erroring the whole chart out.
func ParsePageRatio(s string) float64 {
	switch s {
	case "":
		return svgDefaultPageRatio
	case "none":
		return 0
	case "portrait":
		return 210.0 / 297.0
	}
	s = strings.ReplaceAll(s, ":", "/")
	if w, h, ok := strings.Cut(s, "/"); ok {
		var wf, hf float64
		if _, err := fmt.Sscanf(w, "%f", &wf); err == nil {
			if _, err := fmt.Sscanf(h, "%f", &hf); err == nil && hf > 0 && wf > 0 {
				return wf / hf
			}
		}
		return svgDefaultPageRatio
	}
	var r float64
	if _, err := fmt.Sscanf(s, "%f", &r); err == nil && r > 0 {
		return r
	}
	return svgDefaultPageRatio
}

// fitSVGToRatio pads svg (a full, self-contained SVG document whose
// first line's own viewBox says "0 0 W H") so its final canvas
// matches the given width/height ratio (eg. landscape A4's 297:210
// by default, see svgDefaultPageRatio/ParsePageRatio), centering the
// original, unmodified chart within it — like matting a photo within
// a slightly larger frame, rather than resizing/distorting the chart
// itself to fit. Unlike a plain white margin, the newly added strip
// (above/below or left/right of the original chart, whichever the
// ratio needs) is itself filled with the very same background image
// the chart's own bg/defaultBG/defaultMime would use (see
// resolveBG), scaled to cover the *entire* new, larger canvas rather
// than just the original chart's own bounds — so the background
// visibly stretches to fill the whole page (vertically especially,
// since most charts end up padded top/bottom to reach landscape A4's
// width), cropping whatever spills past the left/right edges without
// hesitation (see svgBackgroundImageBytes) rather than leaving bare
// white bars around a smaller background. The original chart is then
// drawn on top, already opaque over its own portion of that same
// background. ratio <= 0 (see ParsePageRatio's "none") disables this
// entirely, returning svg unchanged; so does a viewBox that can't be
// parsed, or one that already matches the requested ratio closely
// enough that no padding would be visible anyway.
func fitSVGToRatio(svg string, ratio float64, bg string, defaultBG []byte, defaultMime string) string {
	if ratio <= 0 {
		return svg
	}
	marker := `viewBox="0 0 `
	idx := strings.Index(svg, marker)
	if idx < 0 {
		return svg
	}
	rest := svg[idx+len(marker):]
	var w, h float64
	if n, err := fmt.Sscanf(rest, "%f %f", &w, &h); err != nil || n != 2 || w <= 0 || h <= 0 {
		return svg
	}

	canvasW, canvasH := w, h
	offsetX, offsetY := 0.0, 0.0
	const epsilon = 0.01
	cur := w / h
	switch {
	case cur < ratio-epsilon:
		canvasW = h * ratio
		offsetX = (canvasW - w) / 2
	case cur > ratio+epsilon:
		canvasH = w / ratio
		offsetY = (canvasH - h) / 2
	default:
		return svg
	}

	openEnd := strings.Index(svg, ">")
	if openEnd < 0 {
		return svg
	}
	inner := strings.TrimSuffix(strings.TrimRight(svg[openEnd+1:], "\n"), "</svg>")

	// The original chart's very first line is always its own solid,
	// fully opaque "<rect .../> fill="white"" background (every
	// FanSVG/PedigreeSVG/RoseGraphSVG draws it immediately after
	// their own <svg> opening tag, before resolveBG). Once padded,
	// that rect would sit squarely on top of, and completely hide,
	// the new full-page background underneath it everywhere the
	// chart doesn't itself draw something opaque (eg. a fan chart's
	// own corners outside its circle, or the gaps around an
	// hourglass pedigree) — a glaring white box floating over an
	// otherwise textured page. Dropping it here lets the new
	// full-page rect/background (drawn below) show through there
	// instead, exactly as it does in the surrounding margin.
	inner = strings.TrimPrefix(inner, "\n")
	if nl := strings.Index(inner, "\n"); nl >= 0 {
		inner = inner[nl+1:]
	}

	// The original chart also drew its own background image (via
	// resolveBG), sized to its own, smaller canvas. Now that the
	// padded canvas gets a full-page background of its own (see
	// below), that original, smaller copy would just sit duplicated
	// (and visibly seamed/misaligned) underneath it, so it's stripped
	// out here too: it's always exactly two lines, a "<clipPath
	// id=\"bgClip\">...</clipPath>" followed by the "<image .../>"
	// that references it (see svgBackgroundImageBytes).
	const bgMarker = `<clipPath id="bgClip">`
	if i0 := strings.Index(inner, bgMarker); i0 >= 0 {
		if nl1 := strings.Index(inner[i0:], "\n"); nl1 >= 0 {
			after := i0 + nl1 + 1
			if nl2 := strings.Index(inner[after:], "\n"); nl2 >= 0 {
				inner = inner[:i0] + inner[after+nl2+1:]
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.1f %.1f" font-family="sans-serif">`+"\n", canvasW, canvasH)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="white"/>`+"\n", canvasW, canvasH)
	b.WriteString(resolveBG(bg, defaultBG, defaultMime, canvasW, canvasH, 1))
	fmt.Fprintf(&b, `<g transform="translate(%.1f,%.1f)">`+"\n", offsetX, offsetY)
	b.WriteString(inner)
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}


// svgEscape escapes XML special characters for safe embedding in SVG
// text content.
func svgEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)

}

// LinkFunc builds the URL an individual's drawn SVG element should
// link out to, or "" to draw that element with no link at all (e.g.
// when ind is nil, or has no known FamilySearch id and no other
// linkable identifier). Callers of the chart-generating functions
// (FanSVG, PedigreeSVG, RoseGraphSVG, TrunkGraphSVG) may pass a
// custom LinkFunc (e.g. to link to a different genealogy site, or to
// disable links entirely by always returning ""); passing nil makes
// those functions fall back to DefaultLinkFunc.
type LinkFunc func(ind *Indi) string

// DefaultLinkFunc is the default LinkFunc used when callers pass nil:
// it links to the individual's FamilySearch person page when a
// FamilySearch id (FSID) is known, or returns "" (no link) otherwise.
func DefaultLinkFunc(ind *Indi) string {
	if ind == nil {
		return ""
	}
	fsid := ind.FSID()
	if fsid == "" {
		return ""
	}
	return "https://www.familysearch.org/tree/person/details/" + fsid
}

// svgLink wraps svgContent in an SVG <a> element pointing to the URL
// built by calling fn(ind) (falling back to DefaultLinkFunc when fn is
// nil), or returns svgContent unwrapped when that URL is "" (ind nil,
// unknown FSID, etc). Absolute URLs (http:// or https://, eg. the
// default FamilySearch links) get target="_blank" and a rel
// attribute, so opening them in a browser (eg. after opening the
// generated SVG file directly) doesn't try to navigate away from/
// replace the SVG viewer in an embedding page; any other URL (eg. a
// same-site relative link, as used by an embedding web app's own
// LinkFunc) is left to navigate the current tab/window normally,
// since there's no separate "SVG viewer" to preserve there.
func svgLink(ind *Indi, fn LinkFunc, svgContent string) string {
	if fn == nil {
		fn = DefaultLinkFunc
	}
	url := fn(ind)
	if url == "" {
		return svgContent
	}
	if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		return fmt.Sprintf(`<a xlink:href="%s" href="%s" target="_blank" rel="noopener noreferrer">%s</a>`, svgEscape(url), svgEscape(url), svgContent)
	}
	return fmt.Sprintf(`<a xlink:href="%s" href="%s">%s</a>`, svgEscape(url), svgEscape(url), svgContent)
}

// svgLabelLines expands tmpl (a %KEY_FIELD% template, see
// ExpandTemplate) against a single-individual tree holding ind under
// the "" (SELF) key, then splits the result on "|" into separate text
// lines (blank lines dropped). tmpl defaults to
// "%SELF_name1%|%SELF_name2%|%SELF_date_place%" when empty, eg.
// producing:
//
//	Jon
//	Agirre Etxeberria
//	1850-1920, Bilbao
func svgLabelLines(ind *Indi, tmpl string) (lines []string) {
	if ind == nil {
		return nil
	}
	if tmpl == "" {
		tmpl = "%SELF_name1%|%SELF_name2%|%SELF_date_place%"
	}
	expanded := ExpandTemplate(tmpl, Tree{"": ind})
	for _, l := range strings.Split(expanded, "|") {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	return
}

// svgText renders lines as a vertically centered stack of <text>
// elements around (x, y), optionally rotated by rotationDeg degrees
// (clockwise, SVG convention) around that same (x, y) anchor point.
func svgText(x, y float64, fontSize int, anchor string, lines []string, rotationDeg float64) string {
	var b strings.Builder
	rotate := rotationDeg != 0
	if rotate {
		fmt.Fprintf(&b, `<g transform="rotate(%.1f %.1f %.1f)">`+"\n", rotationDeg, x, y)
	}
	lh := float64(fontSize) * 1.25
	y0 := y - lh*float64(len(lines)-1)/2 + float64(fontSize)*0.35
	for n, l := range lines {
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="%s" font-family="sans-serif">%s</text>`+"\n",
			x, y0+float64(n)*lh, fontSize, anchor, svgEscape(l))
	}
	if rotate {
		b.WriteString("</g>\n")
	}
	return b.String()
}

// foldLines re-groups lines into at most n lines, joining consecutive
// original lines together (roughly evenly split by count) wherever
// needed. Used to progressively fold a label's usual 3 lines down to
// 2, then down to 1, as wedges run out of room to stack them.
func foldLines(lines []string, n int) []string {
	if n <= 0 || len(lines) <= n {
		return lines
	}
	out := make([]string, n)
	per := float64(len(lines)) / float64(n)
	for idx, l := range lines {
		g := int(float64(idx) / per)
		if g >= n {
			g = n - 1
		}
		if out[g] == "" {
			out[g] = l
		} else {
			out[g] += " " + l
		}
	}
	return out
}

// categoricalPalette is a small set of visually distinct, readable
// (pastel but still distinguishable) colors, handed out in frequency
// order to the first len(categoricalPalette) categories so that the
// most prominent ones (eg. towns) get the most easily tellable-apart
// colors. Any further, less prominent categories fall back to hues
// spaced by the golden angle (~137.5°), which keeps generating
// well-separated colors indefinitely (see categoricalColor).
var categoricalPalette = []string{
	"#8ecae6", "#ffb703", "#cdb4db", "#90be6d", "#f28482",
	"#a0c4ff", "#ffd166", "#bde0fe", "#ffafcc", "#caffbf",
	"#fdffb6", "#e4c1f9",
}

// categoricalColor returns the color for the category ranked rank
// (0 = most prominent), per categoricalPalette.
func categoricalColor(rank int) string {
	if rank < len(categoricalPalette) {
		return categoricalPalette[rank]
	}
	hue := math.Mod(float64(rank)*137.508, 360)
	return fmt.Sprintf("hsl(%.0f,55%%,82%%)", hue)
}

// rankCategories orders the keys of counts by count (descending,
// alphabetical on ties, for determinism): index 0 is the most
// prominent category. Shared by assignCategoricalColors (to know
// which rank each category's color corresponds to) and buildLegend
// (to list categories in the same order their colors were picked).
func rankCategories(counts map[string]int) []string {
	type kv struct {
		key string
		n   int
	}
	list := make([]kv, 0, len(counts))
	for k, n := range counts {
		list = append(list, kv{k, n})
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].n != list[b].n {
			return list[a].n > list[b].n
		}
		return list[a].key < list[b].key
	})
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.key
	}
	return out
}

// assignCategoricalColors ranks the keys of counts via rankCategories
// and hands out categoricalColor(rank) to each, so the most frequent
// categories (eg. the handful of towns most of a tree's individuals
// come from) get the most distinct colors, while rare ones further
// down the list still get *a* color, just less carefully separated
// from the rest.
func assignCategoricalColors(counts map[string]int) map[string]string {
	ranked := rankCategories(counts)
	out := make(map[string]string, len(ranked))
	for rank, key := range ranked {
		out[key] = categoricalColor(rank)
	}
	return out
}

// maxLegendEntries caps how many categories the legend lists
// individually (across both corners combined) before collapsing the
// rest into a single "+N more" line, so a chart with dozens of
// distinct towns doesn't overflow the corners it's drawn in.
const maxLegendEntries = 24

// legendColumnWidth estimates how wide a legend column needs to be to
// fit its swatch plus the widest "key (count)" label among items (via
// the same rough character-count approximation used elsewhere for
// text-to-box fitting), so a single background box (see buildLegend)
// can be sized to actually cover every row in the column.
func legendColumnWidth(items []string, counts map[string]int, fontSize int) float64 {
	const charWidthFactor = 0.60
	swatch := float64(fontSize)
	maxLabelLen := 0
	for _, key := range items {
		label := fmt.Sprintf("%s (%d)", key, counts[key])
		if n := utf8.RuneCountInString(label); n > maxLabelLen {
			maxLabelLen = n
		}
	}
	return swatch + 6 + float64(maxLabelLen)*float64(fontSize)*charWidthFactor
}

// buildLegendColumn renders a small swatch+label list (one row per
// entry in items, together with its count from counts and color from
// colors), either growing rightwards from (x, y) when alignRight is
// false, or growing leftwards with x as its right edge when true (so
// two columns can be built back-to-back, one anchored at the canvas's
// left edge, the other at its right edge, each reading inwards from
// its own corner). Returns the SVG markup and the total height used.
func buildLegendColumn(items []string, counts map[string]int, colors map[string]string, fontSize int, x, y float64, alignRight bool) (svgOut string, totalHeight float64) {
	rowH := float64(fontSize) * 1.6
	swatch := float64(fontSize)

	var b strings.Builder
	for idx, key := range items {
		rowY := y + float64(idx)*rowH
		label := fmt.Sprintf("%s (%d)", key, counts[key])
		if alignRight {
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="black" stroke-width="0.5"/>`+"\n",
				x-swatch, rowY, swatch, swatch, colors[key])
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="end" font-family="sans-serif">%s</text>`+"\n",
				x-swatch-6, rowY+swatch*0.85, fontSize, svgEscape(label))
		} else {
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" stroke="black" stroke-width="0.5"/>`+"\n",
				x, rowY, swatch, swatch, colors[key])
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="start" font-family="sans-serif">%s</text>`+"\n",
				x+swatch+6, rowY+swatch*0.85, fontSize, svgEscape(label))
		}
	}
	return b.String(), float64(len(items)) * rowH
}

// buildLegend renders a swatch+label key for counts/colors (most
// prominent category first, per rankCategories) split across the
// chart's two otherwise-empty top corners: the left half of the
// ranking in the top-left corner (growing right from x=10,y=10), the
// right half in the top-right corner (growing left from the canvas's
// right edge), so it doesn't need to grow the canvas or crowd the
// chart itself. Caps the total at maxLegendEntries, collapsing
// anything further down the ranking into a single "+N more" note
// tacked onto the end of the right column. Each side gets a single
// plain white box drawn behind its whole column (swatches, labels,
// and the "+N more" note where present) rather than one box per
// label, so the legend stays readable over a busy background photo
// without looking like a pile of separate little tags.
func buildLegend(counts map[string]int, colors map[string]string, fontSize int, canvasWidth float64) (svgOut string) {
	ranked := rankCategories(counts)
	n := len(ranked)
	shown := n
	if shown > maxLegendEntries {
		shown = maxLegendEntries
	}
	ranked = ranked[:shown]
	left := ranked[:(shown+1)/2]
	right := ranked[(shown+1)/2:]

	const pad = 4.0
	var moreLabel string
	if n > shown {
		moreLabel = fmt.Sprintf("+%d more", n-shown)
	}

	var b strings.Builder

	if len(left) > 0 {
		w := legendColumnWidth(left, counts, fontSize)
		h := float64(len(left)) * float64(fontSize) * 1.6
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			10-pad, 10-pad, w+2*pad, h+2*pad)
	}
	rightH := float64(len(right)) * float64(fontSize) * 1.6
	if len(right) > 0 || moreLabel != "" {
		w := legendColumnWidth(right, counts, fontSize)
		totalH := rightH
		if moreLabel != "" {
			if mw := float64(utf8.RuneCountInString(moreLabel)) * float64(fontSize) * 0.60; mw > w {
				w = mw
			}
			totalH += float64(fontSize) * 1.3
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			canvasWidth-10-w-pad, 10-pad, w+2*pad, totalH+2*pad)
	}

	leftSVG, _ := buildLegendColumn(left, counts, colors, fontSize, 10, 10, false)
	b.WriteString(leftSVG)
	rightSVG, _ := buildLegendColumn(right, counts, colors, fontSize, canvasWidth-10, 10, true)
	b.WriteString(rightSVG)

	if moreLabel != "" {
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="end" font-family="sans-serif" font-style="italic">%s</text>`+"\n",
			canvasWidth-10, 10+rightH+float64(fontSize)*0.85, fontSize, svgEscape(moreLabel))
	}
	return b.String()
}

// collectGenderCounts walks i and its ancestors up to depth
// generations (the same set FanSVG/PedigreeSVG will draw) and counts
// how many individuals are male ("Male") vs female ("Female"),
// ignoring blank/unrecognized sex, for use with the "gender"
// colorMode's legend (see buildLegend).
func collectGenderCounts(i *Indi, depth int) map[string]int {
	counts := map[string]int{}
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		switch ind.Sex() {
		case "M":
			counts["Male"]++
		case "F":
			counts["Female"]++
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return counts
}

// collectTownCounts walks i and its ancestors up to depth generations
// (the same set FanSVG will draw) and counts how many individuals
// were born in each non-blank town, so the most prominent towns can
// be given the most distinct colors (see assignCategoricalColors).
func collectTownCounts(i *Indi, depth int) map[string]int {
	counts := map[string]int{}
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if t := ind.Birth().Town(); t != "" {
			counts[t]++
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return counts
}

// collectProvinceCounts walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and counts how many
// individuals were born in each non-blank province, so the most
// prominent provinces can be given the most distinct colors (see
// assignCategoricalColors).
func collectProvinceCounts(i *Indi, depth int) map[string]int {
	counts := map[string]int{}
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if p := ind.Birth().Province(); p != "" {
			counts[p]++
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return counts
}

// collectCountryCounts walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and counts how many
// individuals were born in each non-blank country, so the most
// prominent countries can be given the most distinct colors (see
// assignCategoricalColors).
func collectCountryCounts(i *Indi, depth int) map[string]int {
	counts := map[string]int{}
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := ind.Birth().Country(); c != "" {
			counts[c]++
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return counts
}

// heatColor returns a heatmap color for count out of a max of
// maxCount: 0 sources = red ("needs more research"), 1 source =
// green, and anything beyond 1 keeps shifting further towards
// blue-green/teal the closer count gets to maxCount (the
// best-documented individual in the chart), so extra sources still
// show, just via a subtler shift instead of racing back towards red.
// maxCount<=0 means nothing to compare against (nobody in the chart
// has any sources yet), so everyone gets the same neutral grey
// instead of a meaningless all-red chart.
func heatColor(count, maxCount int) string {
	if maxCount <= 0 {
		return "#eee"
	}
	var hue float64
	switch {
	case count <= 0:
		hue = 0
	case count == 1 || maxCount <= 1:
		hue = 120
	default:
		t := float64(count-1) / float64(maxCount-1)
		if t > 1 {
			t = 1
		}
		hue = 120 + t*40 // 120 (green) up to 160 (blue-green/teal)
	}
	return fmt.Sprintf("hsl(%.0f,70%%,75%%)", hue)
}

// collectSourcesMax walks i and its ancestors up to depth generations
// (the same set FanSVG will draw) and returns the highest
// Indi.SourceCount() found, so heatColor can scale every individual's
// color relative to the best-documented one in this particular chart.
func collectSourcesMax(i *Indi, depth int) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := ind.SourceCount(); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// inbreedingPermille is ind's own InbreedingCoefficient (see
// inbreeding.go) scaled to parts-per-thousand and rounded to the
// nearest int, so it can reuse the same int-based heatmap/legend
// infrastructure (heatColor/warnHeatColor/buildHeatLegend) every
// other colorMode already uses, rather than needing a float-specific
// variant just for this one mode. memo is shared across every call
// made while rendering/collecting stats for a single chart (see
// kinship's own doc comment on why that sharing matters).
func inbreedingPermille(ind *Indi, memo map[string]float64) int {
	if ind == nil {
		return 0
	}
	return int(math.Round(ind.inbreedingCoefficient(memo, defaultKinshipDepth) * 1000))
}

// collectInbreedingMax walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and returns the highest
// inbreedingPermille found, so warnHeatColor can scale every
// individual's color relative to the most inbred one in this
// particular chart (more inbreeding, like more warnings, is "worse").
func collectInbreedingMax(i *Indi, depth int, memo map[string]float64) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := inbreedingPermille(ind, memo); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// childrenCount returns how many children are recorded across all of
// ind's own spouse families (Indi.Fams), or 0 when ind has none (no
// error returned by Fams(), nothing to sum).
func childrenCount(ind *Indi) int {
	if ind == nil {
		return 0
	}
	fams, err := ind.Fams()
	if err != nil {
		return 0
	}
	count := 0
	for _, f := range fams {
		if children, err := f.Children(); err == nil {
			count += len(children)
		}
	}
	return count
}

// collectChildrenMax walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and returns the highest
// childrenCount found, so heatColor can scale every individual's
// color relative to whoever in this particular chart has the most
// children recorded (like sources/siblings, more is "more complete"
// research, not a problem to flag).
func collectChildrenMax(i *Indi, depth int) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := childrenCount(ind); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// completenessMax is the fixed number of basic data checks
// completenessScore adds up, see there.
const completenessMax = 5

// completenessScore returns how many of a fixed set of basic data
// checks ind satisfies (0-completenessMax): a known birth date, a
// known birthplace, a linked FamilySearch id, at least one source
// citation, and known parents (FAMC). Each of these checks is
// universally applicable to any individual (unlike some of
// "research"'s checks, eg. a marriage date only makes sense for
// someone known to have married), so every individual is scored out
// of the very same fixed denominator (completenessMax) — unlike every
// other heatmap mode here, "completeness" needs no chart-wide
// maximum, heatColor always compares directly against
// completenessMax.
func completenessScore(ind *Indi) int {
	if ind == nil {
		return 0
	}
	score := 0
	if _, ok := DateIsYear(ind.Birth().Date()); ok {
		score++
	}
	if ind.Birth().Place() != "" {
		score++
	}
	if ind.FSID() != "" {
		score++
	}
	if ind.SourceCount() > 0 {
		score++
	}
	if famcs, err := ind.Famc(); err == nil && len(famcs) > 0 {
		score++
	}
	return score
}

// missingMarriageCount returns how many of ind's own spouse families
// (Indi.Fams) have no marriage date recorded, or 0 when ind has no
// Fams at all (never married, or simply not recorded as a spouse in
// any family here) — callers should treat that case as "not
// applicable" rather than "fully documented" (see wedgeFill).
func missingMarriageCount(ind *Indi) int {
	if ind == nil {
		return 0
	}
	fams, err := ind.Fams()
	if err != nil {
		return 0
	}
	count := 0
	for _, f := range fams {
		if f.Marriage().Date() == "" {
			count++
		}
	}
	return count
}

// collectMarriageMax walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and returns the highest
// missingMarriageCount found, so warnHeatColor can scale every
// individual's color relative to the one missing the most marriage
// dates in this particular chart.
func collectMarriageMax(i *Indi, depth int) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := missingMarriageCount(ind); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// collectSiblingsMax walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and returns the highest
// sibling count found (via Indi.siblings, excluding the individual
// itself), so heatColor can scale every individual's color relative
// to the one with the most known siblings in this particular chart:
// like SourceCount, discovering more siblings is "more complete"
// research, not a problem to flag, hence sharing heatColor's
// direction (0 = red, more = green/teal) rather than warnHeatColor's.
func collectSiblingsMax(i *Indi, depth int) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := len(ind.siblings(true)); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// warnHeatColor returns a green-to-red heatmap color for count out of
// a max of maxCount: 0 warnings = green ("no issues found"), maxCount
// = red ("most problem-prone individual in the chart"), linearly
// interpolated in between — the opposite direction from heatColor,
// since for warnings (unlike sources) *more* is the bad outcome.
// maxCount<=0 means nobody in the chart has any warnings (or no
// Calculator is attached at all), so everyone gets the same neutral
// grey instead of a meaningless all-green chart.
func warnHeatColor(count, maxCount int) string {
	if maxCount <= 0 {
		return "#eee"
	}
	t := float64(count) / float64(maxCount)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return fmt.Sprintf("hsl(%.0f,70%%,75%%)", 120*(1-t))
}

// warningCount returns how many warnings are actually about ind
// itself (Warning.Indi == ind), or 0 when ind has no attached
// Gedcom/Calculator to check it against (eg. a standalone Indi
// created outside of ParseFilename, or Gedcom.Calculator left unset).
// This needs more than just len(calc.checkIndi(ind)): some of the
// warnings checkIndi(ind) finds are about ind's own parents, not ind
// (eg. "parent too young/old", "parent died before child" are
// attributed to the parent while checking the child), and
// conversely some warnings *about* ind only surface while checking
// one of ind's own children (same reason, the other way round) — so
// both checkIndi(ind) and checkIndi(child) for every child of ind are
// scanned, keeping only warnings actually attributed to ind. Unlike
// the "warnings" operation (and Calculator.Warnings), this counts
// every warning regardless of IgnoreWarnings/the research file's
// per-individual "w=" silencing: the heatmap is meant to show the
// full underlying picture, so a thinly-researched branch can't hide
// its warnings from the chart just by silencing them for display.
func warningCount(ind *Indi) int {
	if ind == nil || ind.g == nil || ind.g.Calculator == nil {
		return 0
	}
	calc := *ind.g.Calculator
	calc.IgnoreWarnings = nil
	count := 0
	for _, w := range calc.checkIndi(ind) {
		if indiEqual(w.Indi, ind) {
			count++
		}
	}
	if fams, err := ind.Fams(); err == nil {
		for _, f := range fams {
			children, err := f.Children()
			if err != nil {
				continue
			}
			for _, c := range children {
				for _, w := range calc.checkIndi(c) {
					if indiEqual(w.Indi, ind) {
						count++
					}
				}
			}
		}
	}
	return count
}

// collectWarningsMax walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and returns the highest
// warningCount found, so warnHeatColor can scale every individual's
// color relative to the most problem-prone one in this particular
// chart.
func collectWarningsMax(i *Indi, depth int) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := warningCount(ind); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// researchCount returns how many pending research tasks
// Calculator.checkIndiResearch finds on ind (always attributed to ind
// itself, unlike warnings — see research.go), or 0 when ind has no
// attached Gedcom/Calculator to check it against. Like warningCount,
// this always counts every item regardless of IgnoreResearch/the
// research file's "r=" column, so the heatmap shows the full
// underlying picture even for items silenced for display elsewhere.
func researchCount(ind *Indi) int {
	if ind == nil || ind.g == nil || ind.g.Calculator == nil {
		return 0
	}
	calc := *ind.g.Calculator
	calc.IgnoreResearch = nil
	return len(calc.checkIndiResearch(ind))
}

// collectResearchMax walks i and its ancestors up to depth
// generations (the same set FanSVG will draw) and returns the highest
// researchCount found, so warnHeatColor can scale every individual's
// color relative to the one with the most pending research in this
// particular chart.
func collectResearchMax(i *Indi, depth int) int {
	max := 0
	note := func(ind *Indi) {
		if ind == nil {
			return
		}
		if c := researchCount(ind); c > max {
			max = c
		}
	}
	note(i)
	var walk func(ind *Indi, gen int)
	walk = func(ind *Indi, gen int) {
		if ind == nil || gen > depth {
			return
		}
		note(ind)
		walk(ind.GetRelated("F"), gen+1)
		walk(ind.GetRelated("M"), gen+1)
	}
	walk(i.GetRelated("F"), 1)
	walk(i.GetRelated("M"), 1)
	return max
}

// buildHeatLegend renders a gradient bar using colorFn(v, maxValue)
// for v from 0 to maxValue, labeled "0" at one end and "maxValue
// unitLabel" at the other, in the chart's top-left corner, with a
// single plain white box drawn behind the whole bar+labels block
// (rather than one box per label), so it stays readable over a busy
// background photo. Returns "" when maxValue <= 0, since there's
// nothing to show a gradient of.
func buildHeatLegend(maxValue, fontSize int, unitLabel string, colorFn func(v, max int) string) string {
	return buildHeatLegendFormatted(maxValue, fontSize, colorFn, func(v int) string {
		return fmt.Sprintf("%d %s", v, unitLabel)
	})
}

// buildHeatLegendFormatted is buildHeatLegend with the top-end label text
// fully customizable via formatMax (called with maxValue), instead of
// always "%d %s" - used by "inbreeding" to display its heat scale as a
// percentage (eg. "24.9% inbreeding") rather than as a raw per-mille
// integer, which (besides the "‰" sign not always rendering reliably
// across SVG viewers/fonts) is also the unit genealogists actually
// expect inbreeding coefficients to be quoted in.
func buildHeatLegendFormatted(maxValue, fontSize int, colorFn func(v, max int) string, formatMax func(v int) string) string {
	if maxValue <= 0 {
		return ""
	}
	const segs = 20
	const barW = 140.0
	barH := float64(fontSize)
	segW := barW / float64(segs)
	labelY := 10 + barH + float64(fontSize)*0.9

	var b strings.Builder
	const pad = 4.0
	boxBottom := labelY + float64(fontSize)*0.25
	fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
		10-pad, 10-pad, barW+2*pad, boxBottom-(10-pad))

	for s := 0; s < segs; s++ {
		v := int(math.Round(float64(s) / float64(segs-1) * float64(maxValue)))
		fmt.Fprintf(&b, `<rect x="%.1f" y="10" width="%.1f" height="%.1f" fill="%s"/>`+"\n",
			10+float64(s)*segW, segW+0.5, barH, colorFn(v, maxValue))
	}
	fmt.Fprintf(&b, `<text x="10" y="%.1f" font-size="%d" text-anchor="start" font-family="sans-serif">0</text>`+"\n",
		labelY, fontSize)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="end" font-family="sans-serif">%s</text>`+"\n",
		10+barW, labelY, fontSize, formatMax(maxValue))
	return b.String()
}

// buildInbreedingHeatLegend is buildHeatLegend specialized for the
// "inbreeding" colorMode: maxPermille (see inbreedingPermille/
// collectInbreedingMax) is displayed converted back to a percentage
// with one decimal (eg. 249‰ -> "24.9% inbreeding"), since that's the
// unit genealogists actually read inbreeding coefficients in (compare
// eg. the CLI "inbreeding" operation's own "%.4f%%" output), not a raw
// per-mille integer.
func buildInbreedingHeatLegend(maxPermille, fontSize int) string {
	return buildHeatLegendFormatted(maxPermille, fontSize, warnHeatColor, func(v int) string {
		return fmt.Sprintf("%.1f%% inbreeding", float64(v)/10)
	})
}


// colorContext carries whatever precomputed, chart-wide data each
// colorMode needs to color an individual wedge (see wedgeFill): the
// town→color map for "town", the highest source/sibling/children/
// warning/research count found for
// "sources"/"siblings"/"children"/"warnings"/"research". Left
// zero-valued for "" (no coloring) or unrecognized modes.
type colorContext struct {
	townColors     map[string]string
	provinceColors map[string]string
	countryColors  map[string]string
	genderColors   map[string]string
	sourcesMax  int
	siblingsMax int
	childrenMax int
	marriageMax int
	warningsMax int
	researchMax int
	// inbreedingMax/inbreedingMemo are for "inbreeding": inbreedingMax
	// is the highest inbreedingPermille found in the chart (see
	// collectInbreedingMax), and inbreedingMemo is the kinship memo
	// (see kinship's own doc comment) shared across every individual
	// colored/collected for this one chart render, so overlapping
	// ancestors (eg. the Habsburgs) are never recomputed.
	inbreedingMax  int
	inbreedingMemo map[string]float64
}

// wedgeFill returns the SVG fill color for ind's wedge/box according
// to colorMode, or fallback when colorMode is "" (no coloring) or not
// (yet) recognized:
//
//   - "town": the color assigned to ind's birth town in
//     ctx.townColors (see collectTownCounts/assignCategoricalColors —
//     the most prominent towns across the whole chart get the most
//     distinct colors), so family branches that stayed in the same
//     place are easy to spot; blank birth town, or a town missing
//     from ctx.townColors, gets a neutral grey instead.
//
//   - "sources": a heatmap color (see heatColor) scaled by
//     ind.SourceCount() against ctx.sourcesMax (the best-documented
//     individual in the whole chart), so thinly-sourced branches jump
//     out visually as needing more research.
//
//   - "siblings": a heatmap color (see heatColor) scaled by the
//     number of ind's known siblings against ctx.siblingsMax (the
//     individual with the most known siblings in the whole chart),
//     sharing sources' "more is better/more complete" direction.
//
//   - "children": a heatmap color (see heatColor) scaled by
//     childrenCount(ind) (how many children are recorded across all
//     of ind's own spouse families) against ctx.childrenMax (the
//     individual with the most recorded children in the whole
//     chart), sharing sources'/siblings' "more is better/more
//     complete" direction.
//
//   - "marriage": a heatmap color (see warnHeatColor) scaled by
//     missingMarriageCount(ind) (how many of ind's own spouse
//     families have no marriage date) against ctx.marriageMax,
//     sharing warnings' "more is worse" direction; ind having no
//     spouse families at all (never married, or just not recorded as
//     a spouse here) gets a neutral grey instead, since there's no
//     marriage to know the date of in the first place.
//
//   - "warnings": a heatmap color (see warnHeatColor) scaled by
//     warningCount(ind) against ctx.warningsMax (the most
//     problem-prone individual in the whole chart), so branches with
//     lots of data inconsistencies jump out visually.
//
//   - "research": a heatmap color (see warnHeatColor) scaled by
//     researchCount(ind) against ctx.researchMax (the individual with
//     the most pending research tasks in the whole chart), so the
//     least-researched branches jump out visually.
//
//   - "gender": a fixed light pastel color depending on ind.Sex()
//     ("M" gets a light blue, "F" gets a light pink), so male/female
//     individuals are easy to tell apart at a glance; blank/
//     unrecognized sex gets a neutral grey instead.
//
//   - "inbreeding": a heatmap color (see warnHeatColor) scaled by
//     inbreedingPermille(ind) against ctx.inbreedingMax (the most
//     inbred individual in the whole chart), sharing warnings'/
//     marriage's "more is worse" direction - this is the one mode
//     where "more" can genuinely mean "parents who were themselves
//     closely related" (eg. first cousins, or the famously extreme
//     Habsburg case), not just thin documentation.
func wedgeFill(ind *Indi, colorMode string, ctx colorContext, fallback string) string {
	if ind == nil || colorMode == "" {
		return fallback
	}
	switch colorMode {
	case "town":
		town := ind.Birth().Town()
		if town == "" {
			return "#eee"
		}
		if c, ok := ctx.townColors[town]; ok {
			return c
		}
		return "#eee"
	case "province":
		province := ind.Birth().Province()
		if province == "" {
			return "#eee"
		}
		if c, ok := ctx.provinceColors[province]; ok {
			return c
		}
		return "#eee"
	case "country":
		country := ind.Birth().Country()
		if country == "" {
			return "#eee"
		}
		if c, ok := ctx.countryColors[country]; ok {
			return c
		}
		return "#eee"
	case "sources":
		return heatColor(ind.SourceCount(), ctx.sourcesMax)
	case "siblings":
		return heatColor(len(ind.siblings(true)), ctx.siblingsMax)
	case "children":
		return heatColor(childrenCount(ind), ctx.childrenMax)
	case "marriage":
		fams, err := ind.Fams()
		if err != nil || len(fams) == 0 {
			return "#eee"
		}
		return warnHeatColor(missingMarriageCount(ind), ctx.marriageMax)
	case "warnings":
		return warnHeatColor(warningCount(ind), ctx.warningsMax)
	case "research":
		return warnHeatColor(researchCount(ind), ctx.researchMax)
	case "gender":
		switch ind.Sex() {
		case "M":
			return "#cfe2f3"
		case "F":
			return "#f4cccc"
		}
		return "#eee"
	case "inbreeding":
		return warnHeatColor(inbreedingPermille(ind, ctx.inbreedingMemo), ctx.inbreedingMax)
	}
	return fallback
}

// roseBezierPoint returns the point at parameter t (0-1) along the
// cubic bezier curve (x1,y1)-(cx1,cy1)-(cx2,cy2)-(x2,y2), used by
// roseBranchSVG to place leaf/thorn decorations exactly on the curve
// it draws.
func roseBezierPoint(t, x1, y1, cx1, cy1, cx2, cy2, x2, y2 float64) (float64, float64) {
	u := 1 - t
	x := u*u*u*x1 + 3*u*u*t*cx1 + 3*u*t*t*cx2 + t*t*t*x2
	y := u*u*u*y1 + 3*u*u*t*cy1 + 3*u*t*t*cy2 + t*t*t*y2
	return x, y
}

// roseBezierTangent returns the (unnormalized) tangent vector at
// parameter t (0-1) along the same cubic bezier curve
// roseBezierPoint samples, used by roseBranchSVG to orient each
// thorn perpendicular to the stem at the point it sprouts from.
func roseBezierTangent(t, x1, y1, cx1, cy1, cx2, cy2, x2, y2 float64) (float64, float64) {
	u := 1 - t
	dx := 3*u*u*(cx1-x1) + 6*u*t*(cx2-cx1) + 3*t*t*(x2-cx2)
	dy := 3*u*u*(cy1-y1) + 6*u*t*(cy2-cy1) + 3*t*t*(y2-cy2)
	return dx, dy
}

// roseBranchSVG draws a gently wavy "rose branch" connector from
// (x1,y1) to (x2,y2): a curved brown stem (a single cubic bezier,
// bowed sideways by 15% of its own length) with a few small green
// leaf glyphs and small triangular thorns (alternating sides along
// the stem) — no flowers — used by RoseGraphSVG to connect
// successive generations instead of plain straight/manhattan lines.
func roseBranchSVG(x1, y1, x2, y2 float64) string {
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	var px, py float64
	if length > 0 {
		px, py = -dy/length, dx/length
	} else {
		px, py = 1, 0
	}
	wave := length * 0.15
	cx1, cy1 := x1+dx*0.33+px*wave, y1+dy*0.33+py*wave
	cx2, cy2 := x1+dx*0.66-px*wave, y1+dy*0.66-py*wave

	var b strings.Builder
	fmt.Fprintf(&b, `<path d="M %.1f %.1f C %.1f %.1f %.1f %.1f %.1f %.1f" fill="none" stroke="#6b4226" stroke-width="3"/>`+"\n",
		x1, y1, cx1, cy1, cx2, cy2, x2, y2)
	bez := func(t float64) (float64, float64) {
		return roseBezierPoint(t, x1, y1, cx1, cy1, cx2, cy2, x2, y2)
	}
	tangent := func(t float64) (float64, float64) {
		return roseBezierTangent(t, x1, y1, cx1, cy1, cx2, cy2, x2, y2)
	}

	// Leaves: small green ellipses, aligned with the branch's overall
	// direction.
	angle := math.Atan2(dy, dx) * 180 / math.Pi
	for _, t := range []float64{0.2, 0.5, 0.8} {
		lx, ly := bez(t)
		fmt.Fprintf(&b, `<ellipse cx="%.1f" cy="%.1f" rx="7" ry="3.2" fill="#4a7c3c" stroke="#2e5023" stroke-width="0.4" transform="rotate(%.1f %.1f %.1f)"/>`+"\n",
			lx+px*9, ly+py*9, angle, lx+px*9, ly+py*9)
	}

	// Thorns: small brown triangles, alternating sides as they
	// sprout along the stem, each pointing away from the stem
	// perpendicular to its own local tangent (so they still look
	// right even where the stem itself curves).
	thornTs := []float64{0.12, 0.3, 0.45, 0.6, 0.75, 0.9}
	for idx, t := range thornTs {
		tx, ty := bez(t)
		dtx, dty := tangent(t)
		tl := math.Hypot(dtx, dty)
		if tl == 0 {
			continue
		}
		ux, uy := dtx/tl, dty/tl
		nx, ny := -uy, ux
		side := 1.0
		if idx%2 == 1 {
			side = -1.0
		}
		const thornLen = 7.0
		const baseOff = 3.0
		bx1, by1 := tx-ux*baseOff, ty-uy*baseOff
		bx2, by2 := tx+ux*baseOff, ty+uy*baseOff
		tipX, tipY := tx+nx*side*thornLen, ty+ny*side*thornLen
		fmt.Fprintf(&b, `<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="#4a3220"/>`+"\n",
			bx1, by1, bx2, by2, tipX, tipY)
	}
	return b.String()
}

// plainBranchSVG draws a gently wavy connector from (x1,y1) to
// (x2,y2): the same curved brown stem (a single cubic bezier, bowed
// sideways by 15% of its own length, same stroke color/width) as
// roseBranchSVG, but without the leaf/thorn decorations - a plainer
// connector style, used by TrunkGraphSVG to connect successive
// generations.
func plainBranchSVG(x1, y1, x2, y2 float64) string {
	dx, dy := x2-x1, y2-y1
	length := math.Hypot(dx, dy)
	var px, py float64
	if length > 0 {
		px, py = -dy/length, dx/length
	} else {
		px, py = 1, 0
	}
	wave := length * 0.15
	cx1, cy1 := x1+dx*0.33+px*wave, y1+dy*0.33+py*wave
	cx2, cy2 := x1+dx*0.66-px*wave, y1+dy*0.66-py*wave

	var b strings.Builder
	fmt.Fprintf(&b, `<path d="M %.1f %.1f C %.1f %.1f %.1f %.1f %.1f %.1f" fill="none" stroke="#6b4226" stroke-width="3"/>`+"\n",
		x1, y1, cx1, cy1, cx2, cy2, x2, y2)
	return b.String()
}

// roseBoxSVG draws a single individual's box (rounded rect + centered
// label lines, see svgLabelLines) at (x, y, w, h), used by
// RoseGraphSVG for every ancestor/spouse/final-individual box.
func roseBoxSVG(x, y, w, h float64, fontSize int, lines []string, fill string, opacity float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="8" fill="%s" fill-opacity="%.2f" stroke="black" stroke-width="1"/>`+"\n",
		x, y, w, h, fill, opacity)
	b.WriteString(svgText(x+w/2, y+h/2, fontSize, "middle", lines, 0))
	return b.String()
}

// rosePortraitSVG embeds ind's portrait (see Indi.PhotoFile), if any,
// as a circular photo of radius r centered at (cx, cy), inside a
// small decorative double-ring frame (a thick brown outer ring, a
// thinner gold inner ring) — meant to be drawn hanging just above a
// roseBoxSVG box, like a little framed portrait above a family
// mantelpiece box. idSeed makes the SVG <clipPath> id unique per
// portrait (SVG ids must be unique document-wide). Returns "" when
// ind has no readable/recognized (.jpg/.jpeg/.png) portrait file.
func rosePortraitSVG(cx, cy, r float64, ind *Indi, idSeed int) string {
	path := ind.PhotoFile()
	if path == "" {
		return ""
	}
	mime := bgMimeForPath(path)
	if mime == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	clipID := fmt.Sprintf("roseportrait%d", idSeed)

	var b strings.Builder
	fmt.Fprintf(&b, `<clipPath id="%s"><circle cx="%.1f" cy="%.1f" r="%.1f"/></clipPath>`+"\n", clipID, cx, cy, r)
	fmt.Fprintf(&b, `<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" preserveAspectRatio="xMidYMid slice" clip-path="url(#%s)" href="data:%s;base64,%s"/>`+"\n",
		cx-r, cy-r, r*2, r*2, clipID, mime, encoded)
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#6b4226" stroke-width="3.5"/>`+"\n", cx, cy, r)
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#d4af37" stroke-width="1.5"/>`+"\n", cx, cy, r-3)
	return b.String()
}

// RoseGraphSVG renders a single lineal chain between two selected
// individuals a and b (found via FindRelationship, up to maxDepth
// generations back from each), as a sequence of boxes connected by
// decorative "rose branch" connectors (brown stem, green leaves,
// small thorns — see roseBranchSVG) rather than plain lines/arrows:
// whichever of a/b is a direct descendant of the other's/their common
// ancestor is used as the chain (preferring b, the second/last
// selected individual, when both are actual descendants of a shared
// common ancestor rather than one being the other's direct ancestor)
// — a and b being collateral relatives (eg. cousins, siblings) rather
// than strictly lineal is not rejected, it just means the chain drawn
// is simply the common ancestor down to b.
//
// The common ancestor (and, alongside them, their spouse — whichever
// parent of the chain's next generation isn't the ancestor
// themselves) is drawn first, top-left; each further generation's
// couple is drawn progressively lower down the page, alternating
// left/right ("snake"-style) rather than drifting steadily in one
// direction, so the chain winds back and forth down to the final
// individual — who has no spouse box, but instead has their own full
// sibling group (see Indi.siblings, oldest first, the individual
// themselves marked "* ") listed as plain text lines below their box.
// Once a column would grow taller than roughly a landscape A4 page,
// the chain wraps into a new column to the right instead of growing
// further down, continuing the very same snake pattern there (so the
// branch connecting the last box of one column to the first box of
// the next visibly loops back up before heading back down again).
// Whenever an individual has a portrait on file (see
// Indi.PhotoFil e/familysearch.go's FetchPortraits), it's drawn as a
// small framed circular photo hanging just above their own box (see
// rosePortraitSVG).
//
// tmpl customizes each box's label (see svgLabelLines; "" uses the
// default name+dates label). boxW/boxH/fontSize default to
// 180/55/12 when <= 0. bg selects the background image (see
// resolveBG): "" (the default) uses the embedded "building" image for
// the chosen style (see styleImage/DefaultStyle), "none" disables any
// background, anything else names a .jpg/.jpeg/.png file to use
// instead. style selects which embedded culture's default images to
// use (eg. "basque"); an unknown style silently falls back to
// DefaultStyle. Returns "" when a or b is nil, or no common ancestor
// could be found within maxDepth generations.
func RoseGraphSVG(a, b *Indi, maxDepth int, tmpl string, boxW, boxH, fontSize int, colorMode, bg, style string, title, subtitle string, ratio float64, linkFn LinkFunc) string {
	if a == nil || b == nil {
		return ""
	}
	defaultBG, err := styleImage(style, "building")
	if err != nil {
		defaultBG, _ = styleImage(DefaultStyle, "building")
	}
	if maxDepth <= 0 {
		maxDepth = 40
	}
	if boxW <= 0 {
		boxW = 180
	}
	if boxH <= 0 {
		boxH = 55
	}
	if fontSize <= 0 {
		fontSize = 12
	}

	rel, ok := FindRelationship(a, b, maxDepth)
	if !ok {
		return ""
	}

	var chain []*Indi
	var bottom *Indi
	switch {
	case rel.DepthB > 0:
		chain, bottom = rel.ChainB, b
	case rel.DepthA > 0:
		chain, bottom = rel.ChainA, a
	default:
		bottom = b
	}

	// generations is the top-down sequence of boxes to draw: the
	// common ancestor first, then each intermediate ancestor down to
	// (but not including) bottom, then bottom itself.
	generations := []*Indi{rel.Common}
	for i := len(chain) - 2; i >= 0; i-- {
		generations = append(generations, chain[i])
	}
	if bottom != nil && indiKey(bottom) != indiKey(rel.Common) {
		generations = append(generations, bottom)
	}
	n := len(generations)

	// spouse[i] is whichever parent of generations[i+1]'s own family
	// isn't generations[i], ie. generations[i]'s spouse along this
	// particular lineage.
	spouse := make([]*Indi, n)
	for i := 0; i < n-1; i++ {
		famcs, err := generations[i+1].Famc()
		if err != nil || len(famcs) == 0 {
			continue
		}
		f := famcs[0]
		h, _ := f.Husband()
		w, _ := f.Wife()
		cur := generations[i]
		if h != nil && indiKey(h) == indiKey(cur) {
			spouse[i] = w
		} else if w != nil && indiKey(w) == indiKey(cur) {
			spouse[i] = h
		}
	}

	// ctx carries whatever colorMode needs to color each box (see
	// wedgeFill, FanSVG/PedigreeSVG). Unlike FanSVG/PedigreeSVG
	// (which color an entire ancestor tree and so collect stats by
	// walking it from a single root), RoseGraphSVG only ever colors
	// the handful of boxes actually drawn in this one lineage chain
	// (generations + their spouses), so stats are collected directly
	// from just those individuals instead of from a/maxDepth's much
	// larger (and, for deep/well-documented trees, wildly
	// disproportionate - eg. thousands of ancestors within 40
	// generations) full ancestry, which would otherwise make the
	// legend's counts meaningless next to the handful of boxes
	// actually shown.
	chainNodes := make([]*Indi, 0, n*2)
	for i := 0; i < n; i++ {
		if generations[i] != nil {
			chainNodes = append(chainNodes, generations[i])
		}
		if spouse[i] != nil {
			chainNodes = append(chainNodes, spouse[i])
		}
	}
	var townCounts map[string]int
	var provinceCounts map[string]int
	var countryCounts map[string]int
	var ctx colorContext
	switch colorMode {
	case "town":
		townCounts = map[string]int{}
		for _, ind := range chainNodes {
			if t := ind.Birth().Town(); t != "" {
				townCounts[t]++
			}
		}
		ctx.townColors = assignCategoricalColors(townCounts)
	case "province":
		provinceCounts = map[string]int{}
		for _, ind := range chainNodes {
			if t := ind.Birth().Province(); t != "" {
				provinceCounts[t]++
			}
		}
		ctx.provinceColors = assignCategoricalColors(provinceCounts)
	case "country":
		countryCounts = map[string]int{}
		for _, ind := range chainNodes {
			if t := ind.Birth().Country(); t != "" {
				countryCounts[t]++
			}
		}
		ctx.countryColors = assignCategoricalColors(countryCounts)
	case "sources":
		for _, ind := range chainNodes {
			if c := ind.SourceCount(); c > ctx.sourcesMax {
				ctx.sourcesMax = c
			}
		}
	case "siblings":
		for _, ind := range chainNodes {
			if c := len(ind.siblings(true)); c > ctx.siblingsMax {
				ctx.siblingsMax = c
			}
		}
	case "children":
		for _, ind := range chainNodes {
			if c := childrenCount(ind); c > ctx.childrenMax {
				ctx.childrenMax = c
			}
		}
	case "marriage":
		for _, ind := range chainNodes {
			if c := missingMarriageCount(ind); c > ctx.marriageMax {
				ctx.marriageMax = c
			}
		}
	case "warnings":
		for _, ind := range chainNodes {
			if c := warningCount(ind); c > ctx.warningsMax {
				ctx.warningsMax = c
			}
		}
	case "research":
		for _, ind := range chainNodes {
			if c := researchCount(ind); c > ctx.researchMax {
				ctx.researchMax = c
			}
		}
	case "gender":
		ctx.genderColors = map[string]string{"Male": "#cfe2f3", "Female": "#f4cccc"}
	case "inbreeding":
		ctx.inbreedingMemo = map[string]float64{}
		for _, ind := range chainNodes {
			if c := inbreedingPermille(ind, ctx.inbreedingMemo); c > ctx.inbreedingMax {
				ctx.inbreedingMax = c
			}
		}
	}

	// siblingLines lists the bottom individual's full sibling group
	// (self included, marked "* "), oldest first.
	var siblingLines []string
	if n > 0 {
		sibs := generations[n-1].siblings(true)
		for _, s := range sibs {
			mark := "  "
			if indiKey(s) == indiKey(generations[n-1]) {
				mark = "* "
			}
			siblingLines = append(siblingLines, mark+strings.Join(svgLabelLines(s, "%SELF_name1% %SELF_name2%, %SELF_date_place%"), ", "))
		}
	}

	const rowGap = 1.9 // row-to-row vertical gap, as a multiple of boxH
	const coupleGap = 20.0
	const columnGap = 70.0 // extra horizontal gap between columns
	// snakeAmplitude is how far right the "odd" rows of each column's
	// own left-right-left-right snake sit, relative to the "even"
	// rows anchored at that column's own left edge. columnStride (the
	// horizontal space each column, including its own snake, takes
	// up) only depends on boxW, not boxH, since boxW is never shrunk
	// below (see the column/scale search just below) — only boxH/
	// fontSize are, so widening a chain by adding columns always
	// grows the canvas by the same fixed amount per column.
	snakeAmplitude := float64(boxW) * 0.9
	columnStride := snakeAmplitude + float64(boxW)*2 + coupleGap + columnGap

	// landscapeA4Height/Width are roughly a landscape A4 page (297 x
	// 210mm at 96dpi): rather than growing one single column as tall
	// as the full chain needs (impractical to print/view once the
	// chain runs more than a handful of generations), the chain wraps
	// into a new column every time the current one would exceed this
	// height, "snaking" back and forth (see boxX/boxY below) both
	// within a column (left/right) and across columns (down to the
	// bottom of one, then up to the top of the next) rather than
	// overflowing downward indefinitely.
	//
	// The number of columns (and, hand in hand with it, how much
	// boxH/fontSize/the portrait radius need to shrink to still fit
	// landscapeA4Height) is found by starting from a single column
	// and growing the column count one at a time until the resulting
	// rowsPerColumn (= ceil(n/numColumns)) fits within
	// landscapeA4Height without needing to shrink boxH past
	// minBoxHScale (70% of the requested boxH) — favoring the fewest
	// columns (and so the least shrinking) that still fit, rather
	// than always maximizing column count or always keeping the
	// requested box size: a short chain gets a single, full-size
	// column; a long one gradually gains more (narrower-stepping)
	// columns and a somewhat smaller font before resorting to
	// shrinking box height much further. Once numColumns reaches n
	// (one individual per column) there's nothing left to gain by
	// adding more, so that's the hard ceiling regardless of how
	// deep the shrink would otherwise need to go.
	const landscapeA4Height = 794.0
	const minBoxHScale = 0.50
	numColumns := 1
	scale := 1.0
	for {
		rowsPerColumn := (n + numColumns - 1) / numColumns
		// K is how many "boxH*rowGap" steps the column's own height
		// is made of (rowsPerColumn-1 row-to-row gaps, plus the
		// final row's own box height); margin itself also shrinks
		// with scale (since it's sized to fit the portrait), so the
		// fittable equation is:
		//   2*(45 + 0.45*boxH*scale) + boxH*scale*K <= landscapeA4Height
		K := float64(rowsPerColumn-1)*rowGap + 1
		s := (landscapeA4Height - 90) / (float64(boxH) * (0.9 + K))
		if s > 1 {
			s = 1
		}
		if s >= minBoxHScale || numColumns >= n {
			scale = s
			if scale < minBoxHScale {
				// Hit the hard ceiling (numColumns == n) still
				// needing more shrink than minBoxHScale allows: clamp
				// rather than let boxes overlap.
				scale = minBoxHScale
			}
			break
		}
		numColumns++
	}
	scaledBoxH := float64(boxH) * scale
	scaledFontSize := int(math.Round(float64(fontSize) * scale))
	if scaledFontSize < 7 {
		scaledFontSize = 7
	}
	rowsPerColumn := (n + numColumns - 1) / numColumns

	// portraitR is the radius of each box's own little framed photo,
	// hung just above it; margin is grown to leave room for the
	// top-most row's own portrait without it spilling off-canvas.
	portraitR := scaledBoxH * 0.45
	margin := 30.0 + portraitR + 15.0

	// titleFontSize/subtitleFontSize/titleGap reserve extra vertical
	// space at the very top of the canvas for an optional title/
	// subtitle, mirroring PedigreeSVG/FanSVG for visual consistency;
	// topPad shifts every box/branch/sibling-line row down by however
	// much of that space is actually needed (see boxY below), so
	// blank title/subtitle (the common case) leaves the rest of the
	// layout untouched.
	const titleFontSize = 40
	const subtitleFontSize = 28
	const titleGap = 8.0
	titleHeight := 0.0
	if title != "" {
		titleHeight += float64(titleFontSize) * 1.2
	}
	if subtitle != "" {
		titleHeight += float64(subtitleFontSize) * 1.2
	}
	if titleHeight > 0 {
		titleHeight += titleGap
	}
	topPad := titleHeight

	width := margin*2 + float64(numColumns)*columnStride - columnGap
	height := margin*2 + topPad + float64(rowsPerColumn-1)*scaledBoxH*rowGap + scaledBoxH
	if len(siblingLines) > 0 {
		height += float64(scaledFontSize)*1.5*float64(len(siblingLines)) + 20
	}

	// The color legend (if any, see FanSVG) is drawn into the
	// canvas's own top-left corner once width is known. Like
	// PedigreeSVG, "town"/"province"/"country" are deliberately
	// skipped here: every box already carries its own place name as
	// text, so a town/province/country legend would just be
	// redundant clutter (the heatmap modes below still get theirs,
	// since those convey a count scale that isn't otherwise visible
	// on the chart). "gender" is not redundant (sex isn't normally
	// printed on the box), so it gets a legend too.
	const legendFontSize = 11
	var legendSVG string
	switch colorMode {
	case "sources":
		legendSVG = buildHeatLegend(ctx.sourcesMax, legendFontSize, "sources", heatColor)
	case "siblings":
		legendSVG = buildHeatLegend(ctx.siblingsMax, legendFontSize, "siblings", heatColor)
	case "children":
		legendSVG = buildHeatLegend(ctx.childrenMax, legendFontSize, "children", heatColor)
	case "marriage":
		legendSVG = buildHeatLegend(ctx.marriageMax, legendFontSize, "missing marriage dates", warnHeatColor)
	case "warnings":
		legendSVG = buildHeatLegend(ctx.warningsMax, legendFontSize, "warnings", warnHeatColor)
	case "research":
		legendSVG = buildHeatLegend(ctx.researchMax, legendFontSize, "research items", warnHeatColor)
	// "gender" deliberately has no legend here: its two colors
	// (male/female) are self-evident from the boxes' own text labels
	// (every box already names its own individual), so a legend would
	// be pure redundant clutter, unlike the heatmap/categorical modes
	// above which actually need one to convey otherwise-invisible
	// information (a count scale, or which color maps to which town/
	// province/etc).
	case "inbreeding":
		legendSVG = buildInbreedingHeatLegend(ctx.inbreedingMax, legendFontSize)
	}

	boxX := func(gen int) float64 {
		col := gen / rowsPerColumn
		rowInCol := gen % rowsPerColumn
		x := margin + float64(col)*columnStride
		if rowInCol%2 == 1 {
			x += snakeAmplitude
		}
		return x
	}
	boxY := func(gen int) float64 {
		rowInCol := gen % rowsPerColumn
		return margin + topPad + float64(rowInCol)*scaledBoxH*rowGap
	}

	var bd strings.Builder
	fmt.Fprintf(&bd, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %.1f %.1f" font-family="sans-serif">`+"\n", width, height)
	fmt.Fprintf(&bd, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="white"/>`+"\n", width, height)
	bd.WriteString(resolveBG(bg, defaultBG, "image/png", width, height, 1))

	// title/subtitle (see PedigreeSVG) are drawn centered at the very
	// top of the canvas, in the topPad space reserved above.
	if titleHeight > 0 {
		const charWidthFactor = 0.62
		const boxPadX = 20.0
		const boxPadY = 6.0
		maxWidth := width * 0.5
		fitTitle, fitSubtitle := title, subtitle
		if a.g != nil && a.g.Style != nil {
			maxChars := int((maxWidth - 2*boxPadX) / (float64(titleFontSize) * charWidthFactor))
			if maxChars < 1 {
				maxChars = 1
			}
			fitTitle = a.g.Style.FitName(title, maxChars)
			fitSubtitle = a.g.Style.FitName(subtitle, maxChars)
		}
		maxLen := 0
		if n := utf8.RuneCountInString(fitTitle); n > maxLen {
			maxLen = n
		}
		if n := utf8.RuneCountInString(fitSubtitle); n > maxLen {
			maxLen = n
		}
		titleBoxW := float64(maxLen)*float64(titleFontSize)*charWidthFactor + 2*boxPadX
		if titleBoxW > maxWidth {
			titleBoxW = maxWidth
		}
		titleBoxH := titleHeight - titleGap + 2*boxPadY
		titleBoxX := width/2 - titleBoxW/2
		if titleBoxX < 0 {
			titleBoxX = 0
		}
		fmt.Fprintf(&bd, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			titleBoxX, 10-boxPadY, titleBoxW, titleBoxH)
		title, subtitle = fitTitle, fitSubtitle
	}
	titleY := 10.0
	if title != "" {
		titleY += float64(titleFontSize) * 0.9
		fmt.Fprintf(&bd, `<text x="%.1f" y="%.1f" font-size="%d" font-weight="bold" text-anchor="middle" font-family="sans-serif">%s</text>`+"\n",
			width/2, titleY, titleFontSize, svgEscape(title))
		titleY += float64(titleFontSize) * 0.3
	}
	if subtitle != "" {
		titleY += float64(subtitleFontSize) * 0.9
		fmt.Fprintf(&bd, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="middle" font-family="sans-serif" fill="#555">%s</text>`+"\n",
			width/2, titleY, subtitleFontSize, svgEscape(subtitle))
	}

	// Branches, drawn first so every box is painted on top of them.
	for i := 0; i < n-1; i++ {
		x1, y1 := boxX(i)+float64(boxW)/2, boxY(i)+scaledBoxH
		x2, y2 := boxX(i+1)+float64(boxW)/2, boxY(i+1)
		bd.WriteString(roseBranchSVG(x1, y1, x2, y2))
	}

	for i, ind := range generations {
		x, y := boxX(i), boxY(i)
		fill := wedgeFill(ind, colorMode, ctx, "#fdfdfd")
		if i == n-1 {
			fill = wedgeFill(ind, colorMode, ctx, "#ffe8ec")
		}
		var indChunk strings.Builder
		indChunk.WriteString(roseBoxSVG(x, y, float64(boxW), scaledBoxH, scaledFontSize, svgLabelLines(ind, tmpl), fill, 0.92))
		indChunk.WriteString(rosePortraitSVG(x+float64(boxW)/2, y-portraitR-6, portraitR, ind, i*2))
		bd.WriteString(svgLink(ind, linkFn, indChunk.String()))
		if sp := spouse[i]; sp != nil {
			sx := x + float64(boxW) + coupleGap
			var spChunk strings.Builder
			spChunk.WriteString(roseBoxSVG(sx, y, float64(boxW), scaledBoxH, scaledFontSize, svgLabelLines(sp, tmpl), wedgeFill(sp, colorMode, ctx, "#fdfdfd"), 0.92))
			spChunk.WriteString(rosePortraitSVG(sx+float64(boxW)/2, y-portraitR-6, portraitR, sp, i*2+1))
			bd.WriteString(svgLink(sp, linkFn, spChunk.String()))
			fmt.Fprintf(&bd, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="black" stroke-width="1"/>`+"\n",
				x+float64(boxW), y+scaledBoxH/2, sx, y+scaledBoxH/2)
		}
	}

	if len(siblingLines) > 0 {
		lastX, lastY := boxX(n-1), boxY(n-1)+scaledBoxH+20
		lines := make([]string, len(siblingLines))
		for i, l := range siblingLines {
			lines[i] = l
		}
		fmt.Fprintf(&bd, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			lastX-4, lastY-float64(scaledFontSize), float64(boxW)*2+coupleGap+8, float64(scaledFontSize)*1.5*float64(len(lines))+float64(scaledFontSize))
		for idx, l := range lines {
			fmt.Fprintf(&bd, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="start" font-family="sans-serif">%s</text>`+"\n",
				lastX, lastY+float64(idx)*float64(scaledFontSize)*1.5, scaledFontSize, svgEscape(l))
		}
	}

	bd.WriteString(legendSVG)
	bd.WriteString("</svg>\n")
	return fitSVGToRatio(bd.String(), ratio, bg, defaultBG, "image/png")
}

// trunkGraphChain builds the top-down (common ancestor first, down to
// bottom) sequence of boxes plus each one's own spouse along that
// particular lineage, exactly like the "generations"/"spouse" setup
// RoseGraphSVG builds for its single chain (see there): chain is
// rel.ChainA or rel.ChainB, bottom is a or b.
func trunkGraphChain(common, bottom *Indi, chain []*Indi) (generations, spouse []*Indi) {
	generations = []*Indi{common}
	for i := len(chain) - 2; i >= 0; i-- {
		generations = append(generations, chain[i])
	}
	if bottom != nil && indiKey(bottom) != indiKey(common) {
		generations = append(generations, bottom)
	}
	n := len(generations)
	spouse = make([]*Indi, n)
	for i := 0; i < n-1; i++ {
		famcs, err := generations[i+1].Famc()
		if err != nil || len(famcs) == 0 {
			continue
		}
		f := famcs[0]
		h, _ := f.Husband()
		w, _ := f.Wife()
		cur := generations[i]
		if h != nil && indiKey(h) == indiKey(cur) {
			spouse[i] = w
		} else if w != nil && indiKey(w) == indiKey(cur) {
			spouse[i] = h
		}
	}
	return generations, spouse
}

// TrunkGraphSVG renders a's and b's own ancestor chains (see
// FindRelationship/RoseGraphSVG for rel.ChainA/ChainB/Common) as two
// separate, converging lines of boxes: a's chain starts at the
// canvas's top-left and runs downward, drifting rightward generation
// by generation; b's chain starts at the top-right and runs
// downward, drifting leftward; the two meet at rel.Common, drawn once
// at the bottom-center — an upside-down "V"/tree-trunk shape, unlike
// RoseGraphSVG's own single zigzag chain. Boxes are connected by the
// plainer plainBranchSVG stem-only connector (no leaf/thorn
// decorations), unlike RoseGraphSVG's own decorated roseBranchSVG
// connectors. If a (or b) already *is* Common (DepthA==0 / DepthB==0),
// that side has no intermediate boxes: it's just Common itself, still
// anchored at the bottom-center. Every other parameter/behavior
// (tmpl/box sizing/portraits/color stats collected only from the
// boxes actually drawn/title-subtitle/ratio) mirrors RoseGraphSVG
// exactly; see there for details. bg is the one exception: it
// defaults to the style's own embedded "tree" image (via styleImage,
// same default PedigreeSVG itself uses) rather than RoseGraphSVG's
// "building" image, since a bare tree trunk/branches image fits this
// chart's own converging-chains "tree" shape better. Returns "" when
// a or b is nil, or no common ancestor is found within maxDepth.
func TrunkGraphSVG(a, b *Indi, maxDepth int, tmpl string, boxW, boxH, fontSize int, colorMode, bg, style string, title, subtitle string, ratio float64, linkFn LinkFunc) string {
	if a == nil || b == nil {
		return ""
	}
	defaultBG, err := styleImage(style, "tree")
	if err != nil {
		defaultBG, _ = styleImage(DefaultStyle, "tree")
	}
	if maxDepth <= 0 {
		maxDepth = 40
	}
	if boxW <= 0 {
		boxW = 180
	}
	if boxH <= 0 {
		boxH = 55
	}
	if fontSize <= 0 {
		fontSize = 12
	}

	rel, ok := FindRelationship(a, b, maxDepth)
	if !ok {
		return ""
	}

	// genA/spouseA, genB/spouseB are built top-down common-first (see
	// trunkGraphChain), then reversed below so index 0 is a/b itself
	// (the top of the canvas) and the last index is Common (the
	// bottom-center convergence point).
	genA, spouseA := trunkGraphChain(rel.Common, a, rel.ChainA)
	genB, spouseB := trunkGraphChain(rel.Common, b, rel.ChainB)
	reverseIndis := func(s []*Indi) {
		for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
			s[i], s[j] = s[j], s[i]
		}
	}
	reverseIndis(genA)
	reverseIndis(spouseA)
	reverseIndis(genB)
	reverseIndis(spouseB)
	nA, nB := len(genA), len(genB)

	// ctx carries whatever colorMode needs to color each box, exactly
	// like RoseGraphSVG: stats are collected only from the handful of
	// boxes actually drawn (both chains + their spouses + Common,
	// Common counted once), not from a/b's much larger full ancestry.
	chainNodes := make([]*Indi, 0, (nA+nB)*2)
	for i := 0; i < nA; i++ {
		if i == nA-1 {
			continue // Common, added once below
		}
		if genA[i] != nil {
			chainNodes = append(chainNodes, genA[i])
		}
		if spouseA[i] != nil {
			chainNodes = append(chainNodes, spouseA[i])
		}
	}
	for i := 0; i < nB; i++ {
		if i == nB-1 {
			continue // Common, added once below
		}
		if genB[i] != nil {
			chainNodes = append(chainNodes, genB[i])
		}
		if spouseB[i] != nil {
			chainNodes = append(chainNodes, spouseB[i])
		}
	}
	chainNodes = append(chainNodes, rel.Common)
	if commonSpouse := spouseA[nA-1]; commonSpouse != nil {
		chainNodes = append(chainNodes, commonSpouse)
	} else if commonSpouse := spouseB[nB-1]; commonSpouse != nil {
		chainNodes = append(chainNodes, commonSpouse)
	}

	var townCounts map[string]int
	var provinceCounts map[string]int
	var countryCounts map[string]int
	var ctx colorContext
	switch colorMode {
	case "town":
		townCounts = map[string]int{}
		for _, ind := range chainNodes {
			if t := ind.Birth().Town(); t != "" {
				townCounts[t]++
			}
		}
		ctx.townColors = assignCategoricalColors(townCounts)
	case "province":
		provinceCounts = map[string]int{}
		for _, ind := range chainNodes {
			if t := ind.Birth().Province(); t != "" {
				provinceCounts[t]++
			}
		}
		ctx.provinceColors = assignCategoricalColors(provinceCounts)
	case "country":
		countryCounts = map[string]int{}
		for _, ind := range chainNodes {
			if t := ind.Birth().Country(); t != "" {
				countryCounts[t]++
			}
		}
		ctx.countryColors = assignCategoricalColors(countryCounts)
	case "sources":
		for _, ind := range chainNodes {
			if c := ind.SourceCount(); c > ctx.sourcesMax {
				ctx.sourcesMax = c
			}
		}
	case "siblings":
		for _, ind := range chainNodes {
			if c := len(ind.siblings(true)); c > ctx.siblingsMax {
				ctx.siblingsMax = c
			}
		}
	case "children":
		for _, ind := range chainNodes {
			if c := childrenCount(ind); c > ctx.childrenMax {
				ctx.childrenMax = c
			}
		}
	case "marriage":
		for _, ind := range chainNodes {
			if c := missingMarriageCount(ind); c > ctx.marriageMax {
				ctx.marriageMax = c
			}
		}
	case "warnings":
		for _, ind := range chainNodes {
			if c := warningCount(ind); c > ctx.warningsMax {
				ctx.warningsMax = c
			}
		}
	case "research":
		for _, ind := range chainNodes {
			if c := researchCount(ind); c > ctx.researchMax {
				ctx.researchMax = c
			}
		}
	case "gender":
		ctx.genderColors = map[string]string{"Male": "#cfe2f3", "Female": "#f4cccc"}
	case "inbreeding":
		ctx.inbreedingMemo = map[string]float64{}
		for _, ind := range chainNodes {
			if c := inbreedingPermille(ind, ctx.inbreedingMemo); c > ctx.inbreedingMax {
				ctx.inbreedingMax = c
			}
		}
	}

	const rowGap = 1.9 // row-to-row vertical gap, as a multiple of boxH
	const coupleGap = 20.0

	// maxK is the deepest of the two chains' own row count (minus 1):
	// rows are indexed by "distance from Common" (k), shared between
	// both chains, so that whichever chain is deeper sets the
	// canvas's own height, and the shallower one simply starts its
	// own top box further down (closer to Common) rather than
	// stretching to the same full width/height - still converging at
	// the very same bottom-center point either way.
	maxK := nA - 1
	if nB-1 > maxK {
		maxK = nB - 1
	}

	// landscapeA4Height/minBoxHScale (see RoseGraphSVG) bound the
	// canvas's own height by shrinking boxH/fontSize (never boxW -
	// widening isn't needed here, since unlike RoseGraphSVG's own
	// possibly very long single chain, trunkgraph's two chains are
	// hard-bounded by maxDepth and always converge to a single
	// point, so there's no snaking/column-wrapping to do, only a
	// straightforward height-driven shrink).
	const landscapeA4Height = 794.0
	const minBoxHScale = 0.50
	rows := maxK + 1
	K := float64(rows-1)*rowGap + 1
	scale := (landscapeA4Height - 90) / (float64(boxH) * (0.9 + K))
	if scale > 1 {
		scale = 1
	}
	if scale < minBoxHScale {
		scale = minBoxHScale
	}
	scaledBoxH := float64(boxH) * scale
	scaledFontSize := int(math.Round(float64(fontSize) * scale))
	if scaledFontSize < 7 {
		scaledFontSize = 7
	}

	portraitR := scaledBoxH * 0.45
	margin := 30.0 + portraitR + 15.0

	const titleFontSize = 40
	const subtitleFontSize = 28
	const titleGap = 8.0
	titleHeight := 0.0
	if title != "" {
		titleHeight += float64(titleFontSize) * 1.2
	}
	if subtitle != "" {
		titleHeight += float64(subtitleFontSize) * 1.2
	}
	if titleHeight > 0 {
		titleHeight += titleGap
	}
	topPad := titleHeight

	// halfSpread is how far (horizontally) from center each chain's
	// own topmost box sits, when that chain is the deeper of the two
	// (frac == 1, see boxX below); outwardGap additionally reserves
	// room for each chain's own spouse boxes, drawn further outward
	// (away from center) than their own chain's main box, so the two
	// chains' own spouse columns don't visually collide with the
	// opposing chain as they converge. minSpread is a floor on how
	// close the two chains' own boxes are ever allowed to get to one
	// another (everywhere except k == 0, Common itself, which both
	// sides still converge to exactly): without it, the row
	// immediately above Common (k == 1) would sit almost centered
	// (frac == 1/maxK, close to 0 for deep chains), putting the two
	// chains' boxes close enough to overlap each other - minSpread
	// guarantees at least half a box width plus a gap between each
	// chain's own box and the center line at every row from k == 1
	// upward, growing out towards halfSpread for deeper rows exactly
	// as before.
	halfSpread := float64(boxW) * 1.2
	minSpread := float64(boxW)/2 + coupleGap
	if minSpread > halfSpread {
		halfSpread = minSpread
	}
	outwardGap := float64(boxW) + coupleGap
	halfWidth := margin + halfSpread + float64(boxW) + outwardGap
	width := halfWidth * 2
	height := margin*2 + topPad + float64(maxK)*scaledBoxH*rowGap + scaledBoxH
	centerX := width / 2

	boxY := func(k int) float64 {
		row := maxK - k
		return margin + topPad + float64(row)*scaledBoxH*rowGap
	}
	// spreadAt(k) is how far (horizontally) from center row k's own
	// boxes sit: 0 at k == 0 (Common, both chains converge exactly
	// there), minSpread at k == 1 (see minSpread above), growing
	// linearly up to the full halfSpread by k == maxK (the deeper
	// chain's own topmost row) - a shallower chain's own topmost row
	// (k < maxK) simply lands somewhere along that same line instead
	// of reaching all the way to halfSpread.
	spreadAt := func(k int) float64 {
		if k <= 0 {
			return 0
		}
		if maxK <= 1 {
			return minSpread
		}
		frac := float64(k-1) / float64(maxK-1)
		return minSpread + (halfSpread-minSpread)*frac
	}
	// boxXA/boxXB return the left edge x of the chain's own main box
	// at row k (k == 0 at Common, k == n-1 at the chain's own top).
	boxXA := func(k int) float64 {
		return centerX - spreadAt(k) - float64(boxW)/2
	}
	boxXB := func(k int) float64 {
		return centerX + spreadAt(k) - float64(boxW)/2
	}

	const legendFontSize = 11
	var legendSVG string
	switch colorMode {
	case "sources":
		legendSVG = buildHeatLegend(ctx.sourcesMax, legendFontSize, "sources", heatColor)
	case "siblings":
		legendSVG = buildHeatLegend(ctx.siblingsMax, legendFontSize, "siblings", heatColor)
	case "children":
		legendSVG = buildHeatLegend(ctx.childrenMax, legendFontSize, "children", heatColor)
	case "marriage":
		legendSVG = buildHeatLegend(ctx.marriageMax, legendFontSize, "missing marriage dates", warnHeatColor)
	case "warnings":
		legendSVG = buildHeatLegend(ctx.warningsMax, legendFontSize, "warnings", warnHeatColor)
	case "research":
		legendSVG = buildHeatLegend(ctx.researchMax, legendFontSize, "research items", warnHeatColor)
	// "gender" deliberately has no legend here: its two colors
	// (male/female) are self-evident from the boxes' own text labels
	// (every box already names its own individual), so a legend would
	// be pure redundant clutter, unlike the heatmap/categorical modes
	// above which actually need one to convey otherwise-invisible
	// information (a count scale, or which color maps to which town/
	// province/etc).
	case "inbreeding":
		legendSVG = buildInbreedingHeatLegend(ctx.inbreedingMax, legendFontSize)
	}

	var bd strings.Builder
	fmt.Fprintf(&bd, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %.1f %.1f" font-family="sans-serif">`+"\n", width, height)
	fmt.Fprintf(&bd, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="white"/>`+"\n", width, height)
	bd.WriteString(resolveBG(bg, defaultBG, "image/png", width, height, 1))

	if titleHeight > 0 {
		const charWidthFactor = 0.62
		const boxPadX = 20.0
		const boxPadY = 6.0
		maxWidth := width * 0.5
		fitTitle, fitSubtitle := title, subtitle
		if a.g != nil && a.g.Style != nil {
			maxChars := int((maxWidth - 2*boxPadX) / (float64(titleFontSize) * charWidthFactor))
			if maxChars < 1 {
				maxChars = 1
			}
			fitTitle = a.g.Style.FitName(title, maxChars)
			fitSubtitle = a.g.Style.FitName(subtitle, maxChars)
		}
		maxLen := 0
		if n := utf8.RuneCountInString(fitTitle); n > maxLen {
			maxLen = n
		}
		if n := utf8.RuneCountInString(fitSubtitle); n > maxLen {
			maxLen = n
		}
		titleBoxW := float64(maxLen)*float64(titleFontSize)*charWidthFactor + 2*boxPadX
		if titleBoxW > maxWidth {
			titleBoxW = maxWidth
		}
		titleBoxH := titleHeight - titleGap + 2*boxPadY
		titleBoxX := width/2 - titleBoxW/2
		if titleBoxX < 0 {
			titleBoxX = 0
		}
		fmt.Fprintf(&bd, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			titleBoxX, 10-boxPadY, titleBoxW, titleBoxH)
		title, subtitle = fitTitle, fitSubtitle
	}
	titleY := 10.0
	if title != "" {
		titleY += float64(titleFontSize) * 0.9
		fmt.Fprintf(&bd, `<text x="%.1f" y="%.1f" font-size="%d" font-weight="bold" text-anchor="middle" font-family="sans-serif">%s</text>`+"\n",
			width/2, titleY, titleFontSize, svgEscape(title))
		titleY += float64(titleFontSize) * 0.3
	}
	if subtitle != "" {
		titleY += float64(subtitleFontSize) * 0.9
		fmt.Fprintf(&bd, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="middle" font-family="sans-serif" fill="#555">%s</text>`+"\n",
			width/2, titleY, subtitleFontSize, svgEscape(subtitle))
	}

	// drawChain draws one side's own boxes/spouses/portraits and the
	// plainBranchSVG connectors between its own consecutive rows, for
	// i in [0, n-2] (i == n-1 is Common, drawn once separately
	// below, shared by both chains); boxX gives the chain's own main
	// box's left edge at row k, outward is the horizontal direction
	// (-1 for A/left-drifting, +1 for B/right-drifting) its own
	// spouse box is placed further away from center in.
	drawChain := func(gen, spouse []*Indi, boxX func(int) float64, outward float64, idSeedBase int) {
		n := len(gen)
		for i := 0; i < n-1; i++ {
			k1, k2 := n-1-i, n-1-(i+1)
			x1, y1 := boxX(k1)+float64(boxW)/2, boxY(k1)+scaledBoxH
			x2, y2 := boxX(k2)+float64(boxW)/2, boxY(k2)
			if i+1 == n-1 {
				x2, y2 = centerX, boxY(0)
			}
			bd.WriteString(plainBranchSVG(x1, y1, x2, y2))
		}
		for i := 0; i < n-1; i++ {
			k := n - 1 - i
			x, y := boxX(k), boxY(k)
			ind := gen[i]
			fill := wedgeFill(ind, colorMode, ctx, "#fdfdfd")
			var indChunk strings.Builder
			indChunk.WriteString(roseBoxSVG(x, y, float64(boxW), scaledBoxH, scaledFontSize, svgLabelLines(ind, tmpl), fill, 0.92))
			indChunk.WriteString(rosePortraitSVG(x+float64(boxW)/2, y-portraitR-6, portraitR, ind, idSeedBase+i*2))
			bd.WriteString(svgLink(ind, linkFn, indChunk.String()))
			if sp := spouse[i]; sp != nil {
				sx := x + outward*(float64(boxW)+coupleGap)
				var spChunk strings.Builder
				spChunk.WriteString(roseBoxSVG(sx, y, float64(boxW), scaledBoxH, scaledFontSize, svgLabelLines(sp, tmpl), wedgeFill(sp, colorMode, ctx, "#fdfdfd"), 0.92))
				spChunk.WriteString(rosePortraitSVG(sx+float64(boxW)/2, y-portraitR-6, portraitR, sp, idSeedBase+i*2+1))
				bd.WriteString(svgLink(sp, linkFn, spChunk.String()))
				lx1, lx2 := x, sx
				if outward < 0 {
					lx1, lx2 = sx+float64(boxW), x
				} else {
					lx1, lx2 = x+float64(boxW), sx
				}
				fmt.Fprintf(&bd, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="black" stroke-width="1"/>`+"\n",
					lx1, y+scaledBoxH/2, lx2, y+scaledBoxH/2)
			}
		}
	}
	drawChain(genA, spouseA, boxXA, -1, 0)
	drawChain(genB, spouseB, boxXB, 1, 10000)

	// Common, shared by both chains, drawn once at the bottom-center,
	// together with their own spouse (whichever of spouseA[nA-1]/
	// spouseB[nB-1] is non-nil - both are "Common's spouse along
	// that side's own lineage", computed by trunkGraphChain exactly
	// like every other row's spouse, so either one, if present, is
	// the same individual), drawn to Common's right the same way
	// every other row draws its own spouse.
	{
		x, y := centerX-float64(boxW)/2, boxY(0)
		fill := wedgeFill(rel.Common, colorMode, ctx, "#ffe8ec")
		var commonChunk strings.Builder
		commonChunk.WriteString(roseBoxSVG(x, y, float64(boxW), scaledBoxH, scaledFontSize, svgLabelLines(rel.Common, tmpl), fill, 0.92))
		commonChunk.WriteString(rosePortraitSVG(x+float64(boxW)/2, y-portraitR-6, portraitR, rel.Common, 99999))
		bd.WriteString(svgLink(rel.Common, linkFn, commonChunk.String()))
		commonSpouse := spouseA[nA-1]
		if commonSpouse == nil {
			commonSpouse = spouseB[nB-1]
		}
		if commonSpouse != nil {
			sx := x + float64(boxW) + coupleGap
			var spChunk strings.Builder
			spChunk.WriteString(roseBoxSVG(sx, y, float64(boxW), scaledBoxH, scaledFontSize, svgLabelLines(commonSpouse, tmpl), wedgeFill(commonSpouse, colorMode, ctx, "#fdfdfd"), 0.92))
			spChunk.WriteString(rosePortraitSVG(sx+float64(boxW)/2, y-portraitR-6, portraitR, commonSpouse, 99998))
			bd.WriteString(svgLink(commonSpouse, linkFn, spChunk.String()))
			fmt.Fprintf(&bd, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="black" stroke-width="1"/>`+"\n",
				x+float64(boxW), y+scaledBoxH/2, sx, y+scaledBoxH/2)
		}
	}

	bd.WriteString(legendSVG)
	bd.WriteString("</svg>\n")
		return fitSVGToRatio(bd.String(), ratio, bg, defaultBG, "image/png")
	}
	
	
	// FanSVG renders a compact half-circle (180°) ancestor fan chart for
// i, up to depth generations (minimum 0, since depth 0 just draws i
// itself as a center circle with no rings; maximum 10, silently
// clamped down, since the number of wedges per ring doubles with
// every further generation and quickly becomes impractical both to
// render and to actually read — see the "fan" CLI operation, which
// rejects depth > 10 outright instead of silently clamping it): i
// itself as a center circle, and each
// further generation as an outer ring, split into twice as many
// wedges as the previous one (the father's side towards the left, the
// mother's towards the right). tmpl customizes the per-individual
// label (see svgLabelLines; "" uses the default name+dates label).
// fontSize (the size used for i itself and generation 1; it shrinks
// by one point per further generation up to generation 6, then from
// generation 7 on by four points per generation, floored at 3 — or at
// 2 from generation 10 on, since otherwise generations 7-9 and 10+
// would all get clamped to the same minimum) and ringWidth (both in
// SVG user units/pixels) default to 11 and 90 when <= 0. colorMode
// selects wedge fill coloring (see wedgeFill; "" for plain white/grey,
// the default), always drawn at a fixed 80% fill-opacity (ie. 20%
// transparent) regardless of colorMode, so a background image (see
// bg below) shows through the chart's own shapes rather than being
// hidden behind them. bg selects the background image (see
// resolveBG): ""
// (the default) uses the embedded "building" image for the chosen
// style (see styleImage/DefaultStyle), "none" disables any
// background, anything else names a .jpg/.jpeg/.png file to use
// instead (see svgBackgroundImage); unreadable/unrecognized files
// fall back to no
// background. Either way, the image (its own aspect ratio preserved,
// fully opaque) is scaled to exactly fill the canvas's height and
// horizontally centered; an explicit clip-path then crops off
// whatever spills past the canvas's own left/right edges, so it
// fits vertically without growing the chart's own bounds. From
// generation 7 onwards, each label is also
// left-aligned and anchored at whichever ring edge its reading
// direction starts from (the inner edge on the mother's/right side,
// which reads outward; the outer edge on the father's/left side,
// which reads inward, see below), with a small padding so it doesn't
// start flush against that edge; it also no longer stacks its usual 3
// lines: generation 7 folds them down to 2 (name on one, place+date
// on the other), and generation 8 onwards folds them all the way down
// to a single row, since by then wedges no longer have room to stack
// several lines or to center text without it spilling past either
// edge, into a neighboring generation's wedge. Wedge borders also get
// gradually slimmer with depth (1px at generation 1, linearly down to
// 0.4px by generation 10, staying there beyond), since otherwise the
// many thin, tightly packed wedges of the outer rings would look
// cluttered. Rings are not all the same height: generations 1-3 are
// drawn thinner (70% of ringWidth, since their wide wedges don't need
// the extra room) while generation 4 onwards are drawn slightly
// taller (115% of ringWidth), to leave more room for the tangential
// text used from there on (see below). Each wedge's text is rotated
// to lie along its own bisector (radially) up through generation 3:
// wedges on the mother's/right side rotate clockwise ("right"),
// wedges on the father's/left side rotate counter-clockwise ("left"),
// by an amount that grows with depth as wedges narrow. From
// generation 4 onwards, text instead rotates a further 90° on top of
// that: "right" (clockwise) on the mother's side, "left"
// (counter-clockwise) on the father's side, ie. runs tangentially
// (along the arc, pointing "forward" rather than outward/inward)
// rather than radially, since by then wedges are too narrow (in the
// radial direction) to fit text running outward but still have
// enough arc length to fit it running sideways. Ancestors missing
// from the GEDCOM simply leave their wedge (and everything behind it)
// blank.
func (i *Indi) FanSVG(depth int, tmpl string, fontSize, ringWidth int, colorMode, bg, style string, title, subtitle string, ratio float64, linkFn LinkFunc) string {
	if i == nil {
		return ""
	}
	defaultBG, err := styleImage(style, "building")
	if err != nil {
		defaultBG, _ = styleImage(DefaultStyle, "building")
	}
	if depth < 0 {
		depth = 0
	}
	if depth > 10 {
		// 10 is the hard limit: beyond it the exponentially growing
		// number of wedges per ring (1024 at generation 10 already)
		// makes the chart impractically crowded/slow to both render
		// and actually read, so callers (see the "fan" CLI operation)
		// are expected to reject depth > 10 themselves; this is just
		// a defensive fallback for any other caller of FanSVG.
		depth = 10
	}
	if fontSize <= 0 {
		fontSize = 11
	}
	if ringWidth <= 0 {
		ringWidth = 90
	}
	// wedgeOpacity is the default fill-opacity for the root circle and
	// every wedge: 80% opaque (ie. 20% transparent), so a background
	// image (see resolveBG/bg) shows through the chart's own
	// shapes — the background stays fully opaque; it's the fan's own
	// wedges that are see-through here, not the other way around.
	const wedgeOpacity = 0.8
	const minFontSize = 3
	const minFontSizeDeep = 2 // from generation 10 on
	genFontSize := func(gen int) int {
		var fs int
		if gen < 7 {
			fs = fontSize - (gen - 1)
		} else if gen == depth {
			// The last/outermost ring always folds its label down to
			// a single row (see genLabelLines), which needs far less
			// vertical room than the stacked lines non-final deep
			// rings still have to fit — so it gets the same gentle
			// 1pt/gen falloff generations 1-6 use, rather than the
			// steeper 4pt/gen below, affording a noticeably larger,
			// more readable font on that final ring.
			fs = fontSize - (gen - 1)
		} else {
			// From generation 7 on (except the last ring, above),
			// shrink four times as fast (4pt/gen instead of 1pt/gen),
			// since wedges get much slimmer there and labels also
			// lose their stacking room (see below), needing to shed
			// width faster than height.
			fs = fontSize - 6 - (gen-6)*4
		}
		floor := minFontSize
		if gen >= 10 {
			// By generation 10 even the floor needs to shrink
			// further, or labels there end up no smaller than
			// generations 7-9 (which otherwise all get clamped to
			// the same minimum).
			floor = minFontSizeDeep
		}
		if fs < floor {
			fs = floor
		}
		return fs
	}

	// genLabelLines is svgLabelLines, except from generation 7 on
	// labels no longer stack their usual 3 lines: the last/outermost
	// ring (gen == depth) always folds all the way down to a single
	// row regardless of how deep it already is, since it gets its own
	// larger font (see genFontSize) precisely because it no longer
	// needs to stack anything; any other (non-final) generation 7
	// instead folds down to 2 lines (name on one, place+date on the
	// other), and generation 8 onwards (still non-final) folds all
	// the way down to a single row too, since there's no longer room
	// even for 2. When tmpl is the default, dedicated 2-line/1-line
	// templates are used instead (both still carrying the birthplace,
	// which the normal 3-line default doesn't); when tmpl was
	// explicitly given, its lines are simply re-joined (into 2, then
	// 1) instead.
	genLabelLines := func(ind *Indi, gen int) []string {
		if gen < 7 {
			return svgLabelLines(ind, tmpl)
		}
		if gen == depth {
			if tmpl == "" {
				return svgLabelLines(ind, "%SELF_name1% %SELF_name2%, %SELF_date_place%")
			}
			return []string{strings.Join(svgLabelLines(ind, tmpl), " ")}
		}
		if gen == 7 {
			if tmpl == "" {
				return svgLabelLines(ind, "%SELF_name1% %SELF_name2%|%SELF_date_place%")
			}
			lines := svgLabelLines(ind, tmpl)
			return foldLines(lines, 2)
		}
		if tmpl == "" {
			return svgLabelLines(ind, "%SELF_name1% %SELF_name2%, %SELF_date_place%")
		}
		return []string{strings.Join(svgLabelLines(ind, tmpl), " ")}
	}

	// ringHeight is the radial thickness of generation gen's ring:
	// thinner for the first 3 (wide) generations, slightly taller from
	// generation 4 on (narrower wedges, tangential text).
	ringHeight := func(gen int) float64 {
		if gen <= 3 {
			return float64(ringWidth) * 0.7
		}
		return float64(ringWidth) * 1.15
	}

	rootR := float64(ringWidth) * 0.6
	// townCounts/sourcesMax are only computed when the corresponding
	// colorMode actually needs them; ctx then carries whatever was
	// computed through to wedgeFill. The matching legend markup is
	// built once width (the canvas size) is known, just below.
	var townCounts map[string]int
	var provinceCounts map[string]int
	var countryCounts map[string]int
	var ctx colorContext
	switch colorMode {
	case "town":
		townCounts = collectTownCounts(i, depth)
		ctx.townColors = assignCategoricalColors(townCounts)
	case "province":
		provinceCounts = collectProvinceCounts(i, depth)
		ctx.provinceColors = assignCategoricalColors(provinceCounts)
	case "country":
		countryCounts = collectCountryCounts(i, depth)
		ctx.countryColors = assignCategoricalColors(countryCounts)
	case "sources":
		ctx.sourcesMax = collectSourcesMax(i, depth)
	case "siblings":
		ctx.siblingsMax = collectSiblingsMax(i, depth)
	case "children":
		ctx.childrenMax = collectChildrenMax(i, depth)
	case "marriage":
		ctx.marriageMax = collectMarriageMax(i, depth)
	case "warnings":
		ctx.warningsMax = collectWarningsMax(i, depth)
	case "research":
		ctx.researchMax = collectResearchMax(i, depth)
	case "gender":
		ctx.genderColors = map[string]string{"Male": "#cfe2f3", "Female": "#f4cccc"}
	case "inbreeding":
		ctx.inbreedingMemo = map[string]float64{}
		ctx.inbreedingMax = collectInbreedingMax(i, depth, ctx.inbreedingMemo)
	}
	// ringOffset[g] is the radius at the outer edge of generation g
	// (ringOffset[0] is the root circle's own radius).
	ringOffset := make([]float64, depth+1)
	ringOffset[0] = rootR
	for g := 1; g <= depth; g++ {
		ringOffset[g] = ringOffset[g-1] + ringHeight(g)
	}
	outerR := ringOffset[depth]
	// titleFontSize/subtitleFontSize/titleGap reserve extra vertical
	// space at the very top of the canvas for an optional title/
	// subtitle, same sizes/style as PedigreeSVG, for visual
	// consistency between chart types; topPad shifts the whole
	// half-circle (cy, and so everything else, which is all computed
	// relative to cx/cy) down by however much of that space is
	// actually needed, so blank title/subtitle (the common case)
	// leaves the rest of the layout untouched.
	const titleFontSize = 40
	const subtitleFontSize = 28
	const titleGap = 8.0
	titleHeight := 0.0
	if title != "" {
		titleHeight += float64(titleFontSize) * 1.2
	}
	if subtitle != "" {
		titleHeight += float64(subtitleFontSize) * 1.2
	}
	if titleHeight > 0 {
		titleHeight += titleGap
	}
	topPad := titleHeight
	cx, cy := outerR+10, outerR+10+topPad
	width, height := cx*2, cy+rootR+10
	// The color legend (if any) is drawn into the chart's own
	// top-left/top-right corners (see buildLegend/buildSourcesLegend),
	// which the half-circle shape otherwise leaves empty, so the
	// canvas doesn't need to grow to fit it.
	const legendFontSize = 11
	var legendSVG string
	switch colorMode {
	case "town":
		legendSVG = buildLegend(townCounts, ctx.townColors, legendFontSize, width)
	case "province":
		legendSVG = buildLegend(provinceCounts, ctx.provinceColors, legendFontSize, width)
	case "country":
		legendSVG = buildLegend(countryCounts, ctx.countryColors, legendFontSize, width)
	case "sources":
		legendSVG = buildHeatLegend(ctx.sourcesMax, legendFontSize, "sources", heatColor)
	case "siblings":
		legendSVG = buildHeatLegend(ctx.siblingsMax, legendFontSize, "siblings", heatColor)
	case "children":
		legendSVG = buildHeatLegend(ctx.childrenMax, legendFontSize, "children", heatColor)
	case "marriage":
		legendSVG = buildHeatLegend(ctx.marriageMax, legendFontSize, "missing marriage dates", warnHeatColor)
	case "warnings":
		legendSVG = buildHeatLegend(ctx.warningsMax, legendFontSize, "warnings", warnHeatColor)
	case "research":
		legendSVG = buildHeatLegend(ctx.researchMax, legendFontSize, "research items", warnHeatColor)
	// "gender" deliberately has no legend here: its two colors
	// (male/female) are self-evident from the boxes' own text labels
	// (every box already names its own individual), so a legend would
	// be pure redundant clutter, unlike the heatmap/categorical modes
	// above which actually need one to convey otherwise-invisible
	// information (a count scale, or which color maps to which town/
	// province/etc).
	case "inbreeding":
		legendSVG = buildInbreedingHeatLegend(ctx.inbreedingMax, legendFontSize)
	}
	rad := math.Pi / 180

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %.1f %.1f" font-family="sans-serif">`+"\n", width, height)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="white"/>`+"\n", width, height)
	b.WriteString(resolveBG(bg, defaultBG, "image/png", width, height, 1))

	// title/subtitle (see PedigreeSVG for the full rationale) are
	// drawn centered at the very top of the canvas, in the topPad
	// space reserved above: title bold and larger, subtitle plain and
	// in a softer grey right below it when both are given, each first
	// shrunk to fit within half the canvas's own width via
	// Style.FitName, with a semi-transparent white box behind the
	// whole block so it stays readable over a busy background.
	if titleHeight > 0 {
		const charWidthFactor = 0.62
		const boxPadX = 20.0
		const boxPadY = 6.0
		maxWidth := width * 0.5
		fitTitle, fitSubtitle := title, subtitle
		if i.g != nil && i.g.Style != nil {
			maxChars := int((maxWidth - 2*boxPadX) / (float64(titleFontSize) * charWidthFactor))
			if maxChars < 1 {
				maxChars = 1
			}
			fitTitle = i.g.Style.FitName(title, maxChars)
			fitSubtitle = i.g.Style.FitName(subtitle, maxChars)
		}
		maxLen := 0
		if n := utf8.RuneCountInString(fitTitle); n > maxLen {
			maxLen = n
		}
		if n := utf8.RuneCountInString(fitSubtitle); n > maxLen {
			maxLen = n
		}
		titleBoxW := float64(maxLen)*float64(titleFontSize)*charWidthFactor + 2*boxPadX
		if titleBoxW > maxWidth {
			titleBoxW = maxWidth
		}
		titleBoxH := titleHeight - titleGap + 2*boxPadY
		titleBoxX := width/2 - titleBoxW/2
		if titleBoxX < 0 {
			titleBoxX = 0
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			titleBoxX, 10-boxPadY, titleBoxW, titleBoxH)
		title, subtitle = fitTitle, fitSubtitle
	}
	titleY := 10.0
	if title != "" {
		titleY += float64(titleFontSize) * 0.9
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" font-weight="bold" text-anchor="middle" font-family="sans-serif">%s</text>`+"\n",
			width/2, titleY, titleFontSize, svgEscape(title))
		titleY += float64(titleFontSize) * 0.3
	}
	if subtitle != "" {
		titleY += float64(subtitleFontSize) * 0.9
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="middle" font-family="sans-serif" fill="#555">%s</text>`+"\n",
			width/2, titleY, subtitleFontSize, svgEscape(subtitle))
	}

	{
		var rootChunk strings.Builder
		fmt.Fprintf(&rootChunk, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s" fill-opacity="%.2f" stroke="black"/>`+"\n", cx, cy, rootR, wedgeFill(i, colorMode, ctx, "#eee"), wedgeOpacity)
		rootChunk.WriteString(svgText(cx, cy, fontSize, "middle", svgLabelLines(i, tmpl), 0))
		b.WriteString(svgLink(i, linkFn, rootChunk.String()))
	}

	x := func(r, a float64) float64 { return cx + r*math.Sin(a*rad) }
	y := func(r, a float64) float64 { return cy - r*math.Cos(a*rad) }

	var walk func(ind *Indi, idx, gen int)
	walk = func(ind *Indi, idx, gen int) {
		if ind == nil || gen > depth {
			return
		}
		n := 1 << uint(gen)
		span := 180.0 / float64(n)
		a0 := -90 + float64(idx)*span
		a1 := a0 + span
		rIn := ringOffset[gen-1]
		rOut := ringOffset[gen]

		x1o, y1o := x(rOut, a0), y(rOut, a0)
		x2o, y2o := x(rOut, a1), y(rOut, a1)
		x1i, y1i := x(rIn, a1), y(rIn, a1)
		x2i, y2i := x(rIn, a0), y(rIn, a0)

		// Wedge borders gradually get slimmer with depth: full 1px at
		// generation 1, linearly down to 0.4px by generation 10 (and
		// staying there for any deeper generation), since otherwise
		// the many thin, tightly packed wedges of the outer rings
		// would look cluttered/overly bold at a flat 1px stroke.
		strokeWidth := 1.0 - 0.6*float64(gen-1)/9.0
		if strokeWidth < 0.4 {
			strokeWidth = 0.4
		}
		var wedgeChunk strings.Builder
		fmt.Fprintf(&wedgeChunk, `<path d="M %.1f %.1f A %.1f %.1f 0 0 1 %.1f %.1f L %.1f %.1f A %.1f %.1f 0 0 0 %.1f %.1f Z" fill="%s" fill-opacity="%.2f" stroke="black" stroke-width="%.2f"/>`+"\n",
			x1o, y1o, rOut, rOut, x2o, y2o, x1i, y1i, rIn, rIn, x2i, y2i, wedgeFill(ind, colorMode, ctx, "#fff"), wedgeOpacity, strokeWidth)

		// mid is the wedge's own bisector angle (0 = straight up,
		// negative = father's/left side, positive = mother's/right
		// side): rotating text by exactly this angle keeps each label
		// running along its wedge, swinging further right or further
		// left (and more so) the narrower/deeper the wedge is. From
		// generation 4 on, rotate a further 90° on top of that instead
		// (tangentially): "right" (clockwise, mid-90) on the mother's
		// side, "left" (counter-clockwise, mid+90) on the father's
		// side, so each label still points "forward" along the arc
		// rather than away from the chart.
		mid := (a0 + a1) / 2
		rot := mid
		if gen >= 4 {
			if mid >= 0 {
				rot = mid - 90
			} else {
				rot = mid + 90
			}
		}
		midR := (rIn + rOut) / 2
		// From generation 7 on, labels are left-aligned starting at
		// the wedge's near edge (rather than centered on its middle
		// radius), since by then they're single-row and run
		// tangentially: starting from that edge gives them the
		// wedge's full arc length to extend into, instead of only
		// half of it on either side of a centered anchor. Which edge
		// is "near" depends on the side: the mother's/right side reads
		// outward (rot=mid-90 points away from center), so it starts
		// at the inner edge; the father's/left side reads inward
		// (rot=mid+90 points towards center), so it must start at the
		// outer edge instead, or its text would run past the inner
		// edge into the previous generation's wedge.
		anchor := "middle"
		textR := midR
		if gen >= 7 {
			anchor = "start"
			// A small padding so the label doesn't start flush
			// against the ring's edge line, leaving a visible gap.
			const startPad = 4.0
			if mid >= 0 {
				textR = rIn + startPad
			} else {
				textR = rOut - startPad
			}
		}
		lines := genLabelLines(ind, gen)
		if gen == depth && gen >= 7 && ind != nil && ind.g != nil && ind.g.Style != nil {
			// The last/outermost ring's single-row label (see
			// genLabelLines/genFontSize above) is additionally
			// shrunk down to 70% of its own length, via the same
			// abbreviation/truncation mechanism used for pedigree
			// boxes (see Style.FitName/fitTextToBox): known given
			// names are abbreviated first (eg. "Maria" -> "Mª"), then
			// the rightmost word dropped if still too long, and only
			// as a last resort a single word cut mid-way — so the
			// chart's outermost, most crowded ring doesn't have its
			// labels overlapping/overflowing nearly as far past their
			// own wedge as they otherwise naturally would.
			const fitFraction = 0.70
			fitted := make([]string, len(lines))
			for idx, l := range lines {
				maxChars := int(float64(utf8.RuneCountInString(l)) * fitFraction)
				if maxChars < 1 {
					maxChars = 1
				}
				fitted[idx] = ind.g.Style.FitName(l, maxChars)
			}
			lines = fitted
		}
		wedgeChunk.WriteString(svgText(x(textR, mid), y(textR, mid), genFontSize(gen), anchor, lines, rot))
		b.WriteString(svgLink(ind, linkFn, wedgeChunk.String()))

		walk(ind.GetRelated("F"), idx*2, gen+1)
		walk(ind.GetRelated("M"), idx*2+1, gen+1)
	}
	walk(i.GetRelated("F"), 0, 1)
	walk(i.GetRelated("M"), 1, 1)

	b.WriteString(legendSVG)
	b.WriteString("</svg>\n")
	return fitSVGToRatio(b.String(), ratio, bg, defaultBG, "image/png")
}

// PedigreeSVG renders a compact "hourglass" rectangular ancestor tree
// for i, up to depth generations (minimum 1, since depth 0 would
// leave no father/mother to show; maximum 9, silently clamped down,
// since the number of stacked boxes per side doubles with every
// further generation and quickly becomes impractical both to render
// and to actually read — see the "pedigree" CLI operation, which
// rejects depth > 9 outright instead of silently clamping it): i's
// father is placed just left of
// center, i's mother just right of center, and each ancestor
// generation beyond them expands further outward — father's own
// ancestors to the left, mother's to the right — each still showing
// their own father above and mother below (recursively), connected by
// manhattan-style (axis-aligned, right-angle) arrows running from
// each box's own center towards its father's/mother's box center
// (arrowhead pointing at the ancestor), mirroring the previous
// single-sided layout on both halves independently. The arrows are
// drawn before any box, so every box is painted on top of them and
// hides whatever portion of an arrow would otherwise run underneath
// it (including the arrowhead itself, which ends up tucked just
// inside the ancestor box it points to). showSiblings/showSelf (both
// default false if simply left as zero values) independently control
// the plain-text box list drawn below the father/mother row,
// centered between them, ordered from youngest to oldest (the
// reverse of sortIndis' usual oldest-first order): showSiblings adds
// i's other siblings (from i's first FAMC family) to that list, and
// showSelf adds i itself (marked "* ", see Fam.Summary); with both
// false (the common "ancestors only" case), no such list/box is drawn
// at all and i itself never appears anywhere on the chart. tmpl
// customizes the per-individual label (see svgLabelLines). bg selects
// the background image (see resolveBG): "" (the default) uses the
// embedded "tree" image for the chosen style (see
// styleImage/DefaultStyle), "none"
// disables any background, anything else names a .jpg/.jpeg/.png file
// to use instead (see svgBackgroundImage); unreadable/unrecognized
// files fall back to no background. Either way, the image (its own
// aspect ratio preserved) is scaled to exactly fill the canvas's
// height and horizontally centered, with whatever spills past its
// left/right edges simply clipped. boxOpacity (0-1) sets
// every box's fill-opacity (box borders/text stay fully opaque),
// defaulting to 1 (fully opaque) when <= 0 or > 1 — handy together
// with bg so the background image shows through the boxes a bit.
// boxW/boxH (box size) and fontSize default to 150/50/11 when <= 0.
// If the chart's naive total height (at those sizes) would exceed a
// landscape A4 page (roughly 794 SVG units, ie. 210mm at 96dpi),
// boxH, fontSize and the vertical gaps between boxes/sibling lines
// are all shrunk together (down to a readable floor) to fit back
// within that height, the same way FanSVG shrinks its own font size
// as depth grows — boxW/the overall width is left alone, since only
// vertical space is the concern here. Ancestors missing from the
// GEDCOM simply leave their box (and everything behind it, including
// any arrow that would've pointed at it) blank. title/subtitle, when
// non-blank, are drawn centered at the very top of the canvas (title
// bold at 40pt, subtitle plain in a softer grey at 28pt right below
// it), each first shrunk (via Style.FitName, same abbreviation/
// truncation mechanism used elsewhere) to fit within half the
// canvas's own width, so the title block shares the top of the chart
// with the tree rather than spanning edge to edge over it; a single
// semi-transparent white box is then drawn behind the whole
// (possibly shrunk) block, sized to roughly fit the longer of the
// two, so it stays readable over a busy background photo, same idea
// as the legend boxes elsewhere. Either way the whole rest of the
// layout is pushed down to make room. Left blank (the default),
// neither reserves nor draws anything.
func (i *Indi) PedigreeSVG(depth int, tmpl string, boxW, boxH, fontSize int, colorMode, bg, style string, boxOpacity float64, showSiblings, showSelf bool, title, subtitle string, ratio float64, linkFn LinkFunc) string {

	if i == nil {
		return ""
	}
	defaultBG, err := styleImage(style, "tree")
	if err != nil {
		defaultBG, _ = styleImage(DefaultStyle, "tree")
	}
	if depth < 1 {
		depth = 1
	}
	if depth > 9 {
		// 9 is the hard limit: beyond it the exponentially growing
		// number of stacked boxes per side (256 at depth 9 already)
		// makes the chart impractically tall/slow to both render and
		// actually read, so callers (see the "pedigree" CLI operation)
		// are expected to reject depth > 9 themselves; this is just a
		// defensive fallback for any other caller of PedigreeSVG.
		depth = 9
	}
	if boxW <= 0 {
		boxW = 150
	}
	if boxH <= 0 {
		boxH = 50
	}
	if fontSize <= 0 {
		fontSize = 11
	}
	if boxOpacity <= 0 || boxOpacity > 1 {
		boxOpacity = 1
	}

	// townCounts/ctx (see FanSVG, which this mirrors exactly) are
	// only computed when colorMode actually needs them; the matching
	// legend markup is built once width (the canvas size) is known,
	// just below.
	var townCounts map[string]int
	var provinceCounts map[string]int
	var countryCounts map[string]int
	var ctx colorContext
	switch colorMode {
	case "town":
		townCounts = collectTownCounts(i, depth)
		ctx.townColors = assignCategoricalColors(townCounts)
	case "province":
		provinceCounts = collectProvinceCounts(i, depth)
		ctx.provinceColors = assignCategoricalColors(provinceCounts)
	case "country":
		countryCounts = collectCountryCounts(i, depth)
		ctx.countryColors = assignCategoricalColors(countryCounts)
	case "sources":
		ctx.sourcesMax = collectSourcesMax(i, depth)
	case "siblings":
		ctx.siblingsMax = collectSiblingsMax(i, depth)
	case "children":
		ctx.childrenMax = collectChildrenMax(i, depth)
	case "marriage":
		ctx.marriageMax = collectMarriageMax(i, depth)
	case "warnings":
		ctx.warningsMax = collectWarningsMax(i, depth)
	case "research":
		ctx.researchMax = collectResearchMax(i, depth)
	case "gender":
		ctx.genderColors = map[string]string{"Male": "#cfe2f3", "Female": "#f4cccc"}
	case "inbreeding":
		ctx.inbreedingMemo = map[string]float64{}
		ctx.inbreedingMax = collectInbreedingMax(i, depth, ctx.inbreedingMemo)
	}

	const gapX = 15.0
	const gapCenter = 60.0
	const leftPad = 10.0
	const defaultRowGap = 10.0

	// i's sibling group, youngest-first (reverse of siblings()'s
	// usual oldest-first order), built according to showSiblings/
	// showSelf (see PedigreeSVG): showSiblings adds i's other
	// siblings, showSelf adds i itself (marked "* ", see
	// Fam.Summary); with both false, sibs stays empty and no such box
	// list is drawn at all. Each is drawn as its own full-size (boxW
	// x boxH), 3-row box, same style/size as father/mother's own box
	// (see drawBox), stacked with the same defaultRowGap between
	// them, growing downward starting right below father/mother's own
	// box (rather than after the whole ancestors area, which would
	// otherwise leave a lot of empty space above the sibling column
	// whenever deeper generations make ancestorsHeight much taller
	// than father/mother's own row needs).
	var sibs []*Indi
	switch {
	case showSiblings:
		sibs = i.siblings(!showSelf)
	case showSelf:
		sibs = []*Indi{i}
	}
	for a, b := 0, len(sibs)-1; a < b; a, b = a+1, b-1 {
		sibs[a], sibs[b] = sibs[b], sibs[a]
	}
	sibsSpan := func(n int) float64 {
		if n == 0 {
			return 0
		}
		return float64(n) * (float64(boxH) + defaultRowGap)
	}

	// Only the deepest generations actually need to shrink: this
	// layout stacks "1<<(sideGen-1)" boxes within the very same
	// overall vertical span at every generation (same idea as a
	// complete binary tree), so shallow generations (father/mother,
	// grandparents, ...) always have plenty of room regardless of
	// depth — only generations deep enough that their own slot can no
	// longer fit a full-size box need shrinking, and only exactly as
	// much as their own slot forces. ancestorsHeight itself is only
	// reduced below its natural (full box size) height when even that
	// isn't enough to fit a landscape A4 page (210mm @ 96dpi) overall;
	// past a certain depth even the shrink floor isn't enough and the
	// chart grows tall again anyway (there's only so far a box can
	// shrink and stay readable).
	const targetHeight = 794.0
	const minBoxH = 10.0
	const minFontSize = 3.0
	const minRowGap = 2.0
	leaves := 1 << uint(depth-1) // deepest generation's box count, per side
	ancestorsHeight := float64(leaves) * (float64(boxH) + defaultRowGap)
	if ancestorsHeight+2*leftPad > targetHeight {
		desired := targetHeight - 2*leftPad
		minPossible := float64(leaves) * (minBoxH + minRowGap)
		if desired < minPossible {
			desired = minPossible
		}
		ancestorsHeight = desired
	}

	// genBoxSize returns the box height/font size/row gap a
	// generation with n boxes sharing ancestorsHeight should actually
	// use: the full defaults when its own slot is roomy enough, or a
	// shrunk (but floored) size scaled to fit its slot otherwise.
	// Generation 5 additionally always uses a somewhat smaller font
	// than its box size alone would otherwise call for (its name
	// still gets the full box, just set a bit smaller), easing the
	// transition into generation 6's two-line and generation 7+'s
	// single-line folding (see genLabelLines).
	genBoxSize := func(n, sideGen int) (boxHGen float64, fontGen int, rowGapGen float64) {
		slot := ancestorsHeight / float64(n)
		if slot >= float64(boxH)+defaultRowGap {
			boxHGen, fontGen, rowGapGen = float64(boxH), fontSize, defaultRowGap
		} else {
			rowGapGen = defaultRowGap
			boxHGen = slot - rowGapGen
			if boxHGen < minBoxH {
				boxHGen = minBoxH
				rowGapGen = slot - boxHGen
				if rowGapGen < minRowGap {
					rowGapGen = minRowGap
				}
			}
			scale := boxHGen / float64(boxH)
			fontGen = int(float64(fontSize) * scale)
			if fontGen < int(minFontSize) {
				fontGen = int(minFontSize)
			}
		}
		if sideGen == 5 {
			fontGen = int(float64(fontGen) * 0.8)
			if fontGen < int(minFontSize) {
				fontGen = int(minFontSize)
			}
		}
		return
	}

	// maxOverlapGen/colOverlap are declared here (rather than next to
	// colOffset, where they're mainly used) since overlapSafe (just
	// below) and genBoxWidth both need them too.
	const colOverlap = 0.6
	const maxOverlapGen = 3

	// overlapSafe[g] (for g in 2..maxOverlapGen) says whether
	// generation g's own box, at its own natural (non-shrunk) height,
	// can share colOverlap of generation g-1's width without the two
	// actually colliding vertically: consecutive generations are
	// never drawn at the same y (each splits its parent's own
	// vertical slot in two, landing slot_g/2 away from the parent's
	// own y), so overlapping horizontally is only safe when both
	// boxes' half-heights together still fit within that slot_g/2 gap.
	// This holds at deep enough depths (many stacked boxes naturally
	// keep slot_g small), but not at shallow ones (eg. "pedigree:2",
	// where generation 2's box is still full-size and ends up both
	// horizontally *and* vertically overlapping its own parent
	// otherwise) — genBoxWidth and the colOffset loop below both fall
	// back to the safe, non-overlapping, half-width layout for any
	// generation this says isn't safe.
	overlapSafe := make([]bool, maxOverlapGen+1)
	for g := 2; g <= maxOverlapGen && g <= depth; g++ {
		n := 1 << uint(g-1)
		slot := ancestorsHeight / float64(n)
		boxHGen, _, _ := genBoxSize(n, g)
		boxHPrev, _, _ := genBoxSize(1<<uint(g-2), g-1)
		overlapSafe[g] = boxHGen/2+boxHPrev/2 <= slot/2
	}

	// genBoxWidth halves the box width from generation 5 on (deep
	// ancestor names/dates/places are already folded down to a single
	// short line there too, see genLabelLines, so the extra width is
	// no longer needed), and also for any of generations 2-3 where
	// overlapSafe (above) says their box can't safely share horizontal
	// space with their own parent generation — narrower boxes there
	// still keep the chart compact even without that shared space.
	genBoxWidth := func(sideGen int) float64 {
		if sideGen >= 5 {
			return float64(boxW) / 2
		}
		if sideGen >= 2 && sideGen <= maxOverlapGen && !overlapSafe[sideGen] {
			return float64(boxW) / 2
		}
		return float64(boxW)
	}

	// genLabelLines is svgLabelLines, except: generation 6 folds the
	// usual 3 stacked lines down to 2 (name on one row, place+date on
	// the other), and generation 7 onwards folds all the way down to
	// a single row, since by then boxes are narrower (see
	// genBoxWidth) and shorter (see genBoxSize) and no longer have
	// room to stack several lines. When tmpl is the default, a
	// dedicated 2-line/1-line template is used instead (both still
	// carrying the birthplace, which the normal 3-line default keeps
	// on its own row); when tmpl was explicitly given, its lines are
	// simply folded/re-joined instead.
	genLabelLines := func(ind *Indi, sideGen int) []string {
		if sideGen < 6 {
			return svgLabelLines(ind, tmpl)
		}
		if sideGen == 6 {
			if tmpl == "" {
				return svgLabelLines(ind, "%SELF_name1% %SELF_name2%|%SELF_date_place%")
			}
			return foldLines(svgLabelLines(ind, tmpl), 2)
		}
		if tmpl == "" {
			return svgLabelLines(ind, "%SELF_name1% %SELF_name2%, %SELF_date_place%")
		}
		return []string{strings.Join(svgLabelLines(ind, tmpl), " ")}
	}

	// gapXFor shrinks the horizontal gap between generations 5, 6 and
	// 7 (ie. the gaps *into* those generations) to half the usual
	// gapX, since those columns are already narrower (see
	// genBoxWidth) and don't need as much breathing room between
	// them; generations outside that range keep the full gap.
	gapXFor := func(g int) float64 {
		if g >= 5 && g <= 7 {
			return gapX / 2
		}
		return gapX
	}

	// colOffset[sideGen] is the distance from the center gap's own
	// edge (ie. gapCenter/2 away from centerX) to the inner (towards
	// center) edge of that generation's box. Only between father (gen
	// 1), grandfather (gen 2) and great-grandfather (gen 3), and only
	// where overlapSafe says it's actually safe (see above), does a
	// further generation add just colOverlap (60%) of the *previous*
	// generation's own width, plus the gap (see gapXFor), rather than
	// its full width: since those boxes are never drawn at the same y
	// (each splits its parent's own vertical slot in two), letting
	// them share part of their horizontal space this way keeps the
	// chart a bit narrower without any two boxes actually colliding.
	// Every other generation (great-great-grandfather onwards, or any
	// of 2-3 overlapSafe ruled out) gets its full, non-overlapping
	// width instead.
	colOffset := make([]float64, depth+2)
	for g := 2; g <= depth; g++ {
		frac := 1.0
		if g <= maxOverlapGen && overlapSafe[g] {
			frac = colOverlap
		}
		colOffset[g] = colOffset[g-1] + genBoxWidth(g-1)*frac + gapXFor(g)
	}
	perSideWidth := colOffset[depth] + genBoxWidth(depth)
	// titleFontSize/subtitleFontSize/titleGap reserve extra vertical
	// space at the very top of the canvas for an optional title/
	// subtitle (see title/subtitle above), drawn centered once width
	// is known, just below; topPad (the single vertical origin every
	// other y-coordinate in this layout is built from) is simply
	// pushed down by however much of that space is actually needed,
	// so blank title/subtitle (the common case) leaves the rest of
	// the layout untouched.
	const titleFontSize = 40
	const subtitleFontSize = 28
	const titleGap = 8.0
	titleHeight := 0.0
	if title != "" {
		titleHeight += float64(titleFontSize) * 1.2
	}
	if subtitle != "" {
		titleHeight += float64(subtitleFontSize) * 1.2
	}
	if titleHeight > 0 {
		titleHeight += titleGap
	}
	topPad := leftPad + titleHeight
	// Siblings grow downward starting right below father/mother's own
	// box (both always sit at the very same y, topPad+ancestorsHeight/2,
	// since they share the same single-box slot), not after the whole
	// ancestorsHeight (which mostly belongs to generations *above and
	// below* father/mother, not to father/mother's own row).
	parentsY := topPad + ancestorsHeight/2
	sibsTop := parentsY + float64(boxH) + defaultRowGap
	sibsBottom := sibsTop + sibsSpan(len(sibs))
	contentBottom := topPad + ancestorsHeight
	if sibsBottom > contentBottom {
		contentBottom = sibsBottom
	}
	width := perSideWidth*2 + gapCenter + 2*leftPad
	// Siblings' own portraits (see below) hang to the right of their
	// box rather than above it (stacked boxes leave no headroom
	// above/below each other, unlike the roomier ancestor columns),
	// so extra width is reserved up front, right alongside height,
	// whenever there's a sibling group to draw at all.
	const siblingPortraitGap = 10.0
	if len(sibs) > 0 {
		width += float64(boxH)*0.9 + siblingPortraitGap
	}
	height := contentBottom + leftPad
	centerX := leftPad + perSideWidth + gapCenter/2

	// The color legend (if any, see FanSVG) is drawn into the
	// canvas's own top-left corner once width is known. Unlike
	// FanSVG/RoseGraphSVG, "town"/"province"/"country" are
	// deliberately skipped here: pedigree's boxes already carry the
	// place name as text on every single box, so a town/province/
	// country legend would be pure redundant clutter on this chart
	// specifically (the heatmap modes below still get theirs, since
	// those convey information - the actual count scale - that isn't
	// otherwise visible on the chart).
	const legendFontSize = 11
	var legendSVG string
	switch colorMode {
	case "sources":
		legendSVG = buildHeatLegend(ctx.sourcesMax, legendFontSize, "sources", heatColor)
	case "siblings":
		legendSVG = buildHeatLegend(ctx.siblingsMax, legendFontSize, "siblings", heatColor)
	case "children":
		legendSVG = buildHeatLegend(ctx.childrenMax, legendFontSize, "children", heatColor)
	case "marriage":
		legendSVG = buildHeatLegend(ctx.marriageMax, legendFontSize, "missing marriage dates", warnHeatColor)
	case "warnings":
		legendSVG = buildHeatLegend(ctx.warningsMax, legendFontSize, "warnings", warnHeatColor)
	case "research":
		legendSVG = buildHeatLegend(ctx.researchMax, legendFontSize, "research items", warnHeatColor)
	// "gender" deliberately has no legend here: its two colors
	// (male/female) are self-evident from the boxes' own text labels
	// (every box already names its own individual), so a legend would
	// be pure redundant clutter, unlike the heatmap/categorical modes
	// above which actually need one to convey otherwise-invisible
	// information (a count scale, or which color maps to which town/
	// province/etc).
	case "inbreeding":
		legendSVG = buildInbreedingHeatLegend(ctx.inbreedingMax, legendFontSize)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 %.1f %.1f" font-family="sans-serif">`+"\n", width, height)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%.1f" height="%.1f" fill="white"/>`+"\n", width, height)
	b.WriteString(resolveBG(bg, defaultBG, "image/png", width, height, 1))
	b.WriteString(`<defs><marker id="pedigreeArrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z"/></marker></defs>` + "\n")

	// title/subtitle (see PedigreeSVG) are drawn centered at the very
	// top of the canvas, in that reserved titleHeight space (see
	// above): title bold and a bit larger, subtitle plain and in a
	// softer grey right below it when both are given. Both are first
	// shrunk down to fit within half the canvas's own width (so the
	// title block shares the top of the chart with the tree itself
	// rather than spanning edge to edge over it), via the same
	// abbreviation/truncation mechanism used for pedigree boxes/fan
	// labels elsewhere (see Style.FitName): known given names are
	// abbreviated first, then the rightmost word dropped if still too
	// long, and only as a last resort a single word cut mid-way. A
	// single semi-transparent white box is then drawn behind the
	// whole (possibly shrunk) block, sized to roughly fit the longer
	// of the two, so the title stays readable over a busy background
	// photo, same idea as the legend boxes above.
	if titleHeight > 0 {
		const charWidthFactor = 0.62
		const boxPadX = 20.0
		const boxPadY = 6.0
		maxWidth := width * 0.5
		fitTitle, fitSubtitle := title, subtitle
		if i.g != nil && i.g.Style != nil {
			maxChars := int((maxWidth - 2*boxPadX) / (float64(titleFontSize) * charWidthFactor))
			if maxChars < 1 {
				maxChars = 1
			}
			fitTitle = i.g.Style.FitName(title, maxChars)
			fitSubtitle = i.g.Style.FitName(subtitle, maxChars)
		}
		maxLen := 0
		if n := utf8.RuneCountInString(fitTitle); n > maxLen {
			maxLen = n
		}
		if n := utf8.RuneCountInString(fitSubtitle); n > maxLen {
			maxLen = n
		}
		boxW := float64(maxLen)*float64(titleFontSize)*charWidthFactor + 2*boxPadX
		if boxW > maxWidth {
			boxW = maxWidth
		}
		boxH := titleHeight - titleGap + 2*boxPadY
		boxX := width/2 - boxW/2
		if boxX < 0 {
			boxX = 0
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="white" fill-opacity="0.80"/>`+"\n",
			boxX, leftPad-boxPadY, boxW, boxH)
		title, subtitle = fitTitle, fitSubtitle
	}
	titleY := leftPad
	if title != "" {
		titleY += float64(titleFontSize) * 0.9
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" font-weight="bold" text-anchor="middle" font-family="sans-serif">%s</text>`+"\n",
			width/2, titleY, titleFontSize, svgEscape(title))
		titleY += float64(titleFontSize) * 0.3
	}
	if subtitle != "" {
		titleY += float64(subtitleFontSize) * 0.9
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="%d" text-anchor="middle" font-family="sans-serif" fill="#555">%s</text>`+"\n",
			width/2, titleY, subtitleFontSize, svgEscape(subtitle))
	}

	// fitTextToBox shrinks each of lines down to roughly fit within
	// boxWGen at fontGen's size, using ind's own Style (see
	// Style.FitName): first by abbreviating known words (eg. "Maria"
	// -> "Mª") and/or dropping the rightmost word, falling back to
	// cutting mid-word (with a trailing "-") only when even a sidi) leaves lines
	// unchanged, same as every other Fit* method here.
	fitTextToBox := func(ind *Indi, lines []string, boxWGen float64, fontGen int) []string {
		if ind == nil || ind.g == nil || ind.g.Style == nil || fontGen <= 0 {
			return lines
		}
		const charWidthFactor = 0.58
		const sidePad = 0.85
		maxChars := int(boxWGen * sidePad / (float64(fontGen) * charWidthFactor))
		if maxChars < 1 {
			maxChars = 1
		}
		out := make([]string, len(lines))
		for idx, l := range lines {
			out[idx] = ind.g.Style.FitName(l, maxChars)
		}
		return out
	}

	// portraitSeed is a simple ever-increasing counter so every
	// drawBox call gets its own unique rosePortraitSVG <clipPath> id
	// (see rosePortraitSVG/RoseGraphSVG), since SVG ids must be
	// unique document-wide and drawBox is called once per box.
	portraitSeed := 0

	// drawBox draws ind's box (sized boxWGen x boxHGen, font fontGen)
	// with its left edge at x, vertically centered at y, and returns
	// (x, y) unchanged for convenience. boxOpacity sets just the
	// fill's opacity (see PedigreeSVG), keeping the border/text fully
	// opaque so the box stays readable even when it's meant to let a
	// background image show through a bit. When ind has a portrait on
	// file (see Indi.PhotoFile), and sideGen/boxHGen say there's room
	// for one (see below), it's drawn as a small framed circular
	// photo hanging just above the box, same idea as RoseGraphSVG
	// (see rosePortraitSVG).
	drawBox := func(ind *Indi, x, y, boxWGen, boxHGen float64, fontGen, sideGen int) (float64, float64) {
		var chunk strings.Builder
		fmt.Fprintf(&chunk, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s" fill-opacity="%.2f" stroke="black" rx="2"/>`+"\n",
			x, y-boxHGen/2, boxWGen, boxHGen, wedgeFill(ind, colorMode, ctx, "#eef"), boxOpacity)
		lines := fitTextToBox(ind, genLabelLines(ind, sideGen), boxWGen, fontGen)
		chunk.WriteString(svgText(x+boxWGen/2, y, fontGen, "middle", lines, 0))
		// Portraits are only worth it for the first 3 generations
		// (father/mother, grandparents, great-grandparents): any
		// deeper and there's rarely a known photo anyway, and boxes
		// get too small/crowded for one to look good. "enough space"
		// means this generation's own slot wasn't shrunk below its
		// requested boxH (see genBoxSize) - a shrunk box is already
		// tightly packed against its neighbours, with no headroom
		// left for a portrait above it without overlapping.
		if sideGen <= 3 && boxHGen >= float64(boxH)*0.95 {
			portraitR := boxHGen * 0.45
			portraitSeed++
			chunk.WriteString(rosePortraitSVG(x+boxWGen/2, y-boxHGen/2-portraitR-6, portraitR, ind, portraitSeed))
		}
		b.WriteString(svgLink(ind, linkFn, chunk.String()))
		return x, y
	}

	// drawArrow connects (x1, y1) (a box's own center) to (x2, y2) (its
	// father's/mother's own box center) with a manhattan-style
	// (axis-aligned, right-angle) path: horizontal from x1 to midX
	// (the bend point, see connector/midX below), vertical to y2, then
	// horizontal into x2 — with an arrowhead at the (x2, y2) end. This
	// is written out before any box, so every box drawn afterwards
	// paints over (and hides) whatever stub of the path runs
	// underneath it, including the arrowhead itself where it ends up
	// tucked inside the target box.
	drawArrow := func(x1, y1, midX, y2, x2 float64) {
		fmt.Fprintf(&b, `<path d="M %.1f %.1f H %.1f V %.1f H %.1f" fill="none" stroke="black" stroke-width="1" marker-end="url(#pedigreeArrow)"/>`+"\n",
			x1, y1, midX, y2, x2)
	}

	// boxEntry/connector let walkSide collect every box and
	// parent→ancestor connection first, so all arrows can be written
	// out (and so painted over by every box, see drawArrow) before any
	// box itself is drawn, rather than interleaving them as walkSide
	// recurses.
	type boxEntry struct {
		ind                    *Indi
		x, y, boxWGen, boxHGen float64
		fontGen, sideGen       int
	}
	// midX is the connector's vertical bend point, picked as the
	// midpoint between the two boxes' own facing edges (not their
	// centers): generations 5 onwards halve both box width and the
	// gap between columns (see genBoxWidth/gapXFor), which can put a
	// center-to-center midpoint right back inside one of the two
	// boxes (and hence that whole vertical bend segment, not just the
	// usual in-box stub, invisible underneath it) — anchoring off the
	// facing edges instead always lands the bend in the actual gap
	// between the two boxes, regardless of how their widths compare.
	type connector struct{ x1, y1, midX, y2, x2 float64 }
	var boxes []boxEntry
	var connectors []connector

	// walkSide recursively collects one half of the tree (sign=-1
	// grows leftward from the center for the father's side, sign=+1
	// rightward for the mother's), sideGen=1 being the father/mother
	// box itself. Returns the box's (x, y), its own width (needed by
	// the caller to find the right edge) and whether ind was drawn.
	var walkSide func(ind *Indi, sideGen, idx int, sign float64) (x, y, w float64, ok bool)
	walkSide = func(ind *Indi, sideGen, idx int, sign float64) (float64, float64, float64, bool) {
		if ind == nil || sideGen > depth {
			return 0, 0, 0, false
		}
		n := 1 << uint(sideGen-1)
		slot := ancestorsHeight / float64(n)
		y := topPad + slot*(float64(idx)+0.5)
		boxWGen := genBoxWidth(sideGen)
		var x float64
		if sign < 0 {
			x = centerX - gapCenter/2 - colOffset[sideGen] - boxWGen
		} else {
			x = centerX + gapCenter/2 + colOffset[sideGen]
		}
		boxHGen, fontGen, _ := genBoxSize(n, sideGen)
		// Generations 2-3 additionally shrink their font a bit further
		// whenever overlapSafe (above) says their box had to fall back
		// to the narrower, non-overlapping half-width layout (eg.
		// "pedigree:2", where generation 2 keeps its full boxHGen but
		// is drawn at half boxWGen): the box itself isn't shortened,
		// just narrowed, so a smaller font (rather than a smaller box)
		// is what actually buys back room for labels to fit, on top of
		// fitTextToBox (below) trimming/abbreviating anything that
		// still doesn't fit.
		if sideGen >= 2 && sideGen <= maxOverlapGen && !overlapSafe[sideGen] {
			fontGen = int(float64(fontGen) * 0.75)
			if fontGen < int(minFontSize) {
				fontGen = int(minFontSize)
			}
		}

		if sideGen < depth {
			if fx, fy, fw, fok := walkSide(ind.GetRelated("F"), sideGen+1, idx*2, sign); fok {
				var midX float64
				if sign < 0 {
					midX = (x + (fx + fw)) / 2 // parent's left edge, child's right edge
				} else {
					midX = ((x + boxWGen) + fx) / 2 // parent's right edge, child's left edge
				}
				connectors = append(connectors, connector{x + boxWGen/2, y, midX, fy, fx + fw/2})
			}
			if mx, my, mw, mok := walkSide(ind.GetRelated("M"), sideGen+1, idx*2+1, sign); mok {
				var midX float64
				if sign < 0 {
					midX = (x + (mx + mw)) / 2
				} else {
					midX = ((x + boxWGen) + mx) / 2
				}
				connectors = append(connectors, connector{x + boxWGen/2, y, midX, my, mx + mw/2})
			}
		}
		// Appended only *after* recursing into (and so after) this
		// box's own father/mother, so boxes end up in the slice in
		// depth-descending order (deepest/most distant ancestors
		// first, closer generations last): since nearby generations
		// are allowed to horizontally/vertically overlap deeper ones
		// a little to save space (see colOffset's colOverlap), the
		// draw loop below (which simply draws boxes[] in slice order)
		// needs the closer generation drawn last/on top, or a
		// shallow depth (eg. "pedigree:2") would otherwise end up
		// with full-size grandparent boxes painted right over their
		// own full-size parent box.
		boxes = append(boxes, boxEntry{ind, x, y, boxWGen, boxHGen, fontGen, sideGen})
		return x, y, boxWGen, true
	}

	walkSide(i.GetRelated("F"), 1, 0, -1)
	walkSide(i.GetRelated("M"), 1, 0, +1)

	for _, c := range connectors {
		drawArrow(c.x1, c.y1, c.midX, c.y2, c.x2)
	}
	for _, e := range boxes {
		drawBox(e.ind, e.x, e.y, e.boxWGen, e.boxHGen, e.fontGen, e.sideGen)
	}

	if len(sibs) > 0 {
		sibX := centerX - float64(boxW)/2
		for n, s := range sibs {
			y := sibsTop + float64(n)*(float64(boxH)+defaultRowGap)
			var chunk strings.Builder
			fmt.Fprintf(&chunk, `<rect x="%.1f" y="%.1f" width="%d" height="%d" fill="%s" fill-opacity="%.2f" stroke="black" rx="2"/>`+"\n",
				sibX, y-float64(boxH)/2, boxW, boxH, wedgeFill(s, colorMode, ctx, "#eef"), boxOpacity)
			lines := svgLabelLines(s, tmpl)
			if indiEqual(s, i) && len(lines) > 0 {
				lines[0] = "* " + lines[0]
			}
			lines = fitTextToBox(s, lines, float64(boxW), fontSize)
			chunk.WriteString(svgText(centerX, y, fontSize, "middle", lines, 0))
			sibPortraitR := float64(boxH) * 0.45
			portraitSeed++
			chunk.WriteString(rosePortraitSVG(sibX+float64(boxW)+siblingPortraitGap+sibPortraitR, y, sibPortraitR, s, portraitSeed))
			b.WriteString(svgLink(s, linkFn, chunk.String()))
		}
	}

	b.WriteString(legendSVG)
	b.WriteString("</svg>\n")
	return fitSVGToRatio(b.String(), ratio, bg, defaultBG, "image/png")
}
