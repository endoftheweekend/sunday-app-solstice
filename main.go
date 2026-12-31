package main

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	displayName = "Solstice"
	defaultLat  = 51.5
)

type Config struct {
	Addr       string
	BasePath   string
	StorageDir string
	AppName    string
}

func NormalizeBasePath(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" || trimmed == "/" {
		return ""
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "/" + trimmed
	}
	return trimmed
}

// URL prefixes an app-relative path with BASE_PATH for strip-prefix Nginx routing.
func URL(basePath, target string) string {
	base := NormalizeBasePath(basePath)
	clean := target
	if !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	return base + clean
}

// ---------------------------------------------------------------------------
// Templates
// ---------------------------------------------------------------------------

const pageTemplate = `{{define "page"}}<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
  <title>{{.AppName}} · daylight calendar</title>
  <script>
    (function () {
      var stored = null;
      try { stored = localStorage.getItem("theme"); } catch (e) {}
      var theme = (stored === "light" || stored === "dark") ? stored
        : (window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark");
      document.documentElement.setAttribute("data-theme", theme);
    })();
  </script>
  <!-- Canonical Horizon Sun favicon — verbatim from kernel/ui/layout.ts
       (FAVICON_DATA_URI, docs/kernel-ui.md §3). Do not hand-roll per-app. -->
  <link rel="icon" href="data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%20viewBox%3D%220%200%2032%2032%22%3E%3Cdefs%3E%3ClinearGradient%20id%3D%22g%22%20x1%3D%224%22%20y1%3D%226%22%20x2%3D%2228%22%20y2%3D%2224%22%20gradientUnits%3D%22userSpaceOnUse%22%3E%3Cstop%20stop-color%3D%22%23e6b873%22%2F%3E%3Cstop%20offset%3D%22.55%22%20stop-color%3D%22%23d97757%22%2F%3E%3Cstop%20offset%3D%221%22%20stop-color%3D%22%239c82c9%22%2F%3E%3C%2FlinearGradient%3E%3C%2Fdefs%3E%3Crect%20width%3D%2232%22%20height%3D%2232%22%20rx%3D%229%22%20fill%3D%22%230e0f12%22%2F%3E%3Cpath%20d%3D%22M6.5%2019.5a9.5%209.5%200%200%201%2019%200Z%22%20fill%3D%22url(%23g)%22%2F%3E%3Crect%20x%3D%224%22%20y%3D%2221.5%22%20width%3D%2224%22%20height%3D%222.6%22%20rx%3D%221.3%22%20fill%3D%22%23e5e7eb%22%2F%3E%3C%2Fsvg%3E">
  <link rel="stylesheet" href="{{.CSSURL}}">
  <script src="https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"></script>
  <script src="https://unpkg.com/htmx.org@2.0.4" defer></script>
  <script src="https://unpkg.com/alpinejs@3.14.8/dist/cdn.min.js" defer></script>
</head>
<body class="min-h-[100dvh] ambient-bg">
  <header class="sticky top-0 z-30 border-b border-[var(--border)] bg-[var(--bg-translucent)] backdrop-blur-md">
    <div class="mx-auto flex h-14 max-w-6xl items-center gap-2 px-3 sm:px-5">
      <a href="{{.MonthURL}}"
         class="inline-flex shrink-0 items-center gap-2 rounded-lg px-1 py-1 text-[var(--text)] no-underline transition hover:opacity-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
        <!-- Canonical Horizon Sun mark — verbatim from kernel/ui/layout.ts
             (brandSpark(22, "tb-spark"), docs/kernel-ui.md §3). -->
        <svg width="22" height="22" viewBox="0 0 32 32" fill="none" aria-hidden="true" class="shrink-0">
          <defs>
            <linearGradient id="tb-spark" x1="4" y1="6" x2="28" y2="24" gradientUnits="userSpaceOnUse">
              <stop stop-color="#e6b873"/><stop offset="0.55" stop-color="#d97757"/><stop offset="1" stop-color="#9c82c9"/>
            </linearGradient>
          </defs>
          <path d="M6.5 19.5a9.5 9.5 0 0 1 19 0Z" fill="url(#tb-spark)"/>
          <rect x="4" y="21.5" width="24" height="2.4" rx="1.2" fill="currentColor" fill-opacity="0.9"/>
          <rect x="8.5" y="25.8" width="15" height="2" rx="1" fill="currentColor" fill-opacity="0.45"/>
        </svg>
        <span class="text-[15px] font-semibold tracking-tight">{{.AppName}}</span>
      </a>
      <span id="header-lat" class="hidden truncate text-[11px] text-[var(--muted)] sm:inline">daylight calendar · {{.LatLabel}}</span>
      <div class="ml-auto flex shrink-0 items-center gap-2">
        <span class="hidden rounded-full border border-[var(--border)] px-2 py-1 text-[11px] text-[var(--muted)] sm:inline">{{.EventTotal}} notes</span>
        <!-- Canonical theme toggle — verbatim from kernel/ui/layout.ts
             (themeToggle(), docs/kernel-ui.md §4.4). The theme-icon-* class
             names are the CSS hooks; do not rename them per-app. -->
        <button type="button" data-theme-toggle aria-pressed="true" aria-label="Switch to light theme"
          class="theme-toggle inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-[var(--border)] bg-[var(--surface)] text-[var(--text)] transition hover:bg-[var(--surface-hover)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
          <svg class="theme-icon theme-icon-sun" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/></svg>
          <svg class="theme-icon theme-icon-moon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
        </button>
      </div>
    </div>
  </header>
  <main class="mx-auto max-w-6xl px-3 pb-[max(1.5rem,env(safe-area-inset-bottom))] pt-4 sm:px-6 sm:pt-6">
    {{template "calendar" .}}
  </main>
  <script>
    window.SOLSTICE_BASE = "{{.BasePath}}";
    (function () {
      var root = document.documentElement;
      /* Polarity matches the kernel: aria-pressed reflects "dark is active". */
      function sync(btn) {
        var dark = root.getAttribute("data-theme") === "dark";
        btn.setAttribute("aria-pressed", dark ? "true" : "false");
        btn.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
      }
      document.addEventListener("click", function (ev) {
        var btn = ev.target && ev.target.closest ? ev.target.closest("[data-theme-toggle]") : null;
        if (!btn) { return; }
        var next = root.getAttribute("data-theme") === "light" ? "dark" : "light";
        root.setAttribute("data-theme", next);
        try { localStorage.setItem("theme", next); } catch (e) {}
        sync(btn);
        window.dispatchEvent(new CustomEvent("sunday:theme-changed", { detail: { theme: next } }));
      });
      var first = document.querySelector("[data-theme-toggle]");
      if (first) { sync(first); }
    })();
  </script>
</body>
</html>{{end}}`

