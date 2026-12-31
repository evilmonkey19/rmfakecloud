package rmrender

import (
	"fmt"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rm6"
)

const (
	// BodyFontSize is the typed body text size in device units.
	BodyFontSize = bodyFontSize
	// The official app leaves a little padding inside the text frame. The
	// RootTextBlock coordinates are relative to the page centre.
	textOffsetX = 103.0
	textOffsetY = 37.0

	bodyFontSize    = 26.06
	bodyLineHeight  = 36.5
	bodyBaseline    = 28.5
	headingFontSize = 57.4
	headingLineH    = 58.2
	headingBaseline = 50.75
	paragraphGap    = 20.0
	// A blank paragraph already contributes a full line box; the extra gap
	// keeps the break after a header block on the same rhythm as the
	// reference document's body leading.
	blankParagraphGap = 20.0
	// The official desktop app's sans sits between Inter's regular and medium
	// weights. A small variable-weight nudge matches its glyph advances and
	// contrast; italic needs slightly less to match the browser's slant. Its
	// serif headings are a sturdy low-contrast serif (Caladea, metric-compatible
	// with Cambria) set with a touch of negative tracking.
	bodyWeight    = 446
	italicWeight  = 440
	headingStroke = 0.0
	headingTrack  = -0.7

	// The bundled Inter is a variable font; the browser applies kerning and
	// optical sizing, so its line breaks are a few percent tighter than raw
	// per-glyph advances. Keep wrapping in step with what the browser draws.
	sansWrapScale = 0.945

	// The official sans draws a slightly shorter, lower hyphen than Inter's
	// 0.46em bar. Scale the glyph inside its normal advance, then offset it
	// toward the baseline; the total advance is kept so line wrapping and the
	// rest of the line stay put. The browser applies optical sizing to the
	// variable font, which shrinks the raw advance slightly.
	hyphenScale           = 0.853
	hyphenStartShift      = 0.0087
	interOpszAdvanceScale = 0.958
	colonDy               = 3.7
	headingOffsetX        = 2.4
)

const (
	sansFamily  = "'RM Sans', 'Inter', Arial, Helvetica, sans-serif"
	serifFamily = "'RM Serif', 'Caladea', Cambria, Georgia, 'Times New Roman', serif"
)

type styledChar struct {
	r      rune
	bold   bool
	italic bool
}

func wrapRuns(runs []rm6.TextRun, maxWidth float64, serif bool, size float64) [][]rm6.TextRun {
	var chars []styledChar
	for _, run := range runs {
		for _, r := range run.Text {
			chars = append(chars, styledChar{r: r, bold: run.Bold, italic: run.Italic})
		}
	}
	if len(chars) == 0 {
		return nil
	}
	var lines [][]styledChar
	var cur []styledChar
	curW := 0.0
	lastSpace := -1
	measure := func(cs []styledChar) float64 {
		w := 0.0
		for _, c := range cs {
			w += measureString(serif, size, string(c.r))
		}
		return w
	}
	findLastSpace := func() int {
		for i := len(cur) - 1; i >= 0; i-- {
			if cur[i].r == ' ' {
				return i
			}
		}
		return -1
	}
	for _, ch := range chars {
		cw := measureString(serif, size, string(ch.r))
		if len(cur) > 0 && curW+cw > maxWidth {
			if lastSpace > 0 {
				line := append([]styledChar(nil), cur[:lastSpace]...)
				lines = append(lines, line)
				rest := append([]styledChar(nil), cur[lastSpace+1:]...)
				cur = rest
				curW = measure(cur)
				lastSpace = findLastSpace()
			} else if lastSpace == 0 {
				// Space at start of line: drop it and keep wrapping.
				cur = cur[1:]
				curW = measure(cur)
				lastSpace = findLastSpace()
			} else {
				lines = append(lines, append([]styledChar(nil), cur...))
				cur = nil
				curW = 0
				lastSpace = -1
			}
		}
		if ch.r == ' ' {
			lastSpace = len(cur)
		}
		cur = append(cur, ch)
		curW += cw
	}
	if len(cur) > 0 {
		// Trim trailing spaces on the final line.
		for len(cur) > 0 && cur[len(cur)-1].r == ' ' {
			cur = cur[:len(cur)-1]
		}
		if len(cur) > 0 {
			lines = append(lines, cur)
		}
	}
	if len(lines) == 0 {
		lines = append(lines, nil)
	}
	// Convert character lines back into runs, merging adjacent equal styles.
	out := make([][]rm6.TextRun, 0, len(lines))
	for _, line := range lines {
		var runs []rm6.TextRun
		for _, c := range line {
			if len(runs) == 0 || runs[len(runs)-1].Bold != c.bold || runs[len(runs)-1].Italic != c.italic {
				runs = append(runs, rm6.TextRun{Bold: c.bold, Italic: c.italic})
			}
			runs[len(runs)-1].Text += string(c.r)
		}
		out = append(out, runs)
	}
	return out
}

