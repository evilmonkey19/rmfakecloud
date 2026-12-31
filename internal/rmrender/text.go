package rmrender

import (
	"fmt"
	"strings"

	"github.com/ddvk/rmfakecloud/internal/rm6"
)

const (
	// The official app leaves a little padding inside the text frame. The
	// RootTextBlock coordinates are relative to the page centre.
	textOffsetX = 103.0
	textOffsetY = 37.0

	bodyFontSize    = 25.0
	bodyLineHeight  = 36.5
	bodyBaseline    = 27.75
	headingFontSize = 48.6
	headingLineH    = 58.2
	headingBaseline = 48.6
	paragraphGap    = 20.0
	// A blank paragraph already contributes a full line box; adding the
	// complete paragraph gap as well makes the break after a header block
	// drift away from the body leading.
	blankParagraphGap = 15.0
	// Synthetic oblique in the browser keeps upright glyph advances, which
	// shifts an italic line's left ink edge a few units into the column.
	// Compensate so italic metadata lines share the title/body left edge.
	italicLeftCompensation = 3.0

	// The official app renders typed ink a touch heavier than the regular
	// open fonts at this size. A hairline stroke matches its contrast
	// without changing the font weight or glyph metrics.
	textStroke = 0.25
)

const (
	sansFamily  = "'RM Sans', 'Inter', Arial, Helvetica, sans-serif"
	serifFamily = "'RM Serif', 'Playfair Display', Georgia, 'Times New Roman', serif"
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

func layoutTextV6(out *strings.Builder, t *rm6.TextData, b *svgBuilder) float64 {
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
		baseWeight := "400"
		if serif {
			fontSize = headingFontSize
			lineHeight = headingLineH
			baselineOffset = headingBaseline
		}
		if style == rm6.ParagraphBold {
			baseWeight = "700"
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
		allItalic := true
		for _, run := range p.Runs {
			if run.Text != "" && !run.Italic {
				allItalic = false
				break
			}
		}
		family := sansFamily
		if serif {
			family = serifFamily
		}
		for li, line := range lines {
			lineTop := y
			baseline := lineTop + baselineOffset
			if li == 0 {
				if marker != "" {
					mx := blockX + 8
					if style == rm6.ParagraphBullet2 {
						mx = blockX + 34
					}
					fmt.Fprintf(out, `<text x="%s" y="%s" font-family="%s" font-size="%s" fill="#000000">%s</text>`,
						fnum(mx), fnum(baseline), sansFamily, fnum(bodyFontSize), xmlEsc(marker))
				}
				if checkbox {
					bx := blockX + 2
					by := lineTop + (lineHeight-20)/2
					fmt.Fprintf(out, `<rect x="%s" y="%s" width="20" height="20" rx="2" fill="none" stroke="#000000" stroke-width="2"/>`,
						fnum(bx), fnum(by))
					if checked {
						fmt.Fprintf(out, `<path d="M%s %s L%s %s L%s %s" fill="none" stroke="#000000" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>`,
							fnum(bx+4), fnum(by+10), fnum(bx+8), fnum(by+14), fnum(bx+16), fnum(by+5))
					}
				}
			}
			textX := blockX + indent
			if allItalic {
				textX -= italicLeftCompensation
			}
			var textLine strings.Builder
			for _, run := range line {
				if run.Text == "" {
					continue
				}
				attrs := ""
				if run.Bold || baseWeight == "700" {
					attrs += ` font-weight="700"`
				}
				if run.Italic {
					attrs += ` font-style="italic"`
				}
				fmt.Fprintf(&textLine, `<tspan%s>%s</tspan>`, attrs, xmlEsc(run.Text))
			}
			if textLine.Len() > 0 {
				// Headings are slightly tracked in by the official serif layout;
				// matching it keeps the title width and column alignment exact.
				attrs := ""
				if serif {
					attrs += ` letter-spacing="-0.3"`
				}
				fmt.Fprintf(out, `<text x="%s" y="%s" font-family="%s" font-size="%s" fill="#000000" stroke="#000000" stroke-width="%s" stroke-linejoin="round"%s xml:space="preserve">%s</text>`,
					fnum(textX), fnum(baseline), family, fnum(fontSize), fnum(textStroke), attrs, textLine.String())
			}
			b.grow(baseline + 8)
			y += lineHeight
		}
		y += paragraphGap
	}
	return y
}
