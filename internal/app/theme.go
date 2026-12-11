package app

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Light mode keeps the porcelain "Switchboard" surfaces. Dark mode follows
// JetBrains' new UI hierarchy: charcoal panels, quiet borders and a softer,
// familiar terminal palette. Status colours stay reserved for their meaning.
var (
	colBg             ui.Color
	colPanelTop       ui.Color
	colPanel          ui.Color
	colPanelDeep      ui.Color
	colPanel2         ui.Color
	colCard           ui.Color
	colCardTop        ui.Color
	colLine           ui.Color
	colLine2          ui.Color
	colText           ui.Color
	colText2          ui.Color
	colMuted          ui.Color
	colMuted2         ui.Color
	colCyan           ui.Color
	colViolet         ui.Color
	colGreen          ui.Color
	colAmber          ui.Color
	colRed            ui.Color
	colBlue           ui.Color
	colTrack          ui.Color
	colInk            ui.Color
	colTermTop        ui.Color
	colTermBg         ui.Color
	colTermLine       ui.Color
	colTreeBg         ui.Color
	colFileLink       ui.Color
	colFilePerm       ui.Color
	colAccentText     ui.Color
	colAccentSoft     ui.Color
	colAccentLine     ui.Color
	colSurfaceHover   ui.Color
	colSurfacePressed ui.Color
	colAccentHover    ui.Color
	colAccentPressed  ui.Color
	colScrollbar      ui.Color
)

func setPalette(dark bool) {
	if dark {
		colBg = ui.Hex("#18191C")
		colPanelTop = ui.Hex("#26282C")
		colPanel = ui.Hex("#2B2D30")
		colPanelDeep = ui.Hex("#1E1F22")
		colPanel2 = ui.Hex("#313338")
		colCard = ui.Hex("#2B2D30")
		colCardTop = ui.Hex("#2B2D30")
		colLine = ui.Hex("#34373C")
		colLine2 = ui.Hex("#4A4D53")
		colText = ui.Hex("#DFE1E5")
		colText2 = ui.Hex("#BCBEC4")
		colMuted = ui.Hex("#8C8F94")
		colMuted2 = ui.Hex("#6F737A")
		colCyan = ui.Hex("#4D8DFF")
		colViolet = ui.Hex("#B49BD8")
		colGreen = ui.Hex("#6AAB73")
		colAmber = ui.Hex("#CFA85A")
		colRed = ui.Hex("#E06C75")
		colBlue = ui.Hex("#4C9CFF")
		colTrack = ui.RGBA(255, 255, 255, 0.08)
		colInk = ui.Hex("#1E1F22")
		colTermTop = ui.Hex("#26282C")
		colTermBg = ui.Hex("#1E1F22")
		colTermLine = ui.Hex("#34373C")
		colTreeBg = ui.Hex("#1E1F22")
		colFileLink = ui.Hex("#9CB7E5")
		colFilePerm = ui.Hex("#7EA7D8")
		colAccentText = ui.Hex("#FFFFFF")
		colSurfaceHover = ui.Hex("#2E3035")
		colSurfacePressed = ui.Hex("#35383D")
		colAccentHover = ui.Hex("#6BA3FF")
		colAccentPressed = ui.Hex("#3C7BF0")
		colScrollbar = ui.RGBA(255, 255, 255, 0.18)
		return
	}

	colBg = ui.Hex("#F2F3F5")
	colPanelTop = ui.Hex("#F7F8FA")
	colPanel = ui.Hex("#FFFFFF")
	colPanelDeep = ui.Hex("#FFFFFF")
	colPanel2 = ui.Hex("#F7F8FA")
	colCard = ui.Hex("#FFFFFF")
	colCardTop = ui.Hex("#FFFFFF")
	colLine = ui.Hex("#E1E3E6")
	colLine2 = ui.Hex("#C9CCD1")
	colText = ui.Hex("#1E1F22")
	colText2 = ui.Hex("#3C3F44")
	colMuted = ui.Hex("#6F737A")
	colMuted2 = ui.Hex("#9A9DA3")
	colCyan = ui.Hex("#3574F0")
	colViolet = ui.Hex("#7C5CF0")
	colGreen = ui.Hex("#1E8E3E")
	colAmber = ui.Hex("#A66A00")
	colRed = ui.Hex("#C7222D")
	colBlue = ui.Hex("#0E7EB8")
	colTrack = ui.RGBA(30, 31, 34, 0.08)
	colInk = ui.Hex("#FFFFFF")
	colTermTop = ui.Hex("#F7F8FA")
	colTermBg = ui.Hex("#FFFFFF")
	colTermLine = ui.Hex("#E4E6E9")
	colTreeBg = ui.Hex("#FFFFFF")
	colFileLink = ui.Hex("#7C5CF0")
	colFilePerm = ui.Hex("#1A67A8")
	colAccentText = ui.Hex("#FFFFFF")
	colSurfaceHover = ui.Hex("#EEF0F3")
	colSurfacePressed = ui.Hex("#E5E8EC")
	colAccentHover = ui.Hex("#2A63D4")
	colAccentPressed = ui.Hex("#2456BC")
	colScrollbar = ui.Hex("#C8CCD2")
}

