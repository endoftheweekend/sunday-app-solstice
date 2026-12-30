# Solstice — a daylight calendar

A calendar where **every day is painted by its own daylight**. Instead of a flat grid of
numbers, each tile is shaded on a nine-step amber ramp computed from the real solar
declination for that date and latitude — so a whole year of light and dark is visible at a
glance, and the solstices show up as the brightest and darkest corners of the month.

Built with Go 1.24 (zero frontend build step): server-rendered HTML, Tailwind v4 browser CDN,
HTMX for partial swaps, Alpine.js for the two-step delete confirm.

## What it does

- **Daylight map** — month grid, Monday-first, each cell tinted by day length and carrying a
  small amber daylight bar plus its `14h 51m` label. Longest / shortest day and the monthly
  daylight trend ("Daylight grows 22m across the month") sit underneath.
- **Sun arc panel** — for the selected date, an SVG dome from sunrise to sunset with the sun
  placed at its true solar position, plus a stat grid: daylight, sunrise, sunset, solar noon,
  peak sun elevation, declination, share of 24h, and the change vs. yesterday.
- **Season phase** — labels the moment: *Lengthening*, *Shortening*, *Solstice ridge*,
  *Midnight sun*, *Polar night*.
- **Latitude presets** — Arctic 66.6°, London, New York, Tokyo, Leh, New Delhi, Ahmedabad,
  Mumbai, Bengaluru, Kochi, Equator, Sydney, or type any latitude in (−89.9 … 89.9). Chips are
  ordered north to south, and the heat ramp re-paints instantly.
- **Notes on a day** — lightweight per-day events with optional time, toggle-done and
  two-step delete, persisted to `/storage/events.json` (atomic temp-file + rename, mutex
  guarded).

## Solar math

`solar.go` uses the standard approximations: declination `−23.44·cos(2π/365·(n+10))`, the
equation of time series, and the sunrise hour angle `cos H = −tan φ · tan δ`. Polar day and
polar night are detected from `|cos H| ≥ 1`. There is no database of sun times — every number
on screen is computed from the requested date and latitude. Values ignore DST and
longitude-within-timezone, so clock times are local *solar* noon calibrated.

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Liveness JSON polled by the deployer |
| `GET` | `/` | Full page |
| `GET` | `/calendar` | HTMX partial + `HX-Push-Url` |
| `GET` | `/api/status` | App, base path, latitude, event count |
| `GET` | `/api/month` | Machine-readable month of daylight data |
| `GET` | `/app.css` | Semantic tokens, ambient glow, heat ramp |
| `POST` | `/events` | Add a note |
| `POST` | `/events/{id}` | Delete a note |
| `POST` | `/events/{id}/toggle` | Toggle done |

## Subpath contract

Nginx strips `/apps/solstice` before proxying to `:8080`, so `deployer` injects
`BASE_PATH=/apps/solstice`. Every `href`, `hx-*`, form `action`, and redirect `Location` goes
through `URL(basePath, "/…")`. Keep `BASE_PATH=""` for standalone local dev.

## Configuration

| Env | Default | Meaning |
| --- | --- | --- |
| `PORT` | `8080` | Listen port |
| `BASE_PATH` | `""` | Subpath prefix (`/apps/solstice` in prod) |
| `STORAGE_DIR` | `/storage` | Where `events.json` lives |
| `APP_NAME` | `solstice` | Reported by `/healthz` and `/api/status` |

## Local development

```bash
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build .

# run it
BASE_PATH="" STORAGE_DIR=/tmp/solstice go run .
# then open http://localhost:8080/?lat=51.5
```

Docker (linux/arm64, non-root distroless):

```bash
docker build --platform linux/arm64 -t sunday-app-solstice:dev .
docker run --rm -p 8080:8080 -v /tmp/solstice:/storage sunday-app-solstice:dev
```

## Design system

Uses the Horizon Sun (Terracotta) tokens from the kernel style guide, copied verbatim into
`css.go` so dark and light modes match the kernel pixel-for-pixel. The theme is resolved from
`localStorage("theme")` in an inline `<head>` script (no flash of wrong theme) and toggled via
`[data-theme-toggle]`, which dispatches `sunday:theme-changed`.
