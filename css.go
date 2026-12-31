package main

// appCSS is served at /app.css. It holds only semantic tokens, ambient glows
// and the daylight heat ramp — all utility styling comes from Tailwind.
const appCSS = `/* Solstice — Horizon Sun tokens (dark default, light parity) */
:root {
  color-scheme: dark;
  --bg: #0e0f12;
  --bg-translucent: rgba(14, 15, 18, 0.82);
  --surface: #161820;
  --surface-2: #1e212c;
  --surface-hover: #252936;
  --border: rgba(255, 255, 255, 0.09);
  --border-strong: rgba(255, 255, 255, 0.16);
  --text: #eef0f6;
  --muted: #98a2b3;
  --accent: #d97757;
  --accent-hover: #e49176;
  --accent-soft: rgba(217, 119, 87, 0.16);
  --amber: #e6b873;
  --violet: #9c82c9;
  --cyan: #c97a8b;
  --ok: #3fb950;
  --ok-soft: rgba(63, 185, 80, 0.14);
  --warn: #f59e0b;
  --warn-soft: rgba(245, 158, 11, 0.14);
  --danger: #f87171;
  --danger-soft: rgba(248, 113, 113, 0.14);
  --user-bubble: #231f24;
  --on-accent: #14100e;
  --font-mono: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}

[data-theme="light"] {
  color-scheme: light;
  --bg: #f7f8fc;
  --bg-translucent: rgba(247, 248, 252, 0.84);
  --surface: #ffffff;
  --surface-2: #f1f3f9;
  --surface-hover: #e8ecf5;
  --border: rgba(15, 23, 42, 0.09);
  --border-strong: rgba(15, 23, 42, 0.16);
  --text: #111827;
  --muted: #5b6478;
  --accent: #c25d3d;
  --accent-hover: #a84d31;
  --accent-soft: rgba(194, 93, 61, 0.12);
  --amber: #b88435;
  --violet: #765ca6;
  --cyan: #a85a6b;
  --ok: #15803d;
  --ok-soft: rgba(21, 128, 61, 0.1);
  --warn: #b45309;
  --warn-soft: rgba(180, 83, 9, 0.1);
  --danger: #dc2626;
  --danger-soft: rgba(220, 38, 38, 0.1);
  --user-bubble: #f6ebe6;
  --on-accent: #ffffff;
}

[x-cloak] { display: none !important; }

html, body {
  font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  -webkit-font-smoothing: antialiased;
}

body {
  background-color: var(--bg);
  color: var(--text);
  overflow-x: hidden;
}

/* Ambient sunrise glow */
.ambient-bg {
  position: relative;
  background-image:
    radial-gradient(46rem 26rem at 18% 8%, rgba(230, 184, 115, 0.09), transparent 65%),
    radial-gradient(42rem 24rem at 84% 12%, rgba(156, 130, 201, 0.07), transparent 62%),
    radial-gradient(52rem 28rem at 52% 94%, rgba(217, 119, 87, 0.08), transparent 68%);
  background-repeat: no-repeat;
  background-attachment: fixed;
}

.gradient-text {
  background-image: linear-gradient(120deg, var(--amber), var(--accent) 52%, var(--violet));
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

/* Daylight heat ramp — 0 is midwinter, 8 is high summer */
.h0 { background-color: var(--surface-2); }
.h1 { background-color: color-mix(in srgb, var(--amber) 8%, var(--surface-2)); }
.h2 { background-color: color-mix(in srgb, var(--amber) 15%, var(--surface-2)); }
.h3 { background-color: color-mix(in srgb, var(--amber) 24%, var(--surface-2)); }
.h4 { background-color: color-mix(in srgb, var(--amber) 34%, var(--surface-2)); }
.h5 { background-color: color-mix(in srgb, var(--amber) 46%, var(--surface-2)); }
.h6 { background-color: color-mix(in srgb, var(--amber) 60%, var(--surface-2)); }
.h7 { background-color: color-mix(in srgb, var(--amber) 76%, var(--surface-2)); }
.h8 { background-color: color-mix(in srgb, var(--amber) 92%, var(--surface-2)); }

.btn-accent {
  background-color: var(--accent);
  color: var(--on-accent);
  transition: background-color 160ms ease, transform 160ms ease;
}
.btn-accent:hover { background-color: var(--accent-hover); }
.btn-accent:active { transform: translateY(1px); }

/* Theme toggle icon swap, purely CSS driven (style guide §4.4).
   Mirrored verbatim from kernel/ui/static/app.css — the .theme-icon-* class
   names are the kernel's canonical hooks. Do not rename them. */
.theme-toggle .theme-icon-sun { display: block; }
.theme-toggle .theme-icon-moon { display: none; }
[data-theme="light"] .theme-toggle .theme-icon-sun { display: none; }
[data-theme="light"] .theme-toggle .theme-icon-moon { display: block; }

/* Thin scrollbars */
* { scrollbar-width: thin; scrollbar-color: var(--border-strong) transparent; }
*::-webkit-scrollbar { width: 8px; height: 8px; }
*::-webkit-scrollbar-track { background: transparent; }
*::-webkit-scrollbar-thumb {
  background-color: var(--border-strong);
  border-radius: 9999px;
}

/* Gentle sun pulse */
@keyframes solstice-pulse {
  0%, 100% { opacity: 0.35; transform: scale(1); }
  50% { opacity: 0.7; transform: scale(1.08); }
}
.sun-glow {
  transform-box: fill-box;
  transform-origin: center;
  animation: solstice-pulse 4.5s ease-in-out infinite;
}

@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.01ms !important;
  }
}
`
