package main

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

const dateLayout = "2006-01-02"

var monthNames = []string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

var weekdayLong = []string{
	"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday",
}

// ---------------------------------------------------------------------------
// View context & links
// ---------------------------------------------------------------------------

// Ctx is the view state that has to survive HTMX round-trips.
type Ctx struct {
	Y   int
	M   int
	D   string
	Lat float64
}

// Query renders the context as a query string.
func (c Ctx) Query() string {
	q := "y=" + strconv.Itoa(c.Y) + "&m=" + strconv.Itoa(c.M) +
		"&lat=" + strconv.FormatFloat(c.Lat, 'f', 1, 64)
	if c.D != "" {
		q += "&d=" + c.D
	}
	return q
}

// Link carries a full-page href (works without JS) plus the HTMX partial URL.
type Link struct {
	Href  string
	HxGet string
}

func mkLink(base string, c Ctx) Link {
	q := c.Query()
	return Link{Href: URL(base, "/?") + q, HxGet: URL(base, "/calendar") + "?" + q}
}

// ---------------------------------------------------------------------------
// View models
// ---------------------------------------------------------------------------

// MonthDay is one tile in the daylight-painted month grid.
type MonthDay struct {
	Date       string
	Day        int
	Blank      bool
	Today      bool
	Selected   bool
	HeatClass  string
	BarPct     int
	DayLength  string
	Label      string
	Short      string
	EventCount int
	AllDone    bool
	Link       Link
}

// MonthView is the month grid plus its seasonal insight strip.
type MonthView struct {
	Year        int
	Month       int
	Label       string
	IsCurrent   bool
	Prev        Link
	Next        Link
	Weekdays    []string
	Cells       []MonthDay
	LongestDay  string
	ShortestDay string
	TrendLabel  string
}

// Stat is one label/value pair in the day panel.
type Stat struct {
	Label string
	Value string
}

// EventItem is an Event plus the URLs needed to mutate it.
type EventItem struct {
	Event
	ToggleURL string
	DeleteURL string
}

// DayView is the sunrise-arc detail panel for the selected date.
type DayView struct {
	Date       string
	Short      string
	Label      string
	Weekday    string
	IsToday    bool
	Info       SunInfo
	Arc        ArcPath
	Stats      []Stat
	Phase      string
	PhaseHint  string
	Events     []EventItem
	PrevDay    Link
	NextDay    Link
	DayLengthS string
}

// Preset is a one-tap latitude chip.
type Preset struct {
	Name string
	Lat  string
	Link Link
}

// MainView is everything rendered inside (or as) the page.
type MainView struct {
	AppName    string
	BasePath   string
	Ctx        Ctx
	LatLabel   string
	LatValue   string
	Month      MonthView
	Day        DayView
	Notice     string
	NoticeKind string
	Presets    []Preset
	Today      Link
	CSSURL     string
	StatusURL  string
	MonthURL   string
	Calendar   string
	EventsURL  string
	EventTotal int
	// OOB is true only when rendering the HTMX partial, so the header
	// latitude gets an out-of-band swap without duplicating the id in the
	// full page render.
	OOB bool
}

var presetLats = []struct {
	Name string
	Lat  float64
}{
	{"Arctic 66.6°", 66.6},
	{"London 51.5°", 51.5},
	{"New York 40.7°", 40.7},
	{"Tokyo 35.7°", 35.7},
	{"Leh 34.2°", 34.2},
	{"New Delhi 28.6°", 28.6},
	{"Ahmedabad 23.0°", 23.0},
	{"Mumbai 19.1°", 19.1},
	{"Bengaluru 13.0°", 13.0},
	{"Kochi 10.0°", 10.0},
	{"Equator 0°", 0},
	{"Sydney -33.9°", -33.9},
}

// ---------------------------------------------------------------------------
// Builders
// ---------------------------------------------------------------------------

// heatClass maps a daylight fraction to one of nine heat buckets so the grid
// is painted from deep night to high summer.
func heatClass(frac float64) string {
	// Stretch the usual 0.38..0.72 mid-latitude range across the full ramp.
	scaled := frac / 0.75
	idx := level(scaled, 9)
	return "h" + strconv.Itoa(idx)
}

func allDone(evs []Event) bool {
	if len(evs) == 0 {
		return false
	}
	for _, ev := range evs {
		if !ev.Done {
			return false
		}
	}
	return true
}

// keepIfInMonth returns dateStr when it falls inside the given month, else "".
func keepIfInMonth(dateStr string, year, month int) string {
	if dateStr == "" {
		return ""
	}
	t, err := time.Parse(dateLayout, dateStr)
	if err != nil {
		return ""
	}
	if t.Year() != year || int(t.Month()) != month {
		return ""
	}
	return dateStr
}

