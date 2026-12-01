package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TB-001
func TestTrafficLightsCenteredInHeader(t *testing.T) {
	if got := 2*trafficLights.Y + closeButtonHeight; got != headerHeight {
		t.Fatalf("traffic lights take a %d px title bar, header is %d", got, headerHeight)
	}
}

// TB-002, TB-003
func TestHeaderClearsWindowControls(t *testing.T) {
	_, _, tt, _ := setup(t, map[string]string{"a.md": "# A\n"})
	const w = 1200
	for _, tc := range []struct {
		name string
		bar  ui.TitleBar
	}{
		{"full screen", ui.TitleBar{}},
		{"macOS", ui.TitleBar{Height: headerHeight, Left: 74, Bottom: 34}},
		{"Windows", ui.TitleBar{Height: headerHeight, Right: 138, Bottom: headerHeight}},
	} {
		tt.SetTitleBar(tc.bar)
		tt.Frame()
		first, ok1 := tt.Find("Toggle left sidebar")
		last, ok2 := tt.Find("Toggle right sidebar")
		if !ok1 || !ok2 {
			t.Fatalf("%s: header not found", tc.name)
		}
		left, right := float32(headerPad), float32(w-headerPad)
		if tc.bar.Left > 0 {
			left = tc.bar.Left + headerGap
		}
		if tc.bar.Right > 0 {
			right = w - tc.bar.Right - headerGap
		}
		if first.X < left || last.X+last.W > right {
			t.Errorf("%s: header content %v..%v outside %v..%v", tc.name, first.X, last.X+last.W, left, right)
		}
		for _, b := range []ui.Rect{first, last} {
			if mid := b.Y + b.H/2; mid < headerHeight/2-1 || mid > headerHeight/2+1 {
				t.Errorf("%s: header element centered at %v, header center is %d", tc.name, mid, headerHeight/2)
			}
		}
	}
}
