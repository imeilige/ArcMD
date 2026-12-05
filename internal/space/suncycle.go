package space

import (
	"math"
	"time"
)

// SunStage is one of the ten key solar sky palettes across a 24-hour day
// ("One day, ten skies"), each defined by a 4-stop 180° top-to-bottom linear
// gradient at 0%, 33%, 67%, and 100%.
type SunStage struct {
	Minute int       // minutes since 00:00 local time
	Code   string    // e.g. "0512"
	Name   string    // Chinese UI label key (translated via i18n.T)
	Stops  [4]string // 0% (FROM), 33% (VIA 1), 67% (VIA 2), 100% (TO)
	Accent string    // representative accent hex for badges and controls
	Dark   bool      // whether upper/mid sky uses light chrome ink
}

// SunStages are the ten chronological solar sky palettes from Dawn (05:12) to
// Blue Hour (20:05).
var SunStages = [10]SunStage{
	{
		Minute: 5*60 + 12,
		Code:   "0512",
		Name:   "破晓",
		Stops:  [4]string{"#1B1F4B", "#4A3B7A", "#C96F8A", "#F6B98A"},
		Accent: "#C96F8A",
		Dark:   true,
	},
	{
		Minute: 6*60 + 4,
		Code:   "0604",
		Name:   "日出",
		Stops:  [4]string{"#3E4C8C", "#9C7AB8", "#F49A7A", "#FFD08A"},
		Accent: "#E88873",
		Dark:   true,
	},
	{
		Minute: 7*60 + 30,
		Code:   "0730",
		Name:   "晨光",
		Stops:  [4]string{"#7FB3E6", "#B9D3EE", "#FBD9B5", "#FFE7C2"},
		Accent: "#4B89C8",
		Dark:   false,
	},
	{
		Minute: 9*60 + 15,
		Code:   "0915",
		Name:   "晴早",
		Stops:  [4]string{"#4FA3E8", "#86C3F2", "#C2E2F8", "#EAF6FD"},
		Accent: "#2C82D4",
		Dark:   false,
	},
	{
		Minute: 12 * 60,
		Code:   "1200",
		Name:   "正午",
		Stops:  [4]string{"#1E7FE0", "#4BA6F2", "#8CCBF8", "#D6EEFD"},
		Accent: "#1E7FE0",
		Dark:   false,
	},
	{
		Minute: 15*60 + 20,
		Code:   "1520",
		Name:   "午后",
		Stops:  [4]string{"#3A8FDB", "#7DB8EC", "#CFE2EE", "#F7E9C9"},
		Accent: "#2B7BC8",
		Dark:   false,
	},
	{
		Minute: 17*60 + 40,
		Code:   "1740",
		Name:   "暮金",
		Stops:  [4]string{"#6C8FC7", "#E9A86B", "#F7C57A", "#FFE2A8"},
		Accent: "#C67635",
		Dark:   false,
	},
	{
		Minute: 18*60 + 35,
		Code:   "1835",
		Name:   "日落",
		Stops:  [4]string{"#3D3B7A", "#C2557A", "#F2784B", "#FFB35C"},
		Accent: "#F2784B",
		Dark:   true,
	},
	{
		Minute: 19*60 + 10,
		Code:   "1910",
		Name:   "黄昏",
		Stops:  [4]string{"#1E2456", "#5B3E7E", "#B45B7E", "#F08C6A"},
		Accent: "#D87786",
		Dark:   true,
	},
	{
		Minute: 20*60 + 5,
		Code:   "2005",
		Name:   "蓝调时刻",
		Stops:  [4]string{"#0B1640", "#1C3373", "#3A5FA8", "#7C8FC8"},
		Accent: "#6E8DE0",
		Dark:   true,
	},
}

// SunSnapshot is the interpolated 4-stop sky gradient at a specific instant.
type SunSnapshot struct {
	StageName string
	Stops     [4]string
	Accent    string
	Darkness  float64 // 0 (light chrome) or 1 (dark chrome)
	Dark      bool
}

