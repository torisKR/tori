/**
 * Document assembly for WidgetRenderer iframes.
 *
 * Two modes:
 * 1. Shell document — empty container with morphdom, used for streaming
 * 2. Full document — complete HTML, used as non-streaming fallback
 *
 * Stock variables use original Tori palette roles. A modern host snapshot
 * may override only declared literal color variables.
 *
 * Reference: pi-generative-ui's shellHTML() + morphdom streaming pattern.
 */

// Original, locally authored Tori palette records are the only stock input.
import toriThemes from '../../themes/base46/themes.json' with { type: 'json' };

const lightStock = toriThemes['tori-daybreak'];
const darkStock = toriThemes['tori-harbor'];

function stockThemeVars(record: typeof lightStock, dark: boolean): Record<string, string> {
    const b = record.base_30;
    const bg = dark ? b.one_bg : b.black;
    const card = dark ? b.black2 : b.black;
    const secondary = dark ? b.one_bg2 : b.darker_black;
    return {
        '--background': bg,
        '--foreground': b.white,
        '--card': card,
        '--card-foreground': b.white,
        '--popover': card,
        '--popover-foreground': b.white,
        '--primary': b.blue,
        '--primary-foreground': b.black,
        '--secondary': secondary,
        '--secondary-foreground': b.white,
        '--muted': dark ? b.one_bg3 : b.darker_black,
        '--muted-foreground': b.grey_fg2,
        '--accent': dark ? b.green : b.black2,
        '--accent-foreground': dark ? b.black : b.white,
        '--destructive': b.red,
        '--destructive-foreground': b.black,
        '--border': b.grey_fg2,
        '--input': secondary,
        '--ring': b.blue,
        '--chart-1': b.blue,
        '--chart-2': b.purple,
        '--chart-3': b.yellow,
        '--chart-4': b.green,
        '--chart-5': b.red,
    };
}

function cssVariables(values: Record<string, string>): string {
    return Object.entries(values).map(([key, value]) => `  ${key}: ${value};`).join('\n');
}

const THEME_CSS = `
:root {
${cssVariables(stockThemeVars(lightStock, false))}
  --radius: 0.625rem;
  --font-sans: system-ui, sans-serif;
  --font-mono: ui-monospace, monospace;
}
[data-theme="dark"], html.dark {
${cssVariables(stockThemeVars(darkStock, true))}
}
`;

// ─── Host theme injection ─────────────────────────────────────────────
// The iframe is sandboxed without same-origin, so the host's CSS variables
// (base46 themes, plugin themes) can never cascade in — without a snapshot
// the widgets stay on the original Tori stock palette.
export interface WidgetThemeSnapshot {
    isDark: boolean;
    /** Computed values of the host's theme variables, injected as :root overrides. */
    cssVars?: Record<string, string>;
    /** Deprecated compatibility flag. Held legacy snapshots use the stock appearance. */
    win98?: boolean;
    /** Deprecated compatibility field, never selects held special chrome. */
    retroTheme?: 'win98' | 'winxp' | 'longhorn' | 'longhorn-dark';
}

/** CSS variables mirrored from the host into the widget document. */
export const WIDGET_THEME_VARS = [
    '--background',
    '--foreground',
    '--card',
    '--card-foreground',
    '--popover',
    '--popover-foreground',
    '--primary',
    '--primary-foreground',
    '--secondary',
    '--secondary-foreground',
    '--muted',
    '--muted-foreground',
    '--accent',
    '--accent-foreground',
    '--destructive',
    '--destructive-foreground',
    '--border',
    '--input',
    '--ring',
    '--chart-1',
    '--chart-2',
    '--chart-3',
    '--chart-4',
    '--chart-5',
] as const;