func signedClock(secs int) string {
	sign := "+"
	if secs < 0 {
		sign = "-"
		secs = -secs
	}
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	if h > 0 {
		return fmt.Sprintf("%s%dh %02dm", sign, h, m)
	}
	return fmt.Sprintf("%s%dm %02ds", sign, m, s)
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func buildMonth(base string, c Ctx, now time.Time, byDate map[string][]Event) MonthView {
	loc := now.Location()
	first := time.Date(c.Y, time.Month(c.M), 1, 0, 0, 0, 0, loc)
	daysIn := time.Date(c.Y, time.Month(c.M)+1, 0, 0, 0, 0, 0, loc).Day()
	pad := (int(first.Weekday()) + 6) % 7 // Monday-first weeks
	todayStr := now.Format(dateLayout)
	rows := ((pad + daysIn + 6) / 7) * 7

	mv := MonthView{
		Year:      c.Y,
		Month:     c.M,
		Label:     monthNames[c.M-1] + " " + strconv.Itoa(c.Y),
		IsCurrent: now.Year() == c.Y && int(now.Month()) == c.M,
		Weekdays:  []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
	}

	prevT := time.Date(c.Y, time.Month(c.M)-1, 1, 0, 0, 0, 0, loc)
	nextT := time.Date(c.Y, time.Month(c.M)+1, 1, 0, 0, 0, 0, loc)
	mv.Prev = mkLink(base, Ctx{
		Y: prevT.Year(), M: int(prevT.Month()), Lat: c.Lat,
		D: keepIfInMonth(c.D, prevT.Year(), int(prevT.Month())),
	})
	mv.Next = mkLink(base, Ctx{
		Y: nextT.Year(), M: int(nextT.Month()), Lat: c.Lat,
		D: keepIfInMonth(c.D, nextT.Year(), int(nextT.Month())),
	})

	var longestFrac, shortestFrac float64
	var longestCell, shortestCell MonthDay

	cells := make([]MonthDay, rows)
	for i := 0; i < rows; i++ {
		dayNum := i - pad + 1
		if dayNum < 1 || dayNum > daysIn {
			cells[i] = MonthDay{Blank: true}
			continue
		}
		date := time.Date(c.Y, time.Month(c.M), dayNum, 0, 0, 0, 0, loc)
		ds := date.Format(dateLayout)
		info := sunFor(date, c.Lat)
		evs := byDate[ds]

		md := MonthDay{
			Date:       ds,
			Day:        dayNum,
			Today:      ds == todayStr,
			Selected:   ds == c.D,
			HeatClass:  heatClass(info.DaylightFrac),
			BarPct:     clampInt(int(math.Round(info.DaylightFrac*100)), 0, 100),
			DayLength:  durationLabel(info.DayLengthH),
			Label:      fmt.Sprintf("%s, daylight %s", date.Format("Mon 2 Jan"), durationLabel(info.DayLengthH)),
			Short:      date.Format("2 Jan"),
			EventCount: len(evs),
			AllDone:    allDone(evs),
			Link:       mkLink(base, Ctx{Y: c.Y, M: c.M, D: ds, Lat: c.Lat}),
		}
		cells[i] = md

		if dayNum == 1 || info.DaylightFrac > longestFrac {
			longestFrac = info.DaylightFrac
			longestCell = md
		}
		if dayNum == 1 || info.DaylightFrac < shortestFrac {
			shortestFrac = info.DaylightFrac
			shortestCell = md
		}
	}
	mv.Cells = cells
	mv.LongestDay = fmt.Sprintf("%s · %s", longestCell.Short, longestCell.DayLength)
	mv.ShortestDay = fmt.Sprintf("%s · %s", shortestCell.Short, shortestCell.DayLength)

	last := time.Date(c.Y, time.Month(c.M), daysIn, 0, 0, 0, 0, loc)
	diffMin := (sunFor(last, c.Lat).DayLengthH - sunFor(first, c.Lat).DayLengthH) * 60
	switch {
	case math.Abs(diffMin) < 1:
		mv.TrendLabel = "Daylight holds steady all month"
	case diffMin > 0:
		mv.TrendLabel = "Daylight grows " + durationLabel(diffMin/60) + " across the month"
	default:
		mv.TrendLabel = "Daylight fades " + durationLabel(math.Abs(diffMin)/60) + " across the month"
	}
	return mv
}

func buildDay(base string, c Ctx, now time.Time, byDate map[string][]Event) DayView {
	loc := now.Location()
	todayStr := now.Format(dateLayout)

	selected := c.D
	if selected == "" {
		if now.Year() == c.Y && int(now.Month()) == c.M {
			selected = todayStr
		} else {
			selected = time.Date(c.Y, time.Month(c.M), 1, 0, 0, 0, 0, loc).Format(dateLayout)
		}
	}
	date, err := time.ParseInLocation(dateLayout, selected, loc)
	if err != nil {
		date = time.Date(c.Y, time.Month(c.M), 1, 0, 0, 0, 0, loc)
		selected = date.Format(dateLayout)
	}

	info := sunFor(date, c.Lat)
	isToday := selected == todayStr
	arc := buildArc(info, isToday, now)

	prev := sunFor(date.AddDate(0, 0, -1), c.Lat)
	next := sunFor(date.AddDate(0, 0, 1), c.Lat)
	deltaSecs := int(math.Round((info.DayLengthH - prev.DayLengthH) * 3600))
	nextSecs := int(math.Round((next.DayLengthH - info.DayLengthH) * 3600))

	dv := DayView{
		Date:    selected,
		Short:   date.Format("2 Jan"),
		Label:   date.Format("2 January 2006"),
		Weekday: weekdayLong[(int(date.Weekday())+6)%7],
		IsToday: isToday,
		Info:    info,
		Arc:     arc,
	}

	sunrise, sunset := clockLabel(info.SunriseMin), clockLabel(info.SunsetMin)
	switch {
	case info.PolarDay:
		sunrise, sunset = "never sets", "never sets"
	case info.PolarNight:
		sunrise, sunset = "never rises", "never rises"
	}

	dv.Stats = []Stat{
		{"Daylight", durationLabel(info.DayLengthH)},
		{"Sunrise", sunrise},
		{"Sunset", sunset},
		{"Solar noon", clockLabel(info.NoonMin)},
		{"Peak sun", fmt.Sprintf("%.1f°", info.MaxElevDeg)},
		{"Declination", fmt.Sprintf("%+.1f°", info.Declination)},
		{"Share of 24h", fmt.Sprintf("%d%%", clampInt(int(math.Round(info.DaylightFrac*100)), 0, 100))},
		{"vs yesterday", signedClock(deltaSecs)},
	}

	switch {
	case info.PolarDay:
		dv.Phase = "Midnight sun"
		dv.PhaseHint = "The sun stays above the horizon all day"
	case info.PolarNight:
		dv.Phase = "Polar night"
		dv.PhaseHint = "The sun never clears the horizon"
	case absInt(nextSecs) < 30:
		dv.Phase = "Solstice ridge"
		dv.PhaseHint = "Daylight has turned — the year tips back"
	case nextSecs > 0:
		dv.Phase = "Lengthening"
		dv.PhaseHint = "Tomorrow brings " + signedClock(nextSecs)
	default:
		dv.Phase = "Shortening"
		dv.PhaseHint = "Tomorrow brings " + signedClock(nextSecs)
	}

	ctxFor := func(d time.Time) Ctx {
		return Ctx{Y: d.Year(), M: int(d.Month()), D: d.Format(dateLayout), Lat: c.Lat}
	}
	dv.PrevDay = mkLink(base, ctxFor(date.AddDate(0, 0, -1)))
	dv.NextDay = mkLink(base, ctxFor(date.AddDate(0, 0, 1)))

	itemCtx := Ctx{Y: c.Y, M: c.M, D: selected, Lat: c.Lat}
	q := itemCtx.Query()
	for _, ev := range byDate[selected] {
		dv.Events = append(dv.Events, EventItem{
			Event:     ev,
			ToggleURL: URL(base, "/events/"+ev.ID+"/toggle") + "?" + q,
			DeleteURL: URL(base, "/events/"+ev.ID) + "?" + q,
		})
	}
	return dv
}

// bgMonthJSON is the payload of GET /api/month.
type bgMonthJSON struct {
	Year     int            `json:"year"`
	Month    int            `json:"month"`
	Latitude float64        `json:"latitude"`
	Days     []bgDayJSON    `json:"days"`
	Events   map[string]int `json:"events"`
}

type bgDayJSON struct {
	Date        string  `json:"date"`
	DayLengthH  float64 `json:"day_length_h"`
	DaylightPct int     `json:"daylight_pct"`
	Sunrise     string  `json:"sunrise"`
	Sunset      string  `json:"sunset"`
	Noon        string  `json:"solar_noon"`
	PolarDay    bool    `json:"polar_day"`
	PolarNight  bool    `json:"polar_night"`
}

func buildMonthJSON(c Ctx, now time.Time, byDate map[string][]Event) bgMonthJSON {
	loc := now.Location()
	daysIn := time.Date(c.Y, time.Month(c.M)+1, 0, 0, 0, 0, 0, loc).Day()
	out := bgMonthJSON{
		Year:     c.Y,
		Month:    c.M,
		Latitude: c.Lat,
		Days:     make([]bgDayJSON, 0, daysIn),
		Events:   map[string]int{},
	}
	for d := 1; d <= daysIn; d++ {
		date := time.Date(c.Y, time.Month(c.M), d, 0, 0, 0, 0, loc)
		ds := date.Format(dateLayout)
		info := sunFor(date, c.Lat)
		out.Days = append(out.Days, bgDayJSON{
			Date:        ds,
			DayLengthH:  math.Round(info.DayLengthH*100) / 100,
			DaylightPct: clampInt(int(math.Round(info.DaylightFrac*100)), 0, 100),
			Sunrise:     clockLabel(info.SunriseMin),
			Sunset:      clockLabel(info.SunsetMin),
			Noon:        clockLabel(info.NoonMin),
			PolarDay:    info.PolarDay,
			PolarNight:  info.PolarNight,
		})
		if n := len(byDate[ds]); n > 0 {
			out.Events[ds] = n
		}
	}
	return out
}