// SunAt returns the interpolated 4-stop sky palette for the local clock time at.
// At each of the ten anchor timestamps it returns that stage's exact hex stops;
// between anchors it interpolates smoothly with a cubic smoothstep curve, while
// holding deep Blue Hour calm through late night (20:05–04:20) before warming
// into Dawn (05:12).
func SunAt(at time.Time) SunSnapshot {
	loc := at.Local()
	mins := float64(loc.Hour()*60+loc.Minute()) + float64(loc.Second())/60.0

	first := SunStages[0]               // 05:12 Dawn
	last := SunStages[len(SunStages)-1] // 20:05 Blue Hour
	const preDawnStart = 4*60 + 20      // 04:20 begins warming from Blue Hour -> Dawn

	// Deep night (20:05 .. 24:00 and 00:00 .. 04:20): pure Blue Hour.
	if mins >= float64(last.Minute) || mins <= preDawnStart {
		return exactSunSnapshot(last)
	}
	// Pre-dawn transition (04:20 .. 05:12): Blue Hour -> Dawn.
	if mins < float64(first.Minute) {
		t := (mins - preDawnStart) / (float64(first.Minute) - preDawnStart)
		return blendSunStages(last, first, smooth01(t))
	}

	for i := 0; i < len(SunStages)-1; i++ {
		a, b := SunStages[i], SunStages[i+1]
		if math.Abs(mins-float64(a.Minute)) < 1e-6 {
			return exactSunSnapshot(a)
		}
		if mins < float64(b.Minute) {
			t := (mins - float64(a.Minute)) / float64(b.Minute-a.Minute)
			return blendSunStages(a, b, smooth01(t))
		}
	}
	return exactSunSnapshot(last)
}

// SunPaperDark reports whether open documents should use dark paper under the
// Sun Cycle theme: white paper from 05:12 through 20:05, and dark paper once
// past 20:05 until 05:12 the next morning.
func SunPaperDark(at time.Time) bool {
	loc := at.Local()
	mins := loc.Hour()*60 + loc.Minute()
	return mins > (20*60+5) || mins < (5*60+12)
}

func exactSunSnapshot(s SunStage) SunSnapshot {
	d := 0.0
	if s.Dark {
		d = 1.0
	}
	return SunSnapshot{
		StageName: s.Name,
		Stops:     s.Stops,
		Accent:    s.Accent,
		Darkness:  d,
		Dark:      s.Dark,
	}
}

func blendSunStages(a, b SunStage, u float64) SunSnapshot {
	if u <= 0 {
		return exactSunSnapshot(a)
	}
	if u >= 1 {
		return exactSunSnapshot(b)
	}
	var stops [4]string
	for i := range 4 {
		stops[i] = lerpHex(a.Stops[i], b.Stops[i], u)
	}
	dark := a.Dark
	if a.Dark != b.Dark {
		dark = sunSkyDark(stops)
	}
	darkness := 0.0
	if dark {
		darkness = 1.0
	}
	name := a.Name
	if u >= 0.5 {
		name = b.Name
	}
	return SunSnapshot{
		StageName: name,
		Stops:     stops,
		Accent:    lerpHex(a.Accent, b.Accent, u),
		Darkness:  darkness,
		Dark:      dark,
	}
}

func sunSkyDark(stops [4]string) bool {
	r0, g0, b0 := Components(stops[0])
	r1, g1, b1 := Components(stops[1])
	const t = 0.45 // representative upper sky behind toolbar and upper sidebar (~15% height)
	return sunRelLuminance(r0+(r1-r0)*t, g0+(g1-g0)*t, b0+(b1-b0)*t) < 0.21
}

func sunRelLuminance(r, g, b float64) float64 {
	lin := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func smooth01(t float64) float64 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

func lerpHex(c1, c2 string, t float64) string {
	r1, g1, b1 := Components(c1)
	r2, g2, b2 := Components(c2)
	return HexOf(r1+(r2-r1)*t, g1+(g2-g1)*t, b1+(b2-b1)*t)
}