const calendarTemplate = `{{define "calendar"}}
<div id="calendar" class="space-y-4">
  {{if .Notice}}
  <div role="status" aria-live="polite" class="rounded-2xl border px-4 py-3 text-sm {{.NoticeKind}}">{{.Notice}}</div>
  {{end}}

  <section class="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-3 sm:p-4">
    <div class="flex flex-wrap items-center gap-2">
      <div class="flex items-center gap-1">
        <a href="{{.Month.Prev.Href}}" hx-get="{{.Month.Prev.HxGet}}" hx-target="#calendar" hx-swap="outerHTML"
           aria-label="Previous month"
           class="flex h-9 w-9 items-center justify-center rounded-full border border-[var(--border)] text-lg leading-none text-[var(--muted)] transition hover:bg-[var(--surface-hover)] hover:text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">&#8249;</a>
        <a href="{{.Month.Next.Href}}" hx-get="{{.Month.Next.HxGet}}" hx-target="#calendar" hx-swap="outerHTML"
           aria-label="Next month"
           class="flex h-9 w-9 items-center justify-center rounded-full border border-[var(--border)] text-lg leading-none text-[var(--muted)] transition hover:bg-[var(--surface-hover)] hover:text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">&#8250;</a>
      </div>
      <h2 class="gradient-text text-lg font-semibold tracking-tight sm:text-xl">{{.Month.Label}}</h2>
      {{if .Month.IsCurrent}}<span class="rounded-full bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-medium text-[var(--accent)]">this month</span>{{end}}
      <a href="{{.Today.Href}}" hx-get="{{.Today.HxGet}}" hx-target="#calendar" hx-swap="outerHTML"
         class="ml-auto inline-flex h-9 items-center rounded-full border border-[var(--border)] px-3 text-xs font-medium text-[var(--muted)] transition hover:bg-[var(--surface-hover)] hover:text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">Today</a>
    </div>
    <div class="mt-3 flex flex-wrap items-center gap-2 border-t border-[var(--border)] pt-3">
      <span class="text-[10px] uppercase tracking-wide text-[var(--muted)]">Latitude</span>
      <span class="rounded-full bg-[var(--surface-2)] px-2 py-0.5 text-[11px] font-medium text-[var(--text)]" data-lat-label>{{.LatLabel}}</span>
      {{range .Presets}}
      <a href="{{.Link.Href}}" hx-get="{{.Link.HxGet}}" hx-target="#calendar" hx-swap="outerHTML"
         class="inline-flex h-9 items-center rounded-full border px-3 text-[11px] transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)] {{if eq .Lat $.LatValue}}border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--accent)]{{else}}border-[var(--border)] text-[var(--muted)] hover:bg-[var(--surface-hover)] hover:text-[var(--text)]{{end}}">{{.Name}}</a>
      {{end}}
      <form action="{{.MonthURL}}" method="get" hx-get="{{.Calendar}}" hx-target="#calendar" hx-swap="outerHTML" class="flex items-center gap-1">
        <input type="hidden" name="y" value="{{.Month.Year}}">
        <input type="hidden" name="m" value="{{.Month.Month}}">
        <input type="hidden" name="d" value="{{.Day.Date}}">
        <input name="lat" type="number" step="0.1" min="-89.9" max="89.9" value="{{.LatValue}}" aria-label="Latitude in degrees"
               class="h-9 w-20 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-2 text-[11px] text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
        <button type="submit" class="h-9 rounded-full border border-[var(--border)] px-3 text-[11px] text-[var(--muted)] transition hover:bg-[var(--surface-hover)] hover:text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">Set</button>
      </form>
    </div>
  </section>

  <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_22rem]">
    <section class="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-3 sm:p-4">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
        <h3 class="text-[10px] font-medium uppercase tracking-wide text-[var(--muted)]">Daylight map</h3>
        <div class="flex items-center gap-1.5 text-[10px] text-[var(--muted)]">
          <span>short</span>
          <span class="h-2 w-16 rounded-full" style="background-image: linear-gradient(90deg, var(--surface-2), var(--amber));"></span>
          <span>long</span>
        </div>
      </div>
      <div class="grid grid-cols-7 gap-1 text-center text-[10px] font-medium uppercase tracking-wide text-[var(--muted)] sm:gap-1.5">
        {{range .Month.Weekdays}}<div class="py-1">{{.}}</div>{{end}}
      </div>
      <div class="mt-1 grid grid-cols-7 gap-1 sm:gap-1.5">
        {{range .Month.Cells}}
        {{if .Blank}}
        <div class="min-h-[62px] rounded-xl sm:min-h-[68px]"></div>
        {{else}}
        <a href="{{.Link.Href}}" hx-get="{{.Link.HxGet}}" hx-target="#calendar" hx-swap="outerHTML" title="{{.Label}}" aria-label="{{.Label}}"
           class="flex min-h-[62px] flex-col justify-between rounded-xl border p-1.5 transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)] sm:min-h-[68px] sm:p-2 {{.HeatClass}} {{if .Selected}}border-[var(--accent)] ring-2 ring-[var(--accent)]{{else if .Today}}border-[var(--accent)]{{else}}border-[var(--border)] hover:border-[var(--border-strong)]{{end}}">
          <span class="flex items-start justify-between gap-1">
            <span class="text-sm font-semibold leading-none">{{.Day}}</span>
            {{if .Today}}<span class="rounded-full bg-[var(--accent)] px-1 text-[9px] font-bold uppercase leading-4 text-white">now</span>{{end}}
          </span>
          <span class="flex flex-col gap-1">
            <span class="block h-1 w-full overflow-hidden rounded-full bg-[var(--border-strong)]">
              <span class="block h-full rounded-full bg-[var(--amber)]" style="width:{{.BarPct}}%"></span>
            </span>
            <span class="flex items-center justify-between gap-1 text-[10px] leading-none opacity-75">
              <span class="truncate">{{.DayLength}}</span>
              {{if .EventCount}}<span class="shrink-0 font-semibold">{{.EventCount}}</span>{{end}}
            </span>
          </span>
        </a>
        {{end}}
        {{end}}
      </div>
      <div class="mt-3 grid grid-cols-1 gap-2 text-[11px] text-[var(--muted)] sm:grid-cols-3">
        <p class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2">
          <span class="block text-[10px] uppercase tracking-wide">Longest day</span>{{.Month.LongestDay}}
        </p>
        <p class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2">
          <span class="block text-[10px] uppercase tracking-wide">Shortest day</span>{{.Month.ShortestDay}}
        </p>
        <p class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2">
          <span class="block text-[10px] uppercase tracking-wide">Arc of the month</span>{{.Month.TrendLabel}}
        </p>
      </div>
    </section>

    <section class="rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-3 sm:p-4">
      <div class="flex items-start justify-between gap-2">
        <div class="min-w-0">
          <p class="text-[10px] uppercase tracking-wide text-[var(--muted)]">{{.Day.Weekday}}{{if .Day.IsToday}} · today{{end}}</p>
          <h3 class="truncate text-lg font-semibold tracking-tight">{{.Day.Label}}</h3>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <a href="{{.Day.PrevDay.Href}}" hx-get="{{.Day.PrevDay.HxGet}}" hx-target="#calendar" hx-swap="outerHTML" aria-label="Previous day"
             class="flex h-9 w-9 items-center justify-center rounded-full border border-[var(--border)] text-lg leading-none text-[var(--muted)] transition hover:bg-[var(--surface-hover)] hover:text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">&#8249;</a>
          <a href="{{.Day.NextDay.Href}}" hx-get="{{.Day.NextDay.HxGet}}" hx-target="#calendar" hx-swap="outerHTML" aria-label="Next day"
             class="flex h-9 w-9 items-center justify-center rounded-full border border-[var(--border)] text-lg leading-none text-[var(--muted)] transition hover:bg-[var(--surface-hover)] hover:text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">&#8250;</a>
        </div>
      </div>

      <div class="mt-3 overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface-2)]">
        <svg viewBox="0 0 320 160" class="h-auto w-full" role="img" aria-label="Sun arc for {{.Day.Label}}">
          <defs>
            <linearGradient id="solstice-dome" x1="0" y1="0" x2="1" y2="0">
              <stop offset="0%" stop-color="var(--amber)"/>
              <stop offset="55%" stop-color="var(--accent)"/>
              <stop offset="100%" stop-color="var(--violet)"/>
            </linearGradient>
            <radialGradient id="solstice-fill" cx="50%" cy="100%" r="80%">
              <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.42"/>
              <stop offset="100%" stop-color="var(--accent)" stop-opacity="0"/>
            </radialGradient>
          </defs>
          <path d="{{.Day.Arc.DomePath}} Z" fill="url(#solstice-fill)"/>
          <path d="{{.Day.Arc.DomePath}}" fill="none" stroke="url(#solstice-dome)" stroke-width="1.5" stroke-dasharray="4 5" stroke-opacity="0.6"/>
          <line x1="12" y1="{{.Day.Arc.HorizonY}}" x2="308" y2="{{.Day.Arc.HorizonY}}" stroke="var(--border-strong)" stroke-width="1"/>
          {{if .Day.Arc.ShowSun}}
          <circle class="sun-glow" cx="{{.Day.Arc.SunX}}" cy="{{.Day.Arc.SunY}}" r="17" fill="var(--amber)" fill-opacity="0.35"/>
          <circle cx="{{.Day.Arc.SunX}}" cy="{{.Day.Arc.SunY}}" r="7.5" fill="var(--amber)"/>
          <circle cx="{{.Day.Arc.SunX}}" cy="{{.Day.Arc.SunY}}" r="7.5" fill="none" stroke="var(--surface)" stroke-opacity="0.75" stroke-width="1"/>
          {{end}}
        </svg>
      </div>

      <div class="mt-3 flex items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2">
        <span class="shrink-0 text-xs font-semibold text-[var(--accent)]">{{.Day.Phase}}</span>
        <span class="min-w-0 text-[11px] text-[var(--muted)]">{{.Day.PhaseHint}}</span>
      </div>

      <dl class="mt-3 grid grid-cols-2 gap-2 sm:grid-cols-3">
        {{range .Day.Stats}}
        <div class="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-2.5 py-2">
          <dt class="text-[10px] uppercase tracking-wide text-[var(--muted)]">{{.Label}}</dt>
          <dd class="font-mono text-[13px] text-[var(--text)]">{{.Value}}</dd>
        </div>
        {{end}}
      </dl>

      <div class="mt-4 border-t border-[var(--border)] pt-3">
        <div class="mb-2 flex items-center justify-between gap-2">
          <h4 class="text-[10px] font-medium uppercase tracking-wide text-[var(--muted)]">Notes on this day</h4>
          {{if .Day.Events}}<span class="text-[10px] text-[var(--muted)]">{{len .Day.Events}} saved</span>{{end}}
        </div>
        {{if .Day.Events}}
        <ul class="space-y-1.5">
          {{range .Day.Events}}
          <li class="flex items-start gap-2 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-2.5 py-2">
            <form hx-post="{{.ToggleURL}}" hx-target="#calendar" hx-swap="outerHTML" class="shrink-0">
              <button type="submit" aria-label="Toggle done"
                class="mt-0.5 flex h-6 w-6 items-center justify-center rounded-full border text-[11px] leading-none transition focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)] {{if .Done}}border-[var(--ok)] bg-[var(--ok-soft)] text-[var(--ok)]{{else}}border-[var(--border-strong)] text-[var(--muted)] hover:text-[var(--text)]{{end}}">{{if .Done}}&#10003;{{else}}&#183;{{end}}</button>
            </form>
            <div class="min-w-0 flex-1">
              <p class="text-sm leading-snug {{if .Done}}text-[var(--muted)] line-through{{end}}">{{.Title}}</p>
              {{if .Time}}<p class="font-mono text-[10px] text-[var(--accent)]">{{.Time}}</p>{{end}}
              {{if .Note}}<p class="mt-0.5 text-[11px] leading-snug text-[var(--muted)]">{{.Note}}</p>{{end}}
            </div>
            <form hx-post="{{.DeleteURL}}" hx-target="#calendar" hx-swap="outerHTML" x-data="{ armed: false }" class="shrink-0">
              <button type="submit"
                @click.prevent="if (armed) { $el.form.requestSubmit() } else { armed = true; setTimeout(() => armed = false, 3000) }"
                x-text="armed ? 'Confirm?' : 'Delete'"
                class="h-7 rounded-full border border-[var(--border)] px-2 text-[10px] text-[var(--muted)] transition hover:border-[var(--danger)] hover:text-[var(--danger)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">Delete</button>
            </form>
          </li>
          {{end}}
        </ul>
        {{else}}
        <p class="rounded-xl border border-dashed border-[var(--border)] px-3 py-4 text-center text-[11px] text-[var(--muted)]">Nothing here yet. Mark a birthday, a trip, or the first frost.</p>
        {{end}}

        <form action="{{.EventsURL}}" method="post" hx-post="{{.EventsURL}}" hx-target="#calendar" hx-swap="outerHTML" class="mt-3 space-y-2">
          <input type="hidden" name="y" value="{{.Ctx.Y}}">
          <input type="hidden" name="m" value="{{.Ctx.M}}">
          <input type="hidden" name="d" value="{{.Day.Date}}">
          <input type="hidden" name="lat" value="{{.LatValue}}">
          <div class="flex flex-wrap gap-2">
            <input name="title" required maxlength="120" autocomplete="off" placeholder="Add a note…"
                   class="h-10 min-w-0 flex-1 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
            <input name="time" type="time" aria-label="Time"
                   class="h-10 w-[7.25rem] rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-2 text-sm text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
          </div>
          <div class="flex flex-wrap gap-2">
            <input name="date" type="date" value="{{.Day.Date}}" aria-label="Date"
                   class="h-10 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-2 text-sm text-[var(--text)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
            <input name="note" maxlength="280" autocomplete="off" placeholder="Optional detail"
                   class="h-10 min-w-0 flex-1 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">
            <button type="submit" class="btn-accent h-10 rounded-xl px-4 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)]">Save</button>
          </div>
        </form>
      </div>
    </section>
  </div>
</div>
{{if .OOB}}<span id="header-lat" hx-swap-oob="true" class="hidden truncate text-[11px] text-[var(--muted)] sm:inline">daylight calendar · {{.LatLabel}}</span>{{end}}
{{end}}`

