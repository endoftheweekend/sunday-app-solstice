package main

import (
	"fmt"
	"math"
	"time"
)

// SunInfo holds the daylight geometry for a single civil date at a latitude.
// Values are approximations: they use the standard declination and
// equation-of-time series and ignore DST and longitude-within-timezone offset.
type SunInfo struct {
	DayOfYear    int
	Declination  float64
	DayLengthH   float64
	DaylightFrac float64
	SunriseMin   int
	SunsetMin    int
	NoonMin      int
	MaxElevDeg   float64
	PolarDay     bool
	PolarNight   bool
}

// declinationDeg is the Sun's declination in degrees for day-of-year n.
func declinationDeg(n int) float64 {
	return -23.44 * math.Cos(2*math.Pi/365.0*(float64(n)+10))
}

// equationOfTimeMin approximates the equation of time in minutes.
func equationOfTimeMin(n int) float64 {
	b := 2 * math.Pi / 365.0 * float64(n-81)
	return 9.87*math.Sin(2*b) - 7.53*math.Cos(b) - 1.5*math.Sin(b)
}

// sunFor computes daylight data for the given date and latitude (degrees).
func sunFor(date time.Time, latDeg float64) SunInfo {
	if latDeg > 89.9 {
		latDeg = 89.9
	}
	if latDeg < -89.9 {
		latDeg = -89.9
	}

	n := date.YearDay()
	decl := declinationDeg(n)
	info := SunInfo{DayOfYear: n, Declination: decl}

	noon := 720 - equationOfTimeMin(n)
	info.NoonMin = clampInt(int(math.Round(noon)), 0, 1440)

	latR := latDeg * math.Pi / 180
	declR := decl * math.Pi / 180
	cosH := -math.Tan(latR) * math.Tan(declR)

	switch {
	case cosH <= -1:
		info.PolarDay = true
		info.DayLengthH = 24
	case cosH >= 1:
		info.PolarNight = true
		info.DayLengthH = 0
	default:
		h := math.Acos(cosH)
		info.DayLengthH = 2 * h * 180 / math.Pi / 15
	}
	info.DaylightFrac = info.DayLengthH / 24

	// half-day in minutes == hours/2 * 60
	half := info.DayLengthH * 30
	switch {
	case info.PolarDay:
		info.SunriseMin, info.SunsetMin = 0, 1440
	case info.PolarNight:
		info.SunriseMin, info.SunsetMin = 720, 720
	default:
		info.SunriseMin = clampInt(int(math.Round(noon-half)), 0, 1440)
		info.SunsetMin = clampInt(int(math.Round(noon+half)), 0, 1440)
	}

	info.MaxElevDeg = 90 - math.Abs(latDeg-decl)
	if info.MaxElevDeg < 0 {
		info.MaxElevDeg = 0
	}
	return info
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// clockLabel renders minutes-from-midnight as a 24h HH:MM string.
func clockLabel(min int) string {
	min = clampInt(min, 0, 1440)
	if min == 1440 {
		return "24:00"
	}
	return fmt.Sprintf("%02d:%02d", min/60, min%60)
}

// durationLabel renders a day length such as "14h 51m".
func durationLabel(hours float64) string {
	total := int(math.Round(hours * 60))
	h := total / 60
	m := total % 60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %02dm", h, m)
}

// latLabel renders a latitude such as "40.0°N".
func latLabel(lat float64) string {
	hemi := "N"
	if lat < 0 {
		hemi = "S"
	}
	return fmt.Sprintf("%.1f°%s", math.Abs(lat), hemi)
}

// level buckets a 0..1 value into one of n discrete classes.
func level(v float64, n int) int {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	l := int(math.Round(v * float64(n-1)))
	return clampInt(l, 0, n-1)
}

// ArcPath is the SVG geometry for the sunrise-to-sunset dome.
type ArcPath struct {
	HorizonY float64
	DomePath string
	SunX     float64
	SunY     float64
	ShowSun  bool
}

const (
	arcW        = 320.0
	arcHorizonY = 122.0
	arcCX       = 160.0
	arcR        = 108.0
)

// buildArc draws the daylight semicircle and places the sun along it.
// When the date is today the sun sits at the current solar position.
func buildArc(info SunInfo, isToday bool, now time.Time) ArcPath {
	arc := ArcPath{
		HorizonY: arcHorizonY,
		DomePath: fmt.Sprintf("M %.1f %.1f A %.1f %.1f 0 0 1 %.1f %.1f",
			arcCX-arcR, arcHorizonY, arcR, arcR, arcCX+arcR, arcHorizonY),
	}

	t := 0.5
	if info.PolarNight {
		t = 0.5
		arc.ShowSun = false
	} else if isToday {
		nowMin := float64(now.Hour()*60 + now.Minute())
		span := float64(info.SunsetMin - info.SunriseMin)
		if span > 1 {
			t = (nowMin - float64(info.SunriseMin)) / span
			arc.ShowSun = t >= 0 && t <= 1
		} else {
			arc.ShowSun = true
		}
	} else {
		arc.ShowSun = true
	}
	t = clampFloat(t, 0, 1)

	theta := math.Pi * (1 - t)
	arc.SunX = arcCX + arcR*math.Cos(theta)
	arc.SunY = arcHorizonY - arcR*math.Sin(theta)
	return arc
}
