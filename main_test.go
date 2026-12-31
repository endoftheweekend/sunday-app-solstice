package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNormalizeBasePathAndURL(t *testing.T) {
	cases := []struct {
		base, target, want string
	}{
		{"", "/api/status", "/api/status"},
		{"/", "api/status", "/api/status"},
		{"/apps/solstice/", "/healthz", "/apps/solstice/healthz"},
		{"apps/solstice", "calendar", "/apps/solstice/calendar"},
	}
	for _, tc := range cases {
		if got := URL(tc.base, tc.target); got != tc.want {
			t.Errorf("URL(%q, %q) = %q, want %q", tc.base, tc.target, got, tc.want)
		}
	}
	if got := NormalizeBasePath("/apps/solstice/"); got != "/apps/solstice" {
		t.Errorf("NormalizeBasePath strip = %q", got)
	}
	if got := NormalizeBasePath("/"); got != "" {
		t.Errorf("NormalizeBasePath root = %q, want empty", got)
	}
}

func TestSunForEquatorIsTwelveHours(t *testing.T) {
	for _, tc := range []struct {
		name string
		date time.Time
	}{
		{"march", time.Date(2026, time.March, 20, 0, 0, 0, 0, time.Local)},
		{"june", time.Date(2026, time.June, 21, 0, 0, 0, 0, time.Local)},
		{"december", time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local)},
	} {
		info := sunFor(tc.date, 0)
		if diff := info.DayLengthH - 12; diff > 0.05 || diff < -0.05 {
			t.Errorf("%s: equator day length = %.3fh, want ~12h", tc.name, info.DayLengthH)
		}
		if info.PolarDay || info.PolarNight {
			t.Errorf("%s: equator must never be polar", tc.name)
		}
		if info.SunriseMin >= info.SunsetMin {
			t.Errorf("%s: sunrise %d must precede sunset %d", tc.name, info.SunriseMin, info.SunsetMin)
		}
	}
}

func TestSunForPolarDayAndNight(t *testing.T) {
	summer := sunFor(time.Date(2026, time.June, 21, 0, 0, 0, 0, time.Local), 89.9)
	if !summer.PolarDay {
		t.Errorf("89.9N in June should be midnight sun, got day length %.2fh", summer.DayLengthH)
	}
	if summer.DayLengthH != 24 {
		t.Errorf("polar day length = %.2f, want 24", summer.DayLengthH)
	}
	if summer.SunriseMin != 0 || summer.SunsetMin != 1440 {
		t.Errorf("polar day window = %d..%d, want 0..1440", summer.SunriseMin, summer.SunsetMin)
	}

	winter := sunFor(time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local), 89.9)
	if !winter.PolarNight {
		t.Errorf("89.9N in December should be polar night, got %.2fh", winter.DayLengthH)
	}
	if winter.DayLengthH != 0 {
		t.Errorf("polar night length = %.2f, want 0", winter.DayLengthH)
	}
}

func TestDaylightSwingMidLatitude(t *testing.T) {
	const lat = 51.5
	jun := sunFor(time.Date(2026, time.June, 21, 0, 0, 0, 0, time.Local), lat)
	dec := sunFor(time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local), lat)

	if jun.DayLengthH < 16 {
		t.Errorf("51.5N June day length = %.2fh, want > 16h", jun.DayLengthH)
	}
	if dec.DayLengthH > 8 {
		t.Errorf("51.5N December day length = %.2fh, want < 8h", dec.DayLengthH)
	}
	if jun.DaylightFrac <= dec.DaylightFrac {
		t.Errorf("June must be brighter than December")
	}
	if jun.MaxElevDeg <= dec.MaxElevDeg {
		t.Errorf("June sun should peak higher: %.1f vs %.1f", jun.MaxElevDeg, dec.MaxElevDeg)
	}
	if got := heatClass(jun.DaylightFrac); got == heatClass(dec.DaylightFrac) {
		t.Errorf("heat buckets must differ between solstices, both %s", got)
	}
}