var tmpls = template.Must(template.New("solstice").Parse(pageTemplate + calendarTemplate))

// ---------------------------------------------------------------------------
// Server
// ---------------------------------------------------------------------------

type server struct {
	cfg   Config
	base  string
	store *EventStore
}

func NewMux(cfg Config) *http.ServeMux {
	s := &server{
		cfg:   cfg,
		base:  NormalizeBasePath(cfg.BasePath),
		store: NewEventStore(cfg.StorageDir),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /app.css", s.handleCSS)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/month", s.handleMonthJSON)
	mux.HandleFunc("GET /calendar", s.handleCalendar)
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("POST /events", s.handleAddEvent)
	mux.HandleFunc("POST /events/{id}/toggle", s.handleToggle)
	mux.HandleFunc("POST /events/{id}", s.handleDelete)
	return mux
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"ok": true, "app": s.cfg.AppName})
}

func (s *server) handleCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = io.WriteString(w, appCSS)
}

func (s *server) handleStatus(w http.ResponseWriter, r *http.Request) {
	c := ctxFrom(r, time.Now())
	writeJSON(w, map[string]any{
		"ok":        true,
		"app":       s.cfg.AppName,
		"base_path": s.base,
		"latitude":  c.Lat,
		"events":    s.store.Count(),
	})
}