// emitTspan writes a run chunk with any pending horizontal advance and
// baseline adjustment. pendingDx is the extra advance owed before the glyphs;
// pendingDy is the current baseline offset relative to the text baseline.
func emitTspan(out *strings.Builder, text, attrs string, pendingDx, pendingDy *float64) {
	if text == "" {
		return
	}
	extra := ""
	if *pendingDx != 0 {
		extra += fmt.Sprintf(` dx="%s"`, fnum(*pendingDx))
		*pendingDx = 0
	}
	if *pendingDy != 0 {
		extra += fmt.Sprintf(` dy="%s"`, fnum(-*pendingDy))
		*pendingDy = 0
	}
	fmt.Fprintf(out, `<tspan%s%s>%s</tspan>`, attrs, extra, xmlEsc(text))
}

// writeStyledRun emits a run as SVG tspans. Literal hyphens are drawn with a
// shorter, slightly lower glyph inside the same total advance, and italic
// colons are lowered to match the official sans without disturbing the
// surrounding kerning or line breaks.
func writeStyledRun(out *strings.Builder, text, attrs string, serif, italic bool, fontSize float64, pendingDx, pendingDy *float64) {
	var chunk strings.Builder
	flush := func() {
		if chunk.Len() == 0 {
			return
		}
		emitTspan(out, chunk.String(), attrs, pendingDx, pendingDy)
		chunk.Reset()
	}
	emitSpecial := func(glyph string, desiredDy float64) {
		extra := ""
		if *pendingDx != 0 {
			extra += fmt.Sprintf(` dx="%s"`, fnum(*pendingDx))
			*pendingDx = 0
		}
		if delta := desiredDy - *pendingDy; delta != 0 {
			extra += fmt.Sprintf(` dy="%s"`, fnum(delta))
		}
		fmt.Fprintf(out, `<tspan%s%s>%s</tspan>`, attrs, extra, xmlEsc(glyph))
		*pendingDy = desiredDy
	}
	for _, r := range text {
		switch {
		case r == '-':
			flush()
			advance := advanceString(serif, fontSize, "-")
			if !serif {
				advance *= interOpszAdvanceScale
			}
			if advance <= 0 {
				chunk.WriteRune(r)
				continue
			}
			length := advance * hyphenScale
			startShift := advance * hyphenStartShift
			nextShift := advance - length - startShift
			totalDx := *pendingDx + startShift
			*pendingDx = nextShift
			extra := ""
			if totalDx != 0 {
				extra += fmt.Sprintf(` dx="%s"`, fnum(totalDx))
			}
			if delta := -*pendingDy; delta != 0 {
				extra += fmt.Sprintf(` dy="%s"`, fnum(delta))
			}
			fmt.Fprintf(out, `<tspan%s%s textLength="%s" lengthAdjust="spacingAndGlyphs">-</tspan>`,
				attrs, extra, fnum(length))
			*pendingDy = 0
		case r == ':' && italic:
			flush()
			emitSpecial(":", colonDy)
		default:
			chunk.WriteRune(r)
		}
	}
	flush()
}

// TextSpan is a run of typed text with the same inline style.
type TextSpan struct {
	Text   string
	Bold   bool
	Italic bool
}

// Checkbox describes a typed checklist box, if any.
type Checkbox struct {
	X, Y, W, H float64
	Checked    bool
}

// TextLine is one laid-out line of typed text in page coordinates.
type TextLine struct {
	X         float64
	Baseline  float64
	FontSize  float64
	Serif     bool
	BaseBold  bool
	Spans     []TextSpan
	Marker    string
	MarkerX   float64
	Checkbox  *Checkbox
	StrokeCol bool
}

type builtText struct {
	lines  []TextLine
	bottom float64
	finalY float64
}