func TestHeatClassRamp(t *testing.T) {
	cases := []struct {
		frac float64
		want string
	}{
		{-1, "h0"},
		{0, "h0"},
		{1, "h8"},
		{2, "h8"},
	}
	for _, tc := range cases {
		if got := heatClass(tc.frac); got != tc.want {
			t.Errorf("heatClass(%v) = %q, want %q", tc.frac, got, tc.want)
		}
	}
	prev := -1
	for i := 0; i <= 10; i++ {
		idx := level(float64(i)/10, 9)
		if idx < prev {
			t.Fatalf("level must be monotonic at %d", i)
		}
		prev = idx
	}
}

func TestBuildArcPlacesSun(t *testing.T) {
	info := sunFor(time.Date(2026, time.March, 20, 0, 0, 0, 0, time.Local), 0)
	arc := buildArc(info, false, time.Now())
	if !arc.ShowSun {
		t.Errorf("a mid-month day should show the sun")
	}
	if arc.SunY >= arc.HorizonY {
		t.Errorf("sun should sit above the horizon: y=%f horizon=%f", arc.SunY, arc.HorizonY)
	}
	// Half-day placement puts the sun at the apex of the dome.
	if diff := arc.SunX - arcCX; diff > 1 || diff < -1 {
		t.Errorf("sun x = %.1f, want ~%.1f at mid-arc", arc.SunX, arcCX)
	}
	if !strings.HasPrefix(arc.DomePath, "M ") {
		t.Errorf("dome path malformed: %q", arc.DomePath)
	}

	night := sunFor(time.Date(2026, time.December, 21, 0, 0, 0, 0, time.Local), 89.9)
	if anim := buildArc(night, true, time.Now()); anim.ShowSun {
		t.Errorf("polar night must not render a sun")
	}
}

func TestEventStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	store := NewEventStore(dir)

	if store.Count() != 0 {
		t.Fatalf("fresh store should be empty")
	}

	ev, err := store.Add(Event{Date: "2026-06-21", Time: "06:43", Title: "Solstice swim"})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if ev.ID == "" || ev.CreatedAt == "" {
		t.Fatalf("add should assign id and created_at: %+v", ev)
	}

	all, err := store.All()
	if err != nil {
		t.Fatalf("all: %v", err)
	}
	if len(all) != 1 || all[0].Title != "Solstice swim" {
		t.Fatalf("unexpected events: %+v", all)
	}

	if err := store.Toggle(ev.ID); err != nil {
		t.Fatalf("toggle: %v", err)
	}
	all, _ = store.All()
	if !all[0].Done {
		t.Errorf("toggle should mark done")
	}
	if err := store.Toggle(ev.ID); err != nil {
		t.Fatalf("toggle back: %v", err)
	}
	all, _ = store.All()
	if all[0].Done {
		t.Errorf("second toggle should unmark done")
	}

	if err := store.Delete(ev.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if store.Count() != 0 {
		t.Errorf("store should be empty after delete")
	}
	if err := store.Delete("nope"); err == nil {
		t.Errorf("deleting an unknown id should error")
	}
	if err := store.Toggle("nope"); err == nil {
		t.Errorf("toggling an unknown id should error")
	}

	// State must survive a fresh store pointed at the same directory.
	if _, err := store.Add(Event{Date: "2026-12-21", Title: "Long night"}); err != nil {
		t.Fatalf("add 2: %v", err)
	}
	reopened := NewEventStore(dir)
	all, err = reopened.All()
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(all) != 1 || all[0].Title != "Long night" {
		t.Errorf("persistence broken: %+v", all)
	}
}

func newTestServer(t *testing.T, basePath string) (*http.ServeMux, string) {
	t.Helper()
	dir := t.TempDir()
	mux := NewMux(Config{
		Addr:       ":0",
		BasePath:   basePath,
		StorageDir: dir,
		AppName:    "solstice",
	})
	return mux, dir
}

func TestHealthzAndStatus(t *testing.T) {
	mux, _ := newTestServer(t, "/apps/solstice")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", rec.Code)
	}
	var health map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("healthz json: %v", err)
	}
	if health["ok"] != true || health["app"] != "solstice" {
		t.Errorf("unexpected health payload: %v", health)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d", rec.Code)
	}
	var status map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("status json: %v", err)
	}
	if status["base_path"] != "/apps/solstice" {
		t.Errorf("status base_path = %v", status["base_path"])
	}
}