func (s *server) handleMonthJSON(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	c := ctxFrom(r, now)
	writeJSON(w, buildMonthJSON(c, now, s.eventsByDate()))
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	view := s.buildView(ctxFrom(r, now), now, "", "")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpls.ExecuteTemplate(w, "page", view); err != nil {
		slog.Error("render page failed", "err", err)
	}
}

func (s *server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	s.renderCalendar(w, r, ctxFrom(r, now), now, "", "")
}

func (s *server) eventsByDate() map[string][]Event {
	all, err := s.store.All()
	if err != nil {
		all = nil
	}
	byDate := make(map[string][]Event, len(all))
	for _, ev := range all {
		byDate[ev.Date] = append(byDate[ev.Date], ev)
	}
	return byDate
}

func (s *server) buildView(c Ctx, now time.Time, notice, kind string) MainView {
	byDate := s.eventsByDate()

	// Resolve the effective selected day and keep the month in sync with it.
	loc := now.Location()
	selected := c.D
	var date time.Time
	if selected != "" {
		if t, err := time.ParseInLocation(dateLayout, selected, loc); err == nil {
			date = t
		}
	}
	if date.IsZero() {
		if now.Year() == c.Y && int(now.Month()) == c.M {
			date = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		} else {
			date = time.Date(c.Y, time.Month(c.M), 1, 0, 0, 0, 0, loc)
		}
	}
	c.Y, c.M = date.Year(), int(date.Month())
	c.D = date.Format(dateLayout)

	presets := make([]Preset, 0, len(presetLats))
	for _, p := range presetLats {
		presets = append(presets, Preset{
			Name: p.Name,
			Lat:  strconv.FormatFloat(p.Lat, 'f', 1, 64),
			Link: mkLink(s.base, Ctx{Y: c.Y, M: c.M, D: c.D, Lat: p.Lat}),
		})
	}

	view := MainView{
		AppName:    displayName,
		BasePath:   s.base,
		Ctx:        c,
		LatLabel:   latLabel(c.Lat),
		LatValue:   strconv.FormatFloat(c.Lat, 'f', 1, 64),
		Month:      buildMonth(s.base, c, now, byDate),
		Day:        buildDay(s.base, c, now, byDate),
		Notice:     notice,
		NoticeKind: noticeClass(kind),
		Presets:    presets,
		Today:      mkLink(s.base, Ctx{Y: now.Year(), M: int(now.Month()), D: now.Format(dateLayout), Lat: c.Lat}),
		CSSURL:     URL(s.base, "/app.css"),
		StatusURL:  URL(s.base, "/api/status"),
		MonthURL:   URL(s.base, "/"),
		Calendar:   URL(s.base, "/calendar"),
		EventsURL:  URL(s.base, "/events"),
		EventTotal: s.store.Count(),
	}
	return view
}

