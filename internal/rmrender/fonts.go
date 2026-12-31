package rmrender

import (
	"embed"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/inter.ttf fonts/inter-italic.ttf fonts/playfair-display.ttf fonts/caladea-regular.ttf fonts/caladea-italic.ttf fonts/caladea-bold.ttf fonts/caladea-bolditalic.ttf
var fontFS embed.FS

// FontFile returns the bytes of a bundled font served to the browser too, so
// the web UI and the SVG renderer use the exact same files.
func FontFile(name string) ([]byte, error) {
	return fontFS.ReadFile("fonts/" + name)
}

type fontSet struct {
	sans  *sfnt.Font
	serif *sfnt.Font
}

var (
	fontsOnce sync.Once
	fontsData *fontSet
)

func loadFonts() *fontSet {
	fontsOnce.Do(func() {
		fs := &fontSet{}
		if b, err := fontFS.ReadFile("fonts/inter.ttf"); err == nil {
			fs.sans, _ = sfnt.Parse(b)
		}
		if b, err := fontFS.ReadFile("fonts/caladea-regular.ttf"); err == nil {
			fs.serif, _ = sfnt.Parse(b)
		}
		fontsData = fs
	})
	return fontsData
}

// measureString returns the advance width of s in device units (the same
// coordinate system as the SVG viewBox).
func advanceString(serif bool, size float64, s string) float64 {
	if s == "" {
		return 0
	}
	fs := loadFonts()
	f := fs.sans
	if serif {
		f = fs.serif
	}
	if f == nil {
		return float64(len([]rune(s))) * size * 0.55
	}
	ppem := fixed.Int26_6(size * 64)
	var buf sfnt.Buffer
	total := fixed.Int26_6(0)
	for _, r := range s {
		idx, err := f.GlyphIndex(&buf, r)
		if err != nil {
			continue
		}
		adv, err := f.GlyphAdvance(&buf, idx, ppem, font.HintingNone)
		if err != nil {
			continue
		}
		total += adv
	}
	return float64(total) / 64
}

// measureString returns the advance width of s in device units (the same
// coordinate system as the SVG viewBox).
func measureString(serif bool, size float64, s string) float64 {
	width := advanceString(serif, size, s)
	if !serif {
		width *= sansWrapScale
	}
	return width
}
