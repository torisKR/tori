// Code generated from shared/components/generative-ui/assemble-document.ts by
// scratchpad bpg/gendoc.py; DO NOT EDIT.

package app

var bpgThemeCSS = `
:root {
  --background: #FAF5EA;
  --foreground: #302B36;
  --card: #FAF5EA;
  --card-foreground: #302B36;
  --popover: #FAF5EA;
  --popover-foreground: #302B36;
  --primary: #235985;
  --primary-foreground: #FAF5EA;
  --secondary: #EEE7D9;
  --secondary-foreground: #302B36;
  --muted: #EEE7D9;
  --muted-foreground: #615A69;
  --accent: #FAF5EA;
  --accent-foreground: #302B36;
  --destructive: #9A3C46;
  --destructive-foreground: #FAF5EA;
  --border: #615A69;
  --input: #EEE7D9;
  --ring: #235985;
  --chart-1: #235985;
  --chart-2: #694A89;
  --chart-3: #795817;
  --chart-4: #2A6246;
  --chart-5: #9A3C46;
  --radius: 0.625rem;
  --font-sans: system-ui, sans-serif;
  --font-mono: ui-monospace, monospace;
}
[data-theme="dark"], html.dark {
  --background: #172432;
  --foreground: #E8F4F5;
  --card: #1D2C3D;
  --card-foreground: #E8F4F5;
  --popover: #1D2C3D;
  --popover-foreground: #E8F4F5;
  --primary: #92CBFA;
  --primary-foreground: #172432;
  --secondary: #233448;
  --secondary-foreground: #E8F4F5;
  --muted: #28394C;
  --muted-foreground: #AFC3CC;
  --accent: #A4E2BA;
  --accent-foreground: #172432;
  --destructive: #FF9E94;
  --destructive-foreground: #172432;
  --border: #AFC3CC;
  --input: #233448;
  --ring: #92CBFA;
  --chart-1: #92CBFA;
  --chart-2: #D5AEF5;
  --chart-3: #F6D28D;
  --chart-4: #A4E2BA;
  --chart-5: #FF9E94;
}
`

// Legacy special theme CSS excluded from Tori distribution inputs.

var bpgFormCSSHead = `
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
`

var bpgFormCSSTail = `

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
	{"purple", [5]string{"#F0E9E3", "#DCC7F5", "#D5AEF5", "#694A89", "#2A3246"}},
	{"teal", [5]string{"#EBEBE0", "#B5E8DE", "#99E2D2", "#25685E", "#243742"}},
	{"coral", [5]string{"#F3E9DC", "#F2CAAC", "#F8B384", "#914D26", "#2E323A"}},
	{"pink", [5]string{"#F2E8E1", "#EBC1D3", "#ECA5C0", "#844264", "#2C3140"}},
	{"gray", [5]string{"#EFEAE1", "#C3D4DA", "#AFC3CC", "#615A69", "#263441"}},
	{"blue", [5]string{"#EBEAE3", "#B0D9F8", "#92CBFA", "#235985", "#233546"}},
	{"green", [5]string{"#EBEBDF", "#BCE8CF", "#A4E2BA", "#2A6246", "#253740"}},
	{"amber", [5]string{"#F1EADB", "#F1DEB1", "#F6D28D", "#795817", "#2D353B"}},
	{"red", [5]string{"#F3E8DF", "#F7BCB6", "#FF9E94", "#9A3C46", "#2E303C"}},
}

// bpgLoadingPhrases is LOADING_PHRASES.
var bpgLoadingPhrases = []string{"Sketching pixels", "Wiring up nodes", "Painting gradients", "Compiling visuals", "Arranging atoms", "Rendering magic", "Polishing edges"}

// bpgThemeVars is WIDGET_THEME_VARS.
var bpgThemeVars = []string{"--background", "--foreground", "--card", "--card-foreground", "--popover", "--popover-foreground", "--primary", "--primary-foreground", "--secondary", "--secondary-foreground", "--muted", "--muted-foreground", "--accent", "--accent-foreground", "--destructive", "--destructive-foreground", "--border", "--input", "--ring", "--chart-1", "--chart-2", "--chart-3", "--chart-4", "--chart-5"}