// Accept literal color values only. CSS custom properties are text, so
// unchecked values could end a declaration/style tag even inside an allowed
// variable. No URLs, nested functions, selectors, comments or CSS-wide
// reset keywords. Computed modern host colors and explicit user colors remain
// supported, including numeric rgb/hsl/oklch and color-space functions.
function literalColor(value: unknown): string | undefined {
    if (typeof value !== 'string') return undefined;
    const color = value.trim();
    if (!color || color.length > 128) return undefined;
    if (/^#(?:[0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.test(color)) return color;
    if (/^[a-z]{1,24}$/i.test(color) && !/^(?:inherit|initial|unset|revert|url|var)$/i.test(color)) return color;
    const match = /^(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(([a-z0-9.+,%/\s-]+)\)$/i.exec(color);
    if (!match) return undefined;
    const parts = match[2].trim().split(/[\s,/]+/);
    if (match[1].toLowerCase() === 'color') {
        if (!/^(?:srgb|srgb-linear|display-p3|a98-rgb|prophoto-rgb|rec2020|xyz|xyz-d50|xyz-d65)$/i.test(parts.shift() ?? '')) {
            return undefined;
        }
    }
    const number = /^[-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?(?:%|deg|grad|rad|turn)?$/i;
    return parts.length >= 3 && parts.length <= 4 && parts.every(part => number.test(part) || part.toLowerCase() === 'none') ? color : undefined;
}

function buildThemeOverrideCss(theme: WidgetThemeSnapshot): string {
    // Old snapshots can contain the former built-in palette itself, not just
    // its chrome name. With no provenance distinction, do not mirror those
    // colors either. Ignore the fields read-only; never migrate preferences.
    if (theme.win98 === true || (typeof theme.retroTheme === 'string' && theme.retroTheme.length > 0)) return '';
    if (!theme.cssVars) return '';
    const colors = Object.create(null) as Record<string, string>;
    for (const key of WIDGET_THEME_VARS) {
        if (!Object.hasOwn(theme.cssVars, key)) continue;
        const value = literalColor(theme.cssVars[key]);
        if (value !== undefined) colors[key] = value;
    }
    if (Object.keys(colors).length === 0) return '';
    return `\n:root, [data-theme="dark"], html.dark {\n${cssVariables(colors)}\n}\n`;
}

function normalizeTheme(theme: boolean | WidgetThemeSnapshot): WidgetThemeSnapshot {
    return typeof theme === 'boolean' ? { isDark: theme } : theme;
}

// ─── Pre-built SVG classes promised by the widget guidelines ─────────
// electron/tools/generativeUIGuidelines.ts tells the model these classes
// are "already loaded": t/ts/th text, leader lines, the --p/--s/--t/--bg2/--b
// aliases and the nine c-{ramp} colour ramps. Without them a <rect> with a
// ramp class has no fill and SVG paints it black under dark text.
// Stops per ramp: 50, 100, 200, 600, 800 (light: 50 fill / 600 stroke /
// 800 title / 600 subtitle; dark: 800 fill / 200 stroke / 100 / 200).
const RAMP_ROLES = {
    purple: 'purple', teal: 'teal', coral: 'orange', pink: 'baby_pink',
    gray: 'grey_fg2', blue: 'blue', green: 'green', amber: 'yellow', red: 'red',
} as const;

function blendHex(a: string, b: string, fraction: number): string {
    const channels = [1, 3, 5].map(i => {
        const v = Math.round(parseInt(a.slice(i, i + 2), 16) * (1 - fraction) + parseInt(b.slice(i, i + 2), 16) * fraction);
        return v.toString(16).padStart(2, '0').toUpperCase();
    });
    return '#' + channels.join('');
}

// Derive each stop from original Tori role colors; the class contract for
// generated widgets stays the same, but the inherited ramp values are gone.
const COLOR_RAMPS: Record<string, [string, string, string, string, string]> =
    Object.fromEntries(Object.entries(RAMP_ROLES).map(([name, role]): [string, [string, string, string, string, string]] => {
        const light = lightStock.base_30[role];
        const dark = darkStock.base_30[role];
        return [name, [
            blendHex(lightStock.base_30.black, light, 0.07),
            blendHex(dark, darkStock.base_30.white, 0.35),
            dark,
            light,
            blendHex(darkStock.base_30.one_bg, dark, 0.10),
        ]];
    }));

const RAMP_CLASSES = Object.keys(COLOR_RAMPS)
    .map(name => `.c-${name}`)
    .join(', ');

// Ramps set variables that inherit, so the innermost ramp wins and a nested
// <g> still gets its fill. Shapes carrying their own fill/stroke attribute
// keep it, which leaves illustrative drawings inside a ramp group alone.
const SVG_PREBUILT_CSS = `
:root { --p: var(--foreground); --s: var(--muted-foreground); --t: var(--muted-foreground); --bg2: var(--muted); --b: var(--border); }
svg .t { font-size: 14px; fill: var(--foreground); }
svg .ts { font-size: 12px; fill: var(--muted-foreground); }
svg .th { font-size: 14px; font-weight: 500; fill: var(--foreground); }
svg .leader { stroke: var(--muted-foreground); stroke-width: 0.5; stroke-dasharray: 3 3; fill: none; }
${Object.entries(COLOR_RAMPS)
    .map(
        ([name, [s50, s100, s200, s600, s800]]) =>
            `svg .c-${name} { --ramp-fill: ${s50}; --ramp-stroke: ${s600}; --ramp-title: ${s800}; --ramp-sub: ${s600}; }\n` +
            `html.dark svg .c-${name} { --ramp-fill: ${s800}; --ramp-stroke: ${s200}; --ramp-title: ${s100}; --ramp-sub: ${s200}; }`
    )
    .join('\n')}
svg :is(${RAMP_CLASSES}):is(rect, circle, ellipse, polygon):not([fill]),
svg :is(${RAMP_CLASSES}) :is(rect, circle, ellipse, polygon):not([fill]) { fill: var(--ramp-fill); }
svg :is(${RAMP_CLASSES}):is(rect, circle, ellipse, polygon):not([stroke]),
svg :is(${RAMP_CLASSES}) :is(rect, circle, ellipse, polygon):not([stroke]) { stroke: var(--ramp-stroke); }
svg :is(${RAMP_CLASSES}) text:not(.ts) { fill: var(--ramp-title); }
svg :is(${RAMP_CLASSES}) text.ts { fill: var(--ramp-sub); }
`;

// ─── Body & Form Styles: using the widget color variables ──────────────────────
const FORM_STYLES_CSS = `
* { box-sizing: border-box; margin: 0; }
html { background: var(--background); overflow: hidden; }
body {
  font-family: var(--font-sans);
  font-size: 14px;
  line-height: 1.6;
  color: var(--foreground);
  background: transparent;
  -webkit-font-smoothing: antialiased;
  padding: 0;
  overflow: hidden;
}
h1, h2, h3, h4, h5, h6 { color: var(--foreground); font-weight: 600; }
h1 { font-size: 1.5rem; margin-bottom: 0.75rem; }
h2 { font-size: 1.25rem; margin-bottom: 0.5rem; }
h3 { font-size: 1.1rem; margin-bottom: 0.5rem; }
p { margin-bottom: 0.5rem; color: var(--foreground); }
small, .text-muted { color: var(--muted-foreground); }

button {
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  padding: 6px 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--background);
  color: var(--foreground);
  cursor: pointer;
  transition: background 0.15s, border-color 0.15s, transform 0.1s;
}
button:hover { background: var(--muted); border-color: var(--muted-foreground); }
button:active { transform: scale(0.98); }
button.primary {
  background: var(--primary);
  color: var(--primary-foreground);
  border-color: var(--primary);
}
button.primary:hover { opacity: 0.9; }
button.destructive {
  background: transparent;
  color: var(--destructive);
  border-color: var(--destructive);
}
button.destructive:hover { background: var(--destructive); color: var(--destructive-foreground); }

input[type="text"], input[type="number"], input[type="email"], input[type="search"],
textarea, select {
  font-family: inherit;
  font-size: 13px;
  padding: 6px 12px;
  height: 34px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--background);
  color: var(--foreground);
  transition: border-color 0.15s, box-shadow 0.15s;
  width: 100%;
}
input:hover, textarea:hover, select:hover { border-color: var(--muted-foreground); }
input:focus, textarea:focus, select:focus {
  outline: none;
  border-color: var(--primary);
  box-shadow: 0 0 0 2px var(--ring);
}
textarea { height: auto; min-height: 72px; resize: vertical; }
input::placeholder, textarea::placeholder { color: var(--muted-foreground); }

input[type="range"] {
  -webkit-appearance: none; appearance: none;
  height: 4px; background: var(--border); border-radius: 2px; border: none; outline: none;
}
input[type="range"]::-webkit-slider-thumb {
  -webkit-appearance: none; width: 16px; height: 16px; border-radius: 50%;
  background: var(--primary); cursor: pointer;
  box-shadow: 0 1px 3px rgba(0,0,0,0.15);
}
input[type="checkbox"], input[type="radio"] {
  width: 15px; height: 15px; accent-color: var(--primary);
}
label { font-size: 13px; font-weight: 500; color: var(--foreground); }

a { color: var(--primary); text-decoration: none; }
a:hover { text-decoration: underline; }

code {
  font-family: var(--font-mono);
  font-size: 12px;
  background: var(--muted);
  color: var(--foreground);
  padding: 2px 5px;
  border-radius: calc(var(--radius) * 0.6);
}
pre {
  font-family: var(--font-mono);
  font-size: 12px;
  background: var(--muted);
  color: var(--foreground);
  padding: 12px;
  border-radius: var(--radius);
  overflow-x: auto;
  border: 1px solid var(--border);
}

table { width: 100%; border-collapse: collapse; font-size: 13px; }
th { text-align: left; font-weight: 600; padding: 8px 12px; border-bottom: 2px solid var(--border); color: var(--foreground); }
td { padding: 8px 12px; border-bottom: 1px solid var(--border); color: var(--foreground); }
tr:hover td { background: var(--muted); }

.card {
  background: var(--card);
  color: var(--card-foreground);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  padding: 16px;
}
.badge {
  display: inline-flex; align-items: center;
  font-size: 11px; font-weight: 500;
  padding: 2px 8px; border-radius: 9999px;
  background: var(--secondary); color: var(--secondary-foreground);
}
.badge.primary { background: var(--primary); color: var(--primary-foreground); }

hr { border: none; border-top: 1px solid var(--border); margin: 12px 0; }

/* SVG classes */
svg text { font-family: var(--font-sans); fill: var(--foreground); }
svg .node rect, svg .box rect, svg rect.box { fill: var(--muted); stroke: var(--border); rx: 6; }
svg .node:hover { opacity: 0.85; cursor: pointer; }
svg .arr, svg .edge { stroke: var(--muted-foreground); stroke-width: 1.5; fill: none; }
svg .label { font-size: 12px; fill: var(--muted-foreground); }
${SVG_PREBUILT_CSS}

/* Chart colors via original Tori or scoped host variables */
.chart-1, [data-chart="1"] { color: var(--chart-1); fill: var(--chart-1); }
.chart-2, [data-chart="2"] { color: var(--chart-2); fill: var(--chart-2); }
.chart-3, [data-chart="3"] { color: var(--chart-3); fill: var(--chart-3); }
.chart-4, [data-chart="4"] { color: var(--chart-4); fill: var(--chart-4); }
.chart-5, [data-chart="5"] { color: var(--chart-5); fill: var(--chart-5); }

@keyframes _fadeIn { from { opacity: 0; transform: translateY(4px); } to { opacity: 1; transform: none; } }
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; }
}
`;

// ─── Bridge JS ────────────────────────────────────────────────────────
const BRIDGE_JS = `
window._morphReady = false;
window._pending = null;
window._setContent = function(html) {
  if (!window._morphReady) { window._pending = html; return; }
  var root = document.getElementById('content');
  if (!root) return;
  var target = document.createElement('div');
  target.id = 'content';
  target.innerHTML = html;
  morphdom(root, target, {
    onBeforeElUpdated: function(from, to) {
      if (from.isEqualNode(to)) return false;
      return true;
    },
    onNodeAdded: function(node) {
      if (node.nodeType === 1 && node.tagName !== 'STYLE' && node.tagName !== 'SCRIPT') {
        node.style.animation = '_fadeIn 0.3s ease both';
      }
      return node;
    }
  });
  reportSize();
};
window._runScripts = function() {
  document.querySelectorAll('#content script').forEach(function(old) {
    var s = document.createElement('script');
    if (old.src) { s.src = old.src; } else { s.textContent = old.textContent; }
    old.parentNode.replaceChild(s, old);
  });
  setTimeout(reportSize, 100);
};
function reportSize() {
  var c = document.getElementById('content');
  var h = c ? c.offsetHeight : document.documentElement.scrollHeight;
  var n = c ? c.querySelectorAll('*').length : 0;
  window.parent.postMessage({ type: 'widget-resize', height: h, elementCount: n }, '*');
}
var _ro = new ResizeObserver(reportSize);
// Bridge: sendPrompt — sends a message to chat as if the user typed it
// What is typed in a password field stays on the page: a sent prompt is a chat
// message, kept in its history and read by the model (Discord: fan).
var _pw = [];
document.addEventListener('input', function(e) {
  var f = e.target;
  if (!f || (f.type !== 'password' && _pw.indexOf(f) < 0)) return;
  if (_pw.indexOf(f) < 0) _pw.push(f);
  f._typed = f.value;
}, true);
function _noSecrets(text) {
  if (typeof text !== 'string') return text;
  var dots = Array(7).join(String.fromCharCode(8226));
  _pw.concat([].slice.call(document.querySelectorAll('input[type=password]'))).forEach(function(f) {
    [f.value, f._typed].forEach(function(v) { if (v) text = text.split(v).join(dots); });
  });
  return text;
}
window.sendPrompt = function(text) {
  window.parent.postMessage({ type: 'send-prompt', text: _noSecrets(text) }, '*');
};
// Bridge: openLink — opens a URL in the default browser
window.openLink = function(url) {
  window.parent.postMessage({ type: 'open-link', url: url }, '*');
};
window.addEventListener('message', function(e) {
  var d = e.data;
  if (!d || typeof d !== 'object') return;
  if (d.type === 'set-content' && typeof d.html === 'string') {
    window._setContent(d.html);
  } else if (d.type === 'run-scripts') {
    window._runScripts();
  }
});
document.addEventListener('click', function(e) {
  var a = e.target.closest && e.target.closest('a[href]');
  if (a && a.href && a.href.startsWith('http')) {
    e.preventDefault();
    window.parent.postMessage({ type: 'open-link', url: a.href }, '*');
  }
});
var _ri = setInterval(reportSize, 300);
setTimeout(function() { clearInterval(_ri); }, 15000);
`;

/**
 * Shell document for streaming mode.
 */
export function assembleShellDocument(theme: boolean | WidgetThemeSnapshot): string {
    const t = normalizeTheme(theme);
    return `<!DOCTYPE html>
<html${t.isDark ? ' data-theme="dark" class="dark"' : ' data-theme="light"'}>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>${THEME_CSS}${FORM_STYLES_CSS}${buildThemeOverrideCss(t)}</style>
</head>
<body>
<div id="content"></div>
<script>${BRIDGE_JS}</script>
<script src="https://cdn.jsdelivr.net/npm/morphdom@2.7.4/dist/morphdom-umd.min.js"
  onload="window._morphReady=true;_ro.observe(document.getElementById('content')||document.body);if(window._pending){window._setContent(window._pending);window._pending=null;}"></script>
</body>
</html>`;
}

/**
 * Full document for non-streaming fallback.
 */
export function assembleDocument(html: string, theme: boolean | WidgetThemeSnapshot): string {
    const t = normalizeTheme(theme);
    return `<!DOCTYPE html>
<html${t.isDark ? ' data-theme="dark" class="dark"' : ' data-theme="light"'}>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>${THEME_CSS}${FORM_STYLES_CSS}${buildThemeOverrideCss(t)}</style>
</head>
<body>
<div id="content">${html}</div>
<script>
function reportSize() {
  var c = document.getElementById('content');
  var h = c ? c.offsetHeight : document.documentElement.scrollHeight;
  var n = c ? c.querySelectorAll('*').length : 0;
  window.parent.postMessage({ type: 'widget-resize', height: h, elementCount: n }, '*');
}
var ro = new ResizeObserver(reportSize);
ro.observe(document.getElementById('content') || document.body);
window.addEventListener('load', reportSize);
var _ri = setInterval(reportSize, 300);
setTimeout(function() { clearInterval(_ri); }, 15000);
// What is typed in a password field stays on the page: a sent prompt is a chat
// message, kept in its history and read by the model (Discord: fan).
var _pw = [];
document.addEventListener('input', function(e) {
  var f = e.target;
  if (!f || (f.type !== 'password' && _pw.indexOf(f) < 0)) return;
  if (_pw.indexOf(f) < 0) _pw.push(f);
  f._typed = f.value;
}, true);
function _noSecrets(text) {
  if (typeof text !== 'string') return text;
  var dots = Array(7).join(String.fromCharCode(8226));
  _pw.concat([].slice.call(document.querySelectorAll('input[type=password]'))).forEach(function(f) {
    [f.value, f._typed].forEach(function(v) { if (v) text = text.split(v).join(dots); });
  });
  return text;
}
window.sendPrompt = function(text) {
  window.parent.postMessage({ type: 'send-prompt', text: _noSecrets(text) }, '*');
};
window.openLink = function(url) {
  window.parent.postMessage({ type: 'open-link', url: url }, '*');
};
document.addEventListener('click', function(e) {
  var a = e.target.closest && e.target.closest('a[href]');
  if (a && a.href && a.href.startsWith('http')) {
    e.preventDefault();
    window.parent.postMessage({ type: 'open-link', url: a.href }, '*');
  }
});
</script>
</body>
</html>`;
}

export const LOADING_PHRASES = [
    'Sketching pixels',
    'Wiring up nodes',
    'Painting gradients',
    'Compiling visuals',
    'Arranging atoms',
    'Rendering magic',
    'Polishing edges',
];
