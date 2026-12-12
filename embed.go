package arbaso

import (
	"embed"
	"fmt"
)

// styleFS embeds the whole style/ tree (style/CULTURE/building.png,
// style/CULTURE/tree.png, ...) directly into the binary, so the
// default background images always work regardless of the current
// working directory or where the arbaso binary itself was installed
// to. Each sub-directory under style/ is a "culture" (eg. "basque"),
// bundling the set of default background images used by the various
// chart types (FanSVG/PedigreeSVG/RoseGraphSVG/TrunkGraphSVG all use
// "building.png" and "tree.png" - see styleImage) for that culture;
// more cultures are meant to be added here over time (see
// DefaultStyle).
//
//go:embed style
var styleFS embed.FS

// DefaultStyle is the culture used when a chart function's own
// `style` argument is left blank ("").
const DefaultStyle = "basque"

// styleImage returns the embedded bytes of style/STYLE/NAME.png (eg.
// styleImage("basque", "tree")), falling back to DefaultStyle when
// style is "". Returns a descriptive error (naming both the style and
// file looked for) when that particular style/file combination isn't
// embedded - eg. a culture added later that doesn't (yet) provide
// every image every chart type expects.
func styleImage(style, name string) ([]byte, error) {
	if style == "" {
		style = DefaultStyle
	}
	path := "style/" + style + "/" + name + ".png"
	data, err := styleFS.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("unknown style %q (or missing %q image for it): %w", style, name, err)
	}
	return data, nil
}
