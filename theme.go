package main

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// pal is the frame's palette, from the window's theme (light or dark).
type pal struct {
	bg, panel, bar, line, text, muted, faint, accent, hover, sel, warn ui.Color
}

func palette(t *ui.Theme) pal {
	if t.Dark {
		return pal{
			bg: ui.Hex("#1e1e1e"), panel: ui.Hex("#252525"), bar: ui.Hex("#2a2a2a"), line: ui.Hex("#363636"),
			text: ui.Hex("#dcddde"), muted: ui.Hex("#999999"), faint: ui.Hex("#6b6b6b"), accent: ui.Hex("#8b7cf6"),
			hover: ui.RGBA(255, 255, 255, 0.06), sel: ui.RGBA(139, 124, 246, 0.22), warn: ui.Hex("#e5a50a"),
		}
	}
	return pal{
		bg: ui.Hex("#ffffff"), panel: ui.Hex("#f6f6f7"), bar: ui.Hex("#ececee"), line: ui.Hex("#e0e0e3"),
		text: ui.Hex("#222222"), muted: ui.Hex("#6b6b6f"), faint: ui.Hex("#a0a0a5"), accent: ui.Hex("#705dcf"),
		hover: ui.RGBA(0, 0, 0, 0.05), sel: ui.RGBA(112, 93, 207, 0.16), warn: ui.Hex("#b7791f"),
	}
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
	icCommand   = icon(`<path d="M9 6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3Z"/>`)
)

func fullScreenHint() string {
	if runtime.GOOS == "darwin" {
		return "⌃⌘F"
	}
	return "F11"
}

func keyHint(k string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + k
	}
	return "Ctrl+" + k
}

func iconButton(c *ui.Context, p pal, ic *ui.SVG, label string, on bool, fn func()) ui.Element {
	b := ui.ButtonBase(c).Size(28, 28).Center().Radius(6).Label(label).Tooltip(label).TextColor(p.muted).Shrink(0)
	switch {
	case on:
		b.Background(p.sel).TextColor(p.accent)
	case b.Hovered():
		b.Background(p.hover).TextColor(p.text)
	}
	b.OnClick(fn).Children(func() { ui.Icon(c, ic).FontSize(17) })
	return b
}

func textButton(c *ui.Context, p pal, label string, primary bool, fn func()) ui.Element {
	b := ui.ButtonBase(c).Height(30).Padding(0, 12).Radius(6).Label(label).Border(1, p.line).TextColor(p.text)
	if primary {
		b.Background(p.accent).TextColor(ui.Hex("#ffffff")).Border(0, p.accent)
	} else if b.Hovered() {
		b.Background(p.hover)
	}
	if b.FocusVisible() {
		b.Border(2, p.accent)
	}
	b.OnClick(fn).Children(func() { ui.Text(c, label).FontSize(13) })
	return b
}

func sectionTitle(c *ui.Context, p pal, s string) ui.Element {
	return ui.Text(c, s).FontSize(11).FontWeight(700).TextColor(p.muted).LetterSpacing(0.5).SingleLine()
}