func noticeClass(kind string) string {
	if kind == "ok" {
		return "border-[var(--ok)] bg-[var(--ok-soft)] text-[var(--ok)]"
	}
	return "border-[var(--danger)] bg-[var(--danger-soft)] text-[var(--danger)]"
}

func (s *server) renderCalendar(w http.ResponseWriter, r *http.Request, c Ctx, now time.Time, notice, kind string) {
	view := s.buildView(c, now, notice, kind)
	view.OOB = true
	canonical := Ctx{Y: view.Month.Year, M: view.Month.Month, D: view.Day.Date, Lat: c.Lat}
	href := URL(s.base, "/?") + canonical.Query()
	w.Header().Set("HX-Push-Url", href)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpls.ExecuteTemplate(w, "calendar", view); err != nil {
		slog.Error("render calendar failed", "err", err)
	}
}

// respond renders the calendar partial for HTMX callers and falls back to a
// 303 redirect to the canonical full-page URL for plain form posts.
func (s *server) respond(w http.ResponseWriter, r *http.Request, c Ctx, notice, kind string) {
	if r.Header.Get("HX-Request") == "" {
		href := URL(s.base, "/?") + Ctx{Y: c.Y, M: c.M, D: c.D, Lat: c.Lat}.Query()
		http.Redirect(w, r, href, http.StatusSeeOther)
		return
	}
	s.renderCalendar(w, r, c, time.Now(), notice, kind)
}

