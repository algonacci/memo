package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The title bar every app shares (go-mygo-starter/specification/title-bar-requirements.md).
const (
	headerHeight = 52 // H
	headerGap    = 12 // G, between the window controls and the content
	headerPad    = 12 // the app's own padding where no controls are
	// closeButtonHeight is AppKit's close button frame, measured on macOS 15.
	closeButtonHeight = 16
)

// trafficLights centers the macOS window controls in the header; X keeps
// the close button about as far from the left edge as from the top.
var trafficLights = &mygo.Point{X: 20, Y: (headerHeight - closeButtonHeight) / 2}

// header is the title bar row: as tall in full screen as in a window, and
// clear of the window controls on whichever side they are.
func header(c *ui.Context) ui.Element {
	bar := c.TitleBar()
	side := func(inset float32) float32 {
		if inset > 0 {
			return inset + headerGap
		}
		return headerPad
	}
	return ui.Row(c).Height(max(bar.Height, headerHeight)).Shrink(0).FillWidth().AlignItems(ui.Center).
		Padding(0, side(bar.Right), 0, side(bar.Left)).DragWindow()
}
