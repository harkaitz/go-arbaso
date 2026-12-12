package arbaso

import (
	"fmt"
	"io/fs"
)

// StyleFS provides the default background images: it must contain
// CULTURE/building.png and CULTURE/tree.png for every culture (eg.
// "basque"). The library embeds no images itself; the arbaso program
// sets this to its own embedded style/ tree. While nil (or when a file
// is missing) charts are drawn without a default background.
var StyleFS fs.FS

// DefaultStyle is the culture used when a chart function's own
// `style` argument is left blank ("").
const DefaultStyle = "basque"

// styleImage returns the bytes of STYLE/NAME.png (eg.
// styleImage("basque", "tree")) from StyleFS, falling back to
// DefaultStyle when style is "". Returns a descriptive error (naming
// both the style and file looked for) when that style/file combination
// isn't available.
func styleImage(style, name string) ([]byte, error) {
	if style == "" {
		style = DefaultStyle
	}
	if StyleFS == nil {
		return nil, fmt.Errorf("no style images available (StyleFS not set)")
	}
	data, err := fs.ReadFile(StyleFS, style+"/"+name+".png")
	if err != nil {
		return nil, fmt.Errorf("unknown style %q (or missing %q image for it): %w", style, name, err)
	}
	return data, nil
}