func (s *server) handleAddEvent(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	c := ctxFrom(r, now)

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		s.respond(w, r, c, "Give the note a title first.", "err")
		return
	}

	dateStr := strings.TrimSpace(r.FormValue("date"))
	day, err := time.ParseInLocation(dateLayout, dateStr, now.Location())
	if err != nil {
		day, err = time.ParseInLocation(dateLayout, c.D, now.Location())
	}
	if err != nil {
		day = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	}
	dateStr = day.Format(dateLayout)
	c.Y, c.M, c.D = day.Year(), int(day.Month()), dateStr

	clock := strings.TrimSpace(r.FormValue("time"))
	if clock != "" {
		if _, err := time.Parse("15:04", clock); err != nil {
			clock = ""
		}
	}

	ev := Event{
		Date:  dateStr,
		Time:  clock,
		Title: truncate(title, 120),
		Note:  truncate(strings.TrimSpace(r.FormValue("note")), 280),
	}
	if _, err := s.store.Add(ev); err != nil {
		slog.Error("add event failed", "err", err)
		s.respond(w, r, c, "Could not save the note.", "err")
		return
	}
	s.respond(w, r, c, "Saved to "+day.Format("2 Jan")+".", "ok")
}

func (s *server) handleToggle(w http.ResponseWriter, r *http.Request) {
	c := ctxFrom(r, time.Now())
	if err := s.store.Toggle(r.PathValue("id")); err != nil {
		s.respond(w, r, c, "That note is no longer here.", "err")
		return
	}
	s.respond(w, r, c, "", "")
}