func TestMonthJSON(t *testing.T) {
	mux, _ := newTestServer(t, "")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/month?y=2026&m=6&lat=51.5", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("month json code = %d", rec.Code)
	}
	var payload bgMonthJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("month json: %v", err)
	}
	if len(payload.Days) != 30 {
		t.Fatalf("June should have 30 days, got %d", len(payload.Days))
	}
	if payload.Days[0].Date != "2026-06-01" {
		t.Errorf("first day = %q", payload.Days[0].Date)
	}
	if payload.Days[20].DayLengthH < 16 {
		t.Errorf("21 June at 51.5N should be long: %.2f", payload.Days[20].DayLengthH)
	}
}

func TestIndexRendersUnderBasePath(t *testing.T) {
	for _, base := range []string{"", "/apps/solstice"} {
		mux, _ := newTestServer(t, base)

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?y=2026&m=6&lat=40.7&d=2026-06-21", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("base %q: index code = %d", base, rec.Code)
		}
		body := rec.Body.String()

		wantCSS := URL(base, "/app.css")
		if !strings.Contains(body, `href="`+wantCSS+`"`) {
			t.Errorf("base %q: missing stylesheet link %s", base, wantCSS)
		}
		for _, needle := range []string{"Solstice", "June 2026", "2026-06-21", "40.7°N", "Daylight map", "40.7"} {
			if !strings.Contains(body, needle) {
				t.Errorf("base %q: page missing %q", base, needle)
			}
		}
		if strings.Contains(body, "ZgotmplZ") {
			t.Errorf("base %q: template escaped an unsafe value", base)
		}
		// Every app-relative link must carry the base path.
		if base != "" && strings.Contains(body, `href="/?`) {
			t.Errorf("base %q: found unprefixed app link", base)
		}
	}
}

func TestCalendarPartialPushesURL(t *testing.T) {
	mux, _ := newTestServer(t, "/apps/solstice")

	req := httptest.NewRequest(http.MethodGet, "/calendar?y=2026&m=12&lat=-33.9&d=2026-12-21", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("calendar code = %d", rec.Code)
	}
	pushed := rec.Header().Get("HX-Push-Url")
	if !strings.HasPrefix(pushed, "/apps/solstice/?") {
		t.Errorf("HX-Push-Url = %q, want base-prefixed", pushed)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<!doctype html>") {
		t.Errorf("calendar partial must not be a full page")
	}
	if !strings.Contains(body, `id="calendar"`) {
		t.Errorf("calendar partial missing root id")
	}
	if !strings.Contains(body, "Southern") && !strings.Contains(body, "33.9°S") {
		t.Errorf("latitude should be reflected in the panel")
	}
	// The header latitude lives outside #calendar, so without an out-of-band
	// swap it goes stale after every HTMX navigation (chips, month, day, today).
	if !strings.Contains(body, `id="header-lat" hx-swap-oob="true"`) {
		t.Errorf("calendar partial must carry an OOB swap for the header latitude")
	}
}

// TestFullPageSingleHeaderLatID guards the other half of the OOB contract: the
// full page must render the header span exactly once and must not emit an OOB
// element, otherwise HTMX would see a duplicate id.
func TestFullPageSingleHeaderLatID(t *testing.T) {
	mux, _ := newTestServer(t, "/apps/solstice")

	req := httptest.NewRequest(http.MethodGet, "/?y=2026&m=12&lat=-33.9&d=2026-12-21", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("index code = %d", rec.Code)
	}
	body := rec.Body.String()
	if got := strings.Count(body, `id="header-lat"`); got != 1 {
		t.Errorf("full page has %d header-lat ids, want 1", got)
	}
	if strings.Contains(body, "hx-swap-oob") {
		t.Errorf("full page must not contain an OOB swap")
	}
}