// colorIsDark reports whether a color is dark, as the terminal's themes
// reckon it: by the perceived brightness of its components.
func colorIsDark(c ui.Color) bool {
	return 299*int(c.R)+587*int(c.G)+114*int(c.B) < 128*1000
}

func (a *App) uiDark() bool {
	switch a.settings.Theme {
	case 1:
		return true
	case 2:
		return false
	default:
		return a.systemDark
	}
}

func (a *App) themeSource() mygo.ThemeSource {
	switch a.settings.Theme {
	case 1:
		return mygo.ThemeDark
	case 2:
		return mygo.ThemeLight
	default:
		return mygo.ThemeSystem
	}
}

func (a *App) toggleTheme() {
	if a.uiDark() {
		a.setThemeMode(2)
	} else {
		a.setThemeMode(1)
	}
}

func (a *App) updatePalette(dark bool) {
	setPalette(dark)
	colCyan, colBlue, colAccentHover, colAccentPressed, colAccentSoft, colAccentLine =
		accentPalette(dark, a.settings.Accent)
	a.applySchemeBackground(dark)
}

// applySchemeBackground lets the monitor and file panels share the scheme's
// surface when it agrees with the window's light or dark appearance; a
// light scheme in a dark window stays out of the chrome, where its light
// background would hurt the app's text colors.
func (a *App) applySchemeBackground(dark bool) {
	if a.settings.TerminalScheme == "" {
		return
	}
	th, ok := a.schemeTheme(a.settings.TerminalScheme)
	if ok && colorIsDark(th.Background) == dark {
		colTermBg = th.Background
	}
}

func (a *App) setAccent(index int) {
	if index < 0 || index >= len(accentChoices) {
		return
	}
	a.settings.Accent = index
	a.updatePalette(a.uiDark())
	a.applyTermSettings()
	a.refreshEditorWindow()
	if a.store != nil {
		_ = a.store.SetSetting(a.ctx, "ui.accent", strconv.Itoa(index))
	}
}

func (a *App) setThemeMode(mode int) {
	if a.settings.Theme == mode {
		return
	}
	a.settings.Theme = mode
	a.updatePalette(a.uiDark())
	a.applyTermSettings()
	a.ApplyThemeSource()
	if a.store != nil {
		_ = a.store.SetSetting(a.ctx, "terminal.theme", strconv.Itoa(a.settings.Theme))
	}
}

// ApplyThemeSource makes the native window controls and menus follow the
// app's saved theme. Call it after the window is attached.
func (a *App) ApplyThemeSource() {
	if a.win == nil {
		return
	}
	source := a.themeSource()
	mygo.Theme.SetSource(source)
	switch source {
	case mygo.ThemeDark:
		a.systemDark = true
	case mygo.ThemeLight:
		a.systemDark = false
	case mygo.ThemeSystem:
		a.systemDark = mygo.Theme.IsDark()
	}
	a.win.Invalidate()
	a.refreshEditorWindow()
}

// OnSystemAppearanceChanged refreshes the colors when the OS appearance
// changes while the app follows the system.
func (a *App) OnSystemAppearanceChanged() {
	if a.win == nil {
		return
	}
	a.post(func() {
		a.systemDark = mygo.Theme.IsDark()
		a.refreshEditorWindow()
	})
}

// accentChoices is the order the settings show the accents in: mint green
// first, which is also the default.
type accentChoice struct {
	index int
	label string
}

const defaultAccent = 1

var accentChoices = []accentChoice{
	{1, "薄荷绿"},
	{0, "蓝色"},
	{2, "紫色"},
	{3, "橙色"},
	{4, "玫瑰粉"},
	{5, "翡翠绿"},
	{6, "琥珀金"},
	{7, "靛蓝"},
}