func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	c := ctxFrom(r, time.Now())
	if err := s.store.Delete(r.PathValue("id")); err != nil {
		s.respond(w, r, c, "That note is no longer here.", "err")
		return
	}
	s.respond(w, r, c, "Note removed.", "ok")
}

func ctxFrom(r *http.Request, now time.Time) Ctx {
	_ = r.ParseForm()
	get := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }

	y, err := strconv.Atoi(get("y"))
	if err != nil || y < 1900 || y > 2200 {
		y = now.Year()
	}
	m, err := strconv.Atoi(get("m"))
	if err != nil || m < 1 || m > 12 {
		m = int(now.Month())
	}
	lat := defaultLat
	if raw := get("lat"); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			lat = clampFloat(v, -89.9, 89.9)
		}
	}
	d := get("d")
	if d != "" {
		if _, err := time.Parse(dateLayout, d); err != nil {
			d = ""
		}
	}
	return Ctx{Y: y, M: m, D: d, Lat: lat}
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func loadConfig() Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	storageDir := os.Getenv("STORAGE_DIR")
	if storageDir == "" {
		storageDir = "/storage"
	}
	appName := os.Getenv("APP_NAME")
	if appName == "" {
		appName = "solstice"
	}
	return Config{
		Addr:       ":" + port,
		BasePath:   NormalizeBasePath(os.Getenv("BASE_PATH")),
		StorageDir: filepath.Clean(storageDir),
		AppName:    appName,
	}
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := loadConfig()

	if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
		logger.Warn("storage dir init failed", "dir", cfg.StorageDir, "err", err)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           NewMux(cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	go func() {
		logger.Info("started", "app", cfg.AppName, "addr", cfg.Addr, "base_path", cfg.BasePath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown error", "err", err)
		os.Exit(1)
	}
	logger.Info("stopped cleanly")
}