func TestEventHTMXFlow(t *testing.T) {
	mux, dir := newTestServer(t, "/apps/solstice")
	store := NewEventStore(dir)

	form := url.Values{}
	form.Set("title", "Solstice swim")
	form.Set("note", "cold water")
	form.Set("date", "2026-06-21")
	form.Set("time", "06:43")
	form.Set("y", "2026")
	form.Set("m", "6")
	form.Set("d", "2026-06-21")
	form.Set("lat", "51.5")

	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("add event code = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Solstice swim") {
		t.Errorf("response should echo the new note")
	}

	all, err := store.All()
	if err != nil || len(all) != 1 {
		t.Fatalf("expected 1 stored event, got %d (err=%v)", len(all), err)
	}
	saved := all[0]
	if saved.Date != "2026-06-21" || saved.Time != "06:43" || saved.Note != "cold water" {
		t.Errorf("unexpected stored event: %+v", saved)
	}

	// Empty titles are rejected without writing.
	bad := url.Values{}
	bad.Set("title", "   ")
	req = httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(bad.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "Give the note a title first") {
		t.Errorf("empty title should surface a validation notice")
	}
	if store.Count() != 1 {
		t.Errorf("invalid submit must not add events")
	}

	// Toggle done.
	q := "?y=2026&m=6&d=2026-06-21&lat=51.5"
	req = httptest.NewRequest(http.MethodPost, "/events/"+saved.ID+"/toggle"+q, nil)
	req.Header.Set("HX-Request", "true")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("toggle code = %d", rec.Code)
	}
	all, _ = store.All()
	if !all[0].Done {
		t.Errorf("event should be done after toggle")
	}

	// Non-HTMX submit should redirect instead of returning a partial.
	req = httptest.NewRequest(http.MethodPost, "/events/"+saved.ID+"/toggle"+q, nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Errorf("plain post code = %d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/apps/solstice/?") {
		t.Errorf("redirect Location = %q, want base-prefixed", loc)
	}

	// Delete.
	req = httptest.NewRequest(http.MethodPost, "/events/"+saved.ID+q, nil)
	req.Header.Set("HX-Request", "true")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete code = %d", rec.Code)
	}
	if store.Count() != 0 {
		t.Errorf("event should be gone after delete")
	}
}

func TestCtxFromSanitizesInput(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/?y=abc&m=99&lat=NaN&d=not-a-date", nil)
	c := ctxFrom(req, time.Date(2026, time.May, 4, 12, 0, 0, 0, time.Local))
	if c.Y != 2026 || c.M != 5 {
		t.Errorf("bad year/month should fall back to now, got %d-%d", c.Y, c.M)
	}
	if c.Lat != defaultLat {
		t.Errorf("NaN latitude should fall back to %v, got %v", defaultLat, c.Lat)
	}
	if c.D != "" {
		t.Errorf("malformed date should be dropped, got %q", c.D)
	}

	req = httptest.NewRequest(http.MethodGet, "/?lat=-999", nil)
	if c := ctxFrom(req, time.Now()); c.Lat != -89.9 {
		t.Errorf("latitude should clamp to -89.9, got %v", c.Lat)
	}
}

func TestBuildMonthGridShape(t *testing.T) {
	now := time.Date(2026, time.June, 15, 9, 0, 0, 0, time.Local)
	ctx := Ctx{Y: 2026, M: 6, D: "2026-06-15", Lat: 51.5}

	mv := buildMonth("", ctx, now, map[string][]Event{
		"2026-06-21": {{ID: "a", Date: "2026-06-21", Title: "Solstice"}},
	})

	if len(mv.Cells)%7 != 0 {
		t.Errorf("grid must hold whole weeks, got %d cells", len(mv.Cells))
	}
	real := 0
	var marked MonthDay
	for _, c := range mv.Cells {
		if c.Blank {
			continue
		}
		real++
		if c.Date == "2026-06-21" {
			marked = c
		}
		if c.Selected && c.Date != "2026-06-15" {
			t.Errorf("only the selected day should be marked, got %s", c.Date)
		}
	}
	if real != 30 {
		t.Errorf("June 2026 should have 30 real cells, got %d", real)
	}
	if marked.EventCount != 1 {
		t.Errorf("21 June should carry 1 event, got %d", marked.EventCount)
	}
	if marked.AllDone {
		t.Errorf("an open event must not read as all-done")
	}
	if !strings.Contains(mv.LongestDay, "21 Jun") {
		t.Errorf("longest day should be the June solstice, got %q", mv.LongestDay)
	}
	// 1 June is 20 days before the solstice, so the month nets out brighter.
	if !strings.Contains(mv.TrendLabel, "grows") {
		t.Errorf("June daylight should grow across the month, got %q", mv.TrendLabel)
	}
	if !strings.Contains(mv.ShortestDay, "1 Jun") {
		t.Errorf("shortest day should be 1 June, got %q", mv.ShortestDay)
	}
}
