package main

import "github.com/egoist/mygo/ui"

// The shared controls (go-mygo-starter components.go, UI-005..009), in
// Memo's colors.

type buttonKind int

const (
	primary buttonKind = iota
	secondary
	ghost
	danger
)

// button is a labeled action. Focus rings come from the theme (Focus), so
// every control shows the same one.
func button(c *ui.Context, p pal, kind buttonKind, label string, action func()) ui.Element {
	b := ui.ButtonBase(c).Height(controlHeight).Padding(0, 14).Radius(radius).Label(label).Shrink(0)
	switch kind {
	case primary:
		b.Background(p.accent).TextColor(p.accentText)
	case secondary:
		b.Border(1, p.line).TextColor(p.text)
	case ghost:
		b.TextColor(p.text)
	case danger:
		b.Background(p.danger).TextColor(ui.Hex("#ffffff"))
	}
	if kind != primary && kind != danger && b.Hovered() {
		b.Background(p.hover)
	}
	b.OnClick(action)
	b.Children(func() { ui.Text(c, label) })
	return b
}

// iconButton is an action without text: it always names itself in a
// tooltip, with its shortcut when it has one (UI-009).
func iconButton(c *ui.Context, p pal, ic *ui.SVG, label, hint string, on bool, action func()) ui.Element {
	tip := label
	if hint != "" {
		tip += " (" + hint + ")"
	}
	b := ui.ButtonBase(c).Size(iconButtonSize, iconButtonSize).Center().Radius(radius - 2).
		Label(label).Tooltip(tip).TextColor(p.muted).Shrink(0)
	switch {
	case on:
		b.Background(p.sel).TextColor(p.accent)
	case b.Hovered():
		b.Background(p.hover).TextColor(p.text)
	}
	b.OnClick(action)
	b.Children(func() { ui.Icon(c, ic).FontSize(17) })
	return b
}

// errorBanner stays until it is dismissed or retried (UI-006): errors are
// never only a toast.
func errorBanner(c *ui.Context, p pal, message string, retry, dismiss func()) {
	ui.Row(c).FillWidth().Gap(10).Padding(10, 12).Radius(radius).Background(p.dangerSoft).
		AlignItems(ui.Center).Label("Error").Children(func() {
		ui.Icon(c, icAlert).FontSize(16).TextColor(p.danger).Shrink(0)
		ui.Text(c, message).TextColor(p.text).Wrap().Grow(1).MinWidth(0)
		if retry != nil {
			button(c, p, secondary, "Retry", retry)
		}
		button(c, p, ghost, "Dismiss", dismiss)
	})
}

// dialogPanel gives a DialogBase the shared look.
func dialogPanel(c *ui.Context, p pal, backdrop, panel ui.Element, width float32) {
	backdrop.Background(p.backdrop)
	w, _ := c.Size()
	panel.Width(min(width, w-32)).Padding(dialogPad).Gap(12).Radius(dialogRadius).
		Background(p.panel).Border(1, p.line)
}

// dialog is the one look for Memo's own dialogs (help, forms): Escape
// and a click outside close it. Confirmations use confirm instead.
func dialog(c *ui.Context, p pal, open *bool, width float32, title string, body func()) {
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		dialogPanel(c, p, backdrop, panel, width)
		ui.Text(c, title).FontSize(15).FontWeight(700).TextColor(p.text).Wrap()
		body()
	})
}

// confirm asks before something is lost (UI-005): Cancel first, with the
// focus and Enter; the action in the danger color. It reports true once
// the action is chosen.
func confirm(c *ui.Context, open *bool, title, message, action string) bool {
	return ui.AlertDialogWith(c, open, title, message,
		ui.AlertButton{Label: "Cancel"}, ui.AlertButton{Label: action, Destructive: true}) == 1
}

// textField is a dialog's single-line input.
func textField(c *ui.Context, p pal, value *string, label string) ui.Element {
	return ui.TextInputBase(c, value).Label(label).FillWidth().Height(controlHeight).Padding(6, 10).
		Radius(radius).Background(p.bg).Border(1, p.line)
}
