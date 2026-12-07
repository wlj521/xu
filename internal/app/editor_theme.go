package app

import (
	"math"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editorTheme follows the active terminal scheme: the editor uses the same
// background, foreground and 16 ANSI colors, so code reads like the output in
// the terminal instead of switching to a separate GitHub palette.
func (a *App) editorTheme() *editor.Theme {
	light, dark := a.termThemes()
	if a.uiDark() {
		return editorThemeFromTerminal(dark)
	}
	return editorThemeFromTerminal(light)
}

func editorThemeFromTerminal(th *terminal.Theme) *editor.Theme {
	if th == nil {
		th = terminal.DarkTheme()
	}
	bg := th.Background
	if bg.A == 0 {
		bg = colTermBg
	}
	fg := th.Foreground
	if fg.A == 0 {
		fg = colText
	}
	dark := colorIsDark(bg)
	ansi := func(base int) ui.Color {
		index := base
		if dark {
			index += 8
		}
		return readableOn(bg, th.Palette[index], fg)
	}
	comment := readableOn(bg, th.Palette[8], fg).Mix(bg, 0.18)
	comment = readableOn(bg, comment, fg)
	selection := th.Selection
	if selection.A == 0 {
		selection = fg.Alpha(0.20)
	}
	cursor := th.Cursor
	if cursor.A == 0 {
		cursor = fg
	}

	theme := &editor.Theme{
		Background:        bg,
		Text:              fg,
		LineNumber:        fg.Alpha(0.58),
		ActiveLineNumber:  fg,
		ActiveLine:        fg.Alpha(0.055),
		Selection:         selection,
		InactiveSelection: selection.Alpha(0.60),
		Cursor:            cursor,
		MatchingBracket:   fg.Alpha(0.38),
		Match:             ansi(3).Alpha(0.26),
		CurrentMatch:      ansi(3).Alpha(0.48),
		Occurrence:        fg.Alpha(0.09),
		IndentGuide:       fg.Alpha(0.11),
		ActiveIndentGuide: fg.Alpha(0.24),
		WrapGuide:         fg.Alpha(0.19),
		Whitespace:        fg.Alpha(0.35),
		Error:             ansi(1),
		Warning:           ansi(3),
		Info:              ansi(4),
		Hint:              comment,
		Added:             ansi(2),
		Deleted:           ansi(1),
		Modified:          ansi(4),
	}

	set := func(kind editor.TokenKind, color ui.Color, bold, italic bool) {
		theme.Tokens[kind] = editor.TokenStyle{
			Color:  color,
			Bold:   bold,
			Italic: italic,
		}
	}
	set(editor.TokenText, fg, false, false)
	set(editor.TokenKeyword, ansi(5), true, false)
	set(editor.TokenType, ansi(3), false, false)
	set(editor.TokenFunction, ansi(6), false, false)
	set(editor.TokenVariable, fg, false, false)
	set(editor.TokenProperty, ansi(4), false, false)
	set(editor.TokenConstant, ansi(3), false, false)
	set(editor.TokenNumber, ansi(3), false, false)
	set(editor.TokenString, ansi(2), false, false)
	set(editor.TokenEscape, ansi(6), false, false)
	set(editor.TokenRegexp, ansi(2), false, false)
	set(editor.TokenComment, comment, false, true)
	set(editor.TokenOperator, ansi(5), false, false)
	set(editor.TokenPunctuation, fg.Alpha(0.82), false, false)
	set(editor.TokenTag, ansi(1), false, false)
	set(editor.TokenAttribute, ansi(3), false, false)
	set(editor.TokenMeta, ansi(6), false, false)
	set(editor.TokenHeading, ansi(4), true, false)
	set(editor.TokenEmphasis, fg, false, true)
	set(editor.TokenStrong, fg, true, false)
	set(editor.TokenLink, ansi(4), false, false)
	set(editor.TokenCode, ansi(2), false, false)
	set(editor.TokenInserted, ansi(2), false, false)
	set(editor.TokenDeleted, ansi(1), false, false)
	set(editor.TokenInvalid, ansi(1), true, false)
	return theme
}

// readableOn keeps syntax colors legible on themes whose ANSI colors are
// close to the background, while preserving as much of the scheme as it can.
func readableOn(bg, c, fg ui.Color) ui.Color {
	c = c.Over(bg)
	if colorContrast(c, bg) >= 3 {
		return c
	}
	for step := 1; step <= 8; step++ {
		mixed := c.MixOklab(fg, float32(step)/8)
		if colorContrast(mixed, bg) >= 3 {
			return mixed
		}
	}
	return fg
}

func colorContrast(a, b ui.Color) float64 {
	la, lb := colorLuminance(a), colorLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func colorLuminance(c ui.Color) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}