func buildTextLines(t *rm6.TextData) builtText {
	var out builtText
	if t == nil {
		return out
	}
	td := t.BuildTextDocument()
	blockX := float64(PageWidth)/2 + t.PosX + textOffsetX
	y := t.PosY + textOffsetY
	width := float64(t.Width)
	if width <= 0 {
		width = 936
	}
	for _, p := range td.Paragraphs {
		style := p.Style
		serif := style == rm6.ParagraphHeading
		fontSize := bodyFontSize
		lineHeight := bodyLineHeight
		baselineOffset := bodyBaseline
		baseBold := false
		if serif {
			fontSize = headingFontSize
			lineHeight = headingLineH
			baselineOffset = headingBaseline
		}
		if style == rm6.ParagraphBold {
			baseBold = true
		}
		indent := 0.0
		marker := ""
		checkbox := false
		checked := false
		switch style {
		case rm6.ParagraphBullet:
			indent = 34
			marker = "•"
		case rm6.ParagraphBullet2:
			indent = 60
			marker = "◦"
		case rm6.ParagraphCheckbox:
			indent = 38
			checkbox = true
		case rm6.ParagraphCheckboxChecked:
			indent = 38
			checkbox = true
			checked = true
		}
		maxWidth := width - indent
		if maxWidth < 40 {
			maxWidth = 40
		}
		lines := wrapRuns(p.Runs, maxWidth, serif, fontSize)
		if len(p.Runs) == 0 || strings.TrimSpace(p.Text) == "" {
			// Empty paragraphs still occupy one line and a trailing gap.
			y += lineHeight + blankParagraphGap
			continue
		}
		for li, line := range lines {
			lineTop := y
			baseline := lineTop + baselineOffset
			tl := TextLine{
				X:        blockX + indent,
				Baseline: baseline,
				FontSize: fontSize,
				Serif:    serif,
				BaseBold: baseBold,
			}
			if li == 0 {
				if marker != "" {
					mx := blockX + 8
					if style == rm6.ParagraphBullet2 {
						mx = blockX + 34
					}
					tl.Marker = marker
					tl.MarkerX = mx
				}
				if checkbox {
					tl.Checkbox = &Checkbox{
						X:       blockX + 2,
						Y:       lineTop + (lineHeight-20)/2,
						W:       20,
						H:       20,
						Checked: checked,
					}
				}
			}
			for _, run := range line {
				if run.Text == "" {
					continue
				}
				tl.Spans = append(tl.Spans, TextSpan{Text: run.Text, Bold: run.Bold, Italic: run.Italic})
			}
			out.lines = append(out.lines, tl)
			if baseline+8 > out.bottom {
				out.bottom = baseline + 8
			}
			y += lineHeight
		}
		y += paragraphGap
	}
	out.finalY = y
	return out
}

func layoutTextV6(out *strings.Builder, t *rm6.TextData, b *svgBuilder) float64 {
	built := buildTextLines(t)
	for _, line := range built.lines {
		family := sansFamily
		if line.Serif {
			family = serifFamily
		}
		if line.Marker != "" {
			fmt.Fprintf(out, `<text x="%s" y="%s" font-family="%s" font-size="%s" fill="#000000">%s</text>`,
				fnum(line.MarkerX), fnum(line.Baseline), sansFamily, fnum(bodyFontSize), xmlEsc(line.Marker))
		}
		if line.Checkbox != nil {
			bx := line.Checkbox.X
			by := line.Checkbox.Y
			fmt.Fprintf(out, `<rect x="%s" y="%s" width="%s" height="%s" rx="2" fill="none" stroke="#000000" stroke-width="2"/>`,
				fnum(bx), fnum(by), fnum(line.Checkbox.W), fnum(line.Checkbox.H))
			if line.Checkbox.Checked {
				fmt.Fprintf(out, `<path d="M%s %s L%s %s L%s %s" fill="none" stroke="#000000" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>`,
					fnum(bx+4), fnum(by+10), fnum(bx+8), fnum(by+14), fnum(bx+16), fnum(by+5))
			}
		}
		textX := line.X
		if line.Serif {
			textX += headingOffsetX
		}
		var textLine strings.Builder
		pendingDx := 0.0
		pendingDy := 0.0
		for _, run := range line.Spans {
			if run.Text == "" {
				continue
			}
			attrs := ""
			if run.Bold || line.BaseBold {
				attrs += ` font-weight="700"`
			} else if run.Italic {
				attrs += fmt.Sprintf(` font-weight="%d"`, italicWeight)
			}
			if run.Italic {
				attrs += ` font-style="italic"`
			}
			writeStyledRun(&textLine, run.Text, attrs, line.Serif, run.Italic, line.FontSize, &pendingDx, &pendingDy)
		}
		if textLine.Len() > 0 {
			// Headings are slightly tracked in by the official serif layout;
			// matching it keeps the title width and column alignment exact.
			attrs := ""
			style := fmt.Sprintf(` font-weight="%d"`, bodyWeight)
			if line.Serif {
				attrs += fmt.Sprintf(` letter-spacing="%s"`, fnum(headingTrack))
				if headingStroke > 0 {
					style = fmt.Sprintf(` stroke="#000000" stroke-width="%s" stroke-linejoin="round"`, fnum(headingStroke))
				}
			}
			fmt.Fprintf(out, `<text x="%s" y="%s" font-family="%s" font-size="%s" fill="#000000"%s%s xml:space="preserve">%s</text>`,
				fnum(textX), fnum(line.Baseline), family, fnum(line.FontSize), style, attrs, textLine.String())
		}
		b.grow(line.Baseline + 8)
	}
	return built.finalY
}