// accentPalette returns the design tokens for one accent choice: accent,
// accent-2, hover, pressed, accent-soft and accent-line.
func accentPalette(dark bool, index int) (ui.Color, ui.Color, ui.Color, ui.Color, ui.Color, ui.Color) {
	if index < 0 || index >= len(accentChoices) {
		index = defaultAccent
	}
	if dark {
		switch index {
		case 1: // mint green
			return ui.Hex("#2DD4BF"), ui.Hex("#38BDF8"), ui.Hex("#5EEAD4"), ui.Hex("#14B8A6"),
				ui.Hex("#2DD4BF").Alpha(0.13), ui.Hex("#2DD4BF").Alpha(0.42)
		case 2: // violet
			return ui.Hex("#A78BFA"), ui.Hex("#F0ABFC"), ui.Hex("#C4B5FD"), ui.Hex("#8B5CF6"),
				ui.Hex("#A78BFA").Alpha(0.14), ui.Hex("#A78BFA").Alpha(0.44)
		case 3: // orange
			return ui.Hex("#FB923C"), ui.Hex("#FBBF24"), ui.Hex("#FDBA74"), ui.Hex("#F97316"),
				ui.Hex("#FB923C").Alpha(0.14), ui.Hex("#FB923C").Alpha(0.44)
		case 4: // rose
			return ui.Hex("#F472B6"), ui.Hex("#FDA4AF"), ui.Hex("#F9A8D4"), ui.Hex("#EC4899"),
				ui.Hex("#F472B6").Alpha(0.14), ui.Hex("#F472B6").Alpha(0.44)
		case 5: // emerald
			return ui.Hex("#34D399"), ui.Hex("#5EEAD4"), ui.Hex("#6EE7B7"), ui.Hex("#10B981"),
				ui.Hex("#34D399").Alpha(0.13), ui.Hex("#34D399").Alpha(0.42)
		case 6: // gold
			return ui.Hex("#FBBF24"), ui.Hex("#FDE68A"), ui.Hex("#FCD34D"), ui.Hex("#F59E0B"),
				ui.Hex("#FBBF24").Alpha(0.14), ui.Hex("#FBBF24").Alpha(0.44)
		case 7: // indigo
			return ui.Hex("#818CF8"), ui.Hex("#C7D2FE"), ui.Hex("#A5B4FC"), ui.Hex("#6366F1"),
				ui.Hex("#818CF8").Alpha(0.13), ui.Hex("#818CF8").Alpha(0.42)
		default: // blue
			return ui.Hex("#4D8DFF"), ui.Hex("#38D6FF"), ui.Hex("#6BA3FF"), ui.Hex("#3C7BF0"),
				ui.Hex("#4D8DFF").Alpha(0.13), ui.Hex("#4D8DFF").Alpha(0.42)
		}
	}
	switch index {
	case 1: // mint green
		return ui.Hex("#0D9488"), ui.Hex("#0891B2"), ui.Hex("#0F766E"), ui.Hex("#115E59"),
			ui.Hex("#0D9488").Alpha(0.09), ui.Hex("#0D9488").Alpha(0.35)
	case 2: // violet
		return ui.Hex("#7C3AED"), ui.Hex("#C026D3"), ui.Hex("#6D28D9"), ui.Hex("#5B21B6"),
			ui.Hex("#7C3AED").Alpha(0.09), ui.Hex("#7C3AED").Alpha(0.35)
	case 3: // orange
		return ui.Hex("#EA580C"), ui.Hex("#D97706"), ui.Hex("#C2410C"), ui.Hex("#9A3412"),
			ui.Hex("#EA580C").Alpha(0.09), ui.Hex("#EA580C").Alpha(0.35)
	case 4: // rose
		return ui.Hex("#DB2777"), ui.Hex("#E11D48"), ui.Hex("#BE185D"), ui.Hex("#9D174D"),
			ui.Hex("#DB2777").Alpha(0.09), ui.Hex("#DB2777").Alpha(0.35)
	case 5: // emerald
		return ui.Hex("#059669"), ui.Hex("#0D9488"), ui.Hex("#047857"), ui.Hex("#065F46"),
			ui.Hex("#059669").Alpha(0.09), ui.Hex("#059669").Alpha(0.35)
	case 6: // gold
		return ui.Hex("#D97706"), ui.Hex("#CA8A04"), ui.Hex("#B45309"), ui.Hex("#92400E"),
			ui.Hex("#D97706").Alpha(0.09), ui.Hex("#D97706").Alpha(0.35)
	case 7: // indigo
		return ui.Hex("#4F46E5"), ui.Hex("#7C3AED"), ui.Hex("#4338CA"), ui.Hex("#3730A3"),
			ui.Hex("#4F46E5").Alpha(0.09), ui.Hex("#4F46E5").Alpha(0.35)
	default: // blue
		return ui.Hex("#3574F0"), ui.Hex("#0B7FBF"), ui.Hex("#2A63D4"), ui.Hex("#2456BC"),
			ui.Hex("#3574F0").Alpha(0.09), ui.Hex("#3574F0").Alpha(0.35)
	}
}

func (a *App) applyTheme(c *ui.Context) *ui.Theme {
	dark := a.uiDark()
	a.updatePalette(dark)

	base := *ui.DarkTheme()
	if !dark {
		base = *ui.LightTheme()
	}
	// Popup menus draw their panels with Theme.Background; the panel color
	// keeps them in the same surface family as dialogs and side panels
	// instead of cutting a darker hole into the terminal.
	base.Background = colPanel
	base.Surface = colPanel2
	base.SurfaceHover = colSurfaceHover
	base.SurfacePressed = colSurfacePressed
	base.Border = colLine
	base.Text = colText
	base.TextMuted = colMuted
	base.Accent = colCyan
	base.AccentHover = colAccentHover
	base.AccentPressed = colAccentPressed
	base.AccentText = colAccentText
	base.Danger = colRed
	base.Warning = colAmber
	base.Success = colGreen
	base.Selection = colAccentSoft
	base.Focus = colAccentLine
	base.Scrollbar = colScrollbar
	base.ScrollbarWidth = 8
	base.Radius = 8
	// The fourth unit gives popup menus, switches and the other built-in
	// widgets a little more room; the app's own layout sets its sizes.
	base.Spacing = 4
	base.FontSize = 11
	base.Font = a.settings.UIFontFamily

	c.SetTheme(&base)
	return &base
}
