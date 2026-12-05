package space

import (
	"math"
	"testing"
	"time"
)

func TestSunCycleExactTenSkies(t *testing.T) {
	want := []struct {
		hour, min int
		stops     [4]string
		dark      bool
	}{
		{5, 12, [4]string{"#1B1F4B", "#4A3B7A", "#C96F8A", "#F6B98A"}, true},
		{6, 4, [4]string{"#3E4C8C", "#9C7AB8", "#F49A7A", "#FFD08A"}, true},
		{7, 30, [4]string{"#7FB3E6", "#B9D3EE", "#FBD9B5", "#FFE7C2"}, false},
		{9, 15, [4]string{"#4FA3E8", "#86C3F2", "#C2E2F8", "#EAF6FD"}, false},
		{12, 0, [4]string{"#1E7FE0", "#4BA6F2", "#8CCBF8", "#D6EEFD"}, false},
		{15, 20, [4]string{"#3A8FDB", "#7DB8EC", "#CFE2EE", "#F7E9C9"}, false},
		{17, 40, [4]string{"#6C8FC7", "#E9A86B", "#F7C57A", "#FFE2A8"}, false},
		{18, 35, [4]string{"#3D3B7A", "#C2557A", "#F2784B", "#FFB35C"}, true},
		{19, 10, [4]string{"#1E2456", "#5B3E7E", "#B45B7E", "#F08C6A"}, true},
		{20, 5, [4]string{"#0B1640", "#1C3373", "#3A5FA8", "#7C8FC8"}, true},
	}

	for _, tc := range want {
		at := time.Date(2026, 12, 3, tc.hour, tc.min, 0, 0, time.Local)
		got := SunAt(at)
		if got.Stops != tc.stops || got.Dark != tc.dark {
			t.Fatalf("%02d:%02d got stops=%v dark=%v, want stops=%v dark=%v",
				tc.hour, tc.min, got.Stops, got.Dark, tc.stops, tc.dark)
		}
	}

	// Deep night holds pure Blue Hour.
	midnight := SunAt(time.Date(2026, 12, 3, 1, 30, 0, 0, time.Local))
	if midnight.Stops != want[len(want)-1].stops || !midnight.Dark {
		t.Fatalf("midnight should hold Blue Hour, got %+v", midnight)
	}

	// Editor paper schedule: white from 05:12 through 20:05, dark after 20:05 until 05:12.
	paperCases := []struct {
		h, m int
		dark bool
	}{
		{5, 11, true},
		{5, 12, false},
		{14, 30, false},
		{18, 35, false},
		{20, 5, false},
		{20, 6, true},
		{23, 59, true},
		{0, 0, true},
	}
	for _, pc := range paperCases {
		got := SunPaperDark(time.Date(2026, 12, 3, pc.h, pc.m, 0, 0, time.Local))
		if got != pc.dark {
			t.Fatalf("SunPaperDark(%02d:%02d) = %v, want %v", pc.h, pc.m, got, pc.dark)
		}
	}
}

func TestSunCycleContinuousAcross24Hours(t *testing.T) {
	var prev SunSnapshot
	for m := 0; m < 24*60; m++ {
		at := time.Date(2026, 12, 3, m/60, m%60, 0, 0, time.Local)
		cur := SunAt(at)
		for i, h := range cur.Stops {
			if !ValidHex(h) {
				t.Fatalf("minute %d stop %d invalid hex: %q", m, i, h)
			}
			if m > 0 {
				r1, g1, b1 := Components(prev.Stops[i])
				r2, g2, b2 := Components(h)
				step := max(math.Abs(r2-r1), max(math.Abs(g2-g1), math.Abs(b2-b1))) * 255
				if step > 12 {
					t.Fatalf("abrupt jump at %02d:%02d stop %d: %s -> %s (%.1f/255)",
						m/60, m%60, i, prev.Stops[i], h, step)
				}
			}
		}
		prev = cur
	}
}

func TestSunCycleBinaryDarkAcross24Hours(t *testing.T) {
	flips := 0
	var prevDark bool
	for m := 0; m < 24*60; m++ {
		at := time.Date(2026, 12, 3, m/60, m%60, 0, 0, time.Local)
		cur := SunAt(at)
		wantDarkness := 0.0
		if cur.Dark {
			wantDarkness = 1.0
		}
		if cur.Darkness != wantDarkness {
			t.Fatalf("%02d:%02d Darkness = %v, want %v (Dark=%v)", m/60, m%60, cur.Darkness, wantDarkness, cur.Dark)
		}
		if m > 0 && cur.Dark != prevDark {
			flips++
		}
		prevDark = cur.Dark
	}
	if flips > 2 {
		t.Fatalf("expected at most 2 Dark transitions per day (sunrise/sunset), got %d", flips)
	}
	if got := SunAt(time.Date(2026, 12, 3, 6, 40, 0, 0, time.Local)); got.Dark {
		t.Fatalf("expected 06:40 to use light chrome ink, got Dark=true")
	}
	if got := SunAt(time.Date(2026, 12, 3, 18, 7, 0, 0, time.Local)); !got.Dark {
		t.Fatalf("expected 18:07 to use dark chrome light ink, got Dark=false")
	}
}
