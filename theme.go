package main

import (
	"github.com/egoist/mygo/ui"
)

// Shared tokens (go-mygo-starter/specification/ui-baseline-requirements.md,
// UI-008). Memo keeps its own colors; sizes and radii are the starter's.
const (
	radius         = 8   // buttons, inputs, rows
	dialogRadius   = 12  //
	controlHeight  = 32  // buttons and inputs
	iconButtonSize = 28  //
	fontSize       = 13  //
	hintFontSize   = 12  //
	dialogPad      = 20  //
	confirmWidth   = 420 //
	formWidth      = 520 // help, forms
)

// pal is the frame's palette, light or dark.
type pal struct {
	dark                                             bool
	bg, panel, bar, line, text, muted, faint, accent ui.Color
	accentText, hover, sel, warn, danger, dangerSoft ui.Color
	backdrop                                         ui.Color
}

func paletteFor(dark bool) pal {
	if dark {
		return pal{
			dark: true,
			bg:   ui.Hex("#1e1e1e"), panel: ui.Hex("#252525"), bar: ui.Hex("#2a2a2a"), line: ui.Hex("#363636"),
			text: ui.Hex("#dcddde"), muted: ui.Hex("#999999"), faint: ui.Hex("#6b6b6b"), accent: ui.Hex("#8b7cf6"),
			accentText: ui.Hex("#ffffff"),
			hover:      ui.RGBA(255, 255, 255, 0.06), sel: ui.RGBA(139, 124, 246, 0.22), warn: ui.Hex("#e5a50a"),
			danger: ui.Hex("#f2667a"), dangerSoft: ui.RGBA(242, 102, 122, 0.14),
			backdrop: ui.RGBA(0, 0, 0, 0.5),
		}
	}
	return pal{
		bg: ui.Hex("#ffffff"), panel: ui.Hex("#f6f6f7"), bar: ui.Hex("#ececee"), line: ui.Hex("#e0e0e3"),
		text: ui.Hex("#222222"), muted: ui.Hex("#6b6b6f"), faint: ui.Hex("#a0a0a5"), accent: ui.Hex("#705dcf"),
		accentText: ui.Hex("#ffffff"),
		hover:      ui.RGBA(0, 0, 0, 0.05), sel: ui.RGBA(112, 93, 207, 0.16), warn: ui.Hex("#b7791f"),
		danger: ui.Hex("#c92f45"), dangerSoft: ui.RGBA(201, 47, 69, 0.1),
		backdrop: ui.RGBA(0, 0, 0, 0.32),
	}
}

// isDark resolves the stored choice; "system" follows the frame's theme,
// which MyGo keeps in step with the desktop.
func isDark(c *ui.Context, choice string) bool {
	switch choice {
	case themeLight:
		return false
	case themeDark:
		return true
	}
	return c.Theme().Dark
}

// appTheme gives MyGo's own widgets (alerts, toasts, inputs, the palette,
// focus rings) the same palette and tokens as Memo's.
func appTheme(p pal) *ui.Theme {
	t := *ui.LightTheme()
	if p.dark {
		t = *ui.DarkTheme()
	}
	t.Background, t.Surface = p.bg, p.panel
	t.Border, t.Text, t.TextMuted = p.line, p.text, p.muted
	t.Accent, t.AccentText, t.Focus = p.accent, p.accentText, p.accent
	t.Danger = p.danger
	t.Radius, t.FontSize = radius, fontSize
	return &t
}

func icon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	icFiles     = icon(`<path d="M3 7V4h6l2 3h10v13H3Z"/>`)
	icSearch    = icon(`<circle cx="10" cy="10" r="6"/><path d="m15 15 6 6"/>`)
	icTag       = icon(`<path d="M3 3h8l10 10-8 8L3 11Z"/><circle cx="7.5" cy="7.5" r="1.5"/>`)
	icNewNote   = icon(`<path d="M13 3H6v18h12V8Z"/><path d="M13 3v5h5M12 11v6M9 14h6"/>`)
	icNewFolder = icon(`<path d="M3 7V4h6l2 3h10v13H3Z"/><path d="M12 10v6M9 13h6"/>`)
	icCalendar  = icon(`<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/>`)
	icClose     = icon(`<path d="m6 6 12 12M18 6 6 18"/>`)
	icChevronR  = icon(`<path d="m9 6 6 6-6 6"/>`)
	icChevronD  = icon(`<path d="m6 9 6 6 6-6"/>`)
	icLeft      = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>`)
	icRight     = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M15 4v16"/>`)
	icEdit      = icon(`<path d="M4 20h4L19 9l-4-4L4 16Z"/>`)
	icEye       = icon(`<path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>`)
	icSplit     = icon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M12 4v16"/>`)
	icVault     = icon(`<path d="M4 4h16v16H4Z"/><circle cx="12" cy="12" r="3"/><path d="M12 9V6M12 18v-3"/>`)
	icGraph     = icon(`<circle cx="6" cy="7" r="2.5"/><circle cx="18" cy="6" r="2.5"/><circle cx="12" cy="18" r="2.5"/><path d="M8.4 7.6 15.5 6.4M7.2 9.2l3.6 6.6M16.9 8.3l-3.7 7.4"/>`)
	icGear      = icon(`<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9 7 7M17 17l2.1 2.1M4.9 19.1 7 17M17 7l2.1-2.1"/>`)
	// The Commands icon is a search glass, not ⌘: the Mac key's glyph means
	// nothing on Linux and Windows (UI-013).
	icCommand = icon(`<circle cx="11" cy="11" r="6"/><path d="m20 20-4.5-4.5"/>`)
	icAlert   = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 7v6M12 16.5v.5"/>`)
)

func sectionTitle(c *ui.Context, p pal, s string) ui.Element {
	return ui.Text(c, s).FontSize(11).FontWeight(700).TextColor(p.muted).LetterSpacing(0.5).SingleLine()
}
