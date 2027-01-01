// Code generated from shared/components/generative-ui/assemble-document.ts by
// scratchpad bpg/gendoc.py; DO NOT EDIT.

package app

var bpgThemeCSS = `
:root {
  --background: #ffffff;
  --foreground: #1a1a1a;
  --card: #ffffff;
  --card-foreground: #1a1a1a;
  --popover: #eef2f6;
  --popover-foreground: #1a1a1a;
  --primary: #7299a0;
  --primary-foreground: #f8fafc;
  --secondary: #e8ecf1;
  --secondary-foreground: #1e293b;
  --muted: #f1f5f9;
  --muted-foreground: #64748b;
  --accent: #f1f5f9;
  --accent-foreground: #1e293b;
  --destructive: #c45c5c;
  --destructive-foreground: #ffffff;
  --border: #e2e8f0;
  --input: #e2e8f0;
  --ring: #cbd5e1;
  --radius: 0.625rem;
  --chart-1: #e07a5f;
  --chart-2: #3d9ea0;
  --chart-3: #2d5f6e;
  --chart-4: #d4a843;
  --chart-5: #c98a4f;
  --font-sans: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  --font-mono: "SF Mono", "Fira Code", "Fira Mono", monospace;
}
[data-theme="dark"], html.dark {
  --background: #282c34;
  --foreground: #dcdfe4;
  --card: #21252b;
  --card-foreground: #dcdfe4;
  --popover: #21252b;
  --popover-foreground: #dcdfe4;
  --primary: #61afef;
  --primary-foreground: #0c111a;
  --secondary: #3e4451;
  --secondary-foreground: #f2f4f8;
  --muted: #3b404c;
  --muted-foreground: #8b92a4;
  --accent: #98c379;
  --accent-foreground: #0f141b;
  --destructive: #b56b6f;
  --destructive-foreground: #ffffff;
  --border: #3e4451;
  --input: #4b5263;
  --ring: rgba(97, 175, 239, 0.25);
  --chart-1: #61afef;
  --chart-2: #c678dd;
  --chart-3: #e5c07b;
  --chart-4: #98c379;
  --chart-5: #e06c75;
}
`

// Legacy special theme CSS excluded from Tori distribution inputs.

var bpgFormCSSHead = `
* { box-sizing: border-box; margin: 0; }
html { background: transparent; overflow: hidden; }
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
`

var bpgFormCSSTail = `

/* Chart colors via Alma variables */
.chart-1, [data-chart="1"] { color: var(--chart-1); fill: var(--chart-1); }
.chart-2, [data-chart="2"] { color: var(--chart-2); fill: var(--chart-2); }
.chart-3, [data-chart="3"] { color: var(--chart-3); fill: var(--chart-3); }
.chart-4, [data-chart="4"] { color: var(--chart-4); fill: var(--chart-4); }
.chart-5, [data-chart="5"] { color: var(--chart-5); fill: var(--chart-5); }

@keyframes _fadeIn { from { opacity: 0; transform: translateY(4px); } to { opacity: 1; transform: none; } }
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; }
}
`

var bpgBridgeJS = `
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
`

// bpgColorRamps is COLOR_RAMPS: stops 50, 100, 200, 600, 800.
var bpgColorRamps = []struct {
	name  string
	stops [5]string
}{
	{"purple", [5]string{"#EEEDFE", "#CECBF6", "#AFA9EC", "#534AB7", "#3C3489"}},
	{"teal", [5]string{"#E1F5EE", "#9FE1CB", "#5DCAA5", "#0F6E56", "#085041"}},
	{"coral", [5]string{"#FAECE7", "#F5C4B3", "#F0997B", "#993C1D", "#712B13"}},
	{"pink", [5]string{"#FBEAF0", "#F4C0D1", "#ED93B1", "#993556", "#72243E"}},
	{"gray", [5]string{"#F1EFE8", "#D3D1C7", "#B4B2A9", "#5F5E5A", "#444441"}},
	{"blue", [5]string{"#E6F1FB", "#B5D4F4", "#85B7EB", "#185FA5", "#0C447C"}},
	{"green", [5]string{"#EAF3DE", "#C0DD97", "#97C459", "#3B6D11", "#27500A"}},
	{"amber", [5]string{"#FAEEDA", "#FAC775", "#EF9F27", "#854F0B", "#633806"}},
	{"red", [5]string{"#FCEBEB", "#F7C1C1", "#F09595", "#A32D2D", "#791F1F"}},
}

// bpgLoadingPhrases is LOADING_PHRASES.
var bpgLoadingPhrases = []string{"Sketching pixels", "Wiring up nodes", "Painting gradients", "Compiling visuals", "Arranging atoms", "Rendering magic", "Polishing edges"}

// bpgThemeVars is WIDGET_THEME_VARS.
var bpgThemeVars = []string{"--background", "--foreground", "--card", "--card-foreground", "--popover", "--popover-foreground", "--primary", "--primary-foreground", "--secondary", "--secondary-foreground", "--muted", "--muted-foreground", "--accent", "--accent-foreground", "--destructive", "--destructive-foreground", "--border", "--input", "--ring", "--chart-1", "--chart-2", "--chart-3", "--chart-4", "--chart-5"}
