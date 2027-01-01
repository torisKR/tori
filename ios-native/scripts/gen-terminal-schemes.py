#!/usr/bin/env python3
"""Generate Tori's original shared palette consumers, entirely offline.

The shared/mobile/Go catalogs contain the four original shared palettes;
the native catalog also includes the three original Studio/Grid presets.
Former held native special schemes must not return to either table.
This is not a rights clearance. See docs/theme-licenses/NOTICE.md.

From the repository root:
    python3 ios-native/scripts/gen-terminal-schemes.py --check
    python3 ios-native/scripts/gen-terminal-schemes.py --write
"""
import argparse
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SHARED = "shared/themes/base46/themes.json"
NATIVE = "desktop-native/internal/app/settings_themeconfig_themes.json"
NATIVE_LIST = "desktop-native/internal/app/settings_themeconfig_data.go"
GO = "server-go/internal/themes/catalog.go"
SWIFT = "ios-native/Alma/Artifacts/TerminalSchemes.generated.swift"
KOTLIN = "android-native/app/src/main/java/me/yetone/alma/artifacts/TerminalSchemes.generated.kt"
TYPES = {"tori-harbor": "dark", "tori-orbit": "dark", "tori-daybreak": "light", "tori-glacier": "light"}
NATIVE_ORIGINAL_TYPES = {"tori-studio-light": "light", "tori-studio-dark": "dark", "tori-grid-dark": "dark"}
TITLES = {
    "tori-harbor": "Tori Harbor",
    "tori-orbit": "Tori Orbit",
    "tori-daybreak": "Tori Daybreak",
    "tori-glacier": "Tori Glacier",
    "tori-studio-light": "Tori Studio Light",
    "tori-studio-dark": "Tori Studio Dark",
    "tori-grid-dark": "Tori Grid Dark",
}

BASE30 = {"white", "darker_black", "black", "black2", "one_bg", "one_bg2", "one_bg3", "grey", "grey_fg", "grey_fg2", "light_grey", "red", "baby_pink", "pink", "line", "green", "vibrant_green", "blue", "nord_blue", "yellow", "sun", "purple", "dark_purple", "teal", "orange", "cyan", "statusline_bg", "lightbg", "pmenu_bg", "folder_bg"}
BASE16 = {"base%02X" % i for i in range(16)}
HEX = re.compile(r"#[0-9A-Fa-f]{6}\Z")


def reject_duplicates(items):
    out = {}
    for key, value in items:
        if key in out:
            raise ValueError("duplicate JSON key: " + key)
        out[key] = value
    return out


def read_table(text):
    return json.loads(text, object_pairs_hook=reject_duplicates)


def luminance(color):
    rgb = [int(color[i:i + 2], 16) / 255 for i in (1, 3, 5)]
    lin = [v / 12.92 if v <= 0.04045 else ((v + 0.055) / 1.055) ** 2.4 for v in rgb]
    return sum(x * y for x, y in zip(lin, (0.2126, 0.7152, 0.0722)))


def contrast(a, b):
    x, y = sorted((luminance(a), luminance(b)))
    return (y + 0.05) / (x + 0.05)


def mix(a, b, fraction):
    return "#" + "".join("%02X" % int(int(a[i:i + 2], 16) * (1 - fraction)
                                      + int(b[i:i + 2], 16) * fraction + .5)
                         for i in (1, 3, 5))


def validate_original(shared, types=TYPES):
    if list(shared) != list(types):
        raise ValueError("unexpected original palette ids or ordering")
    for name, typ in types.items():
        record = shared[name]
        if set(record) != {"name", "type", "base_30", "base_16"} or record["name"] != name or record["type"] != typ:
            raise ValueError("invalid palette metadata: " + name)
        b30, b16 = record["base_30"], record["base_16"]
        for keys, colors in ((BASE30, b30), (BASE16, b16)):
            if set(colors) != keys or not all(isinstance(v, str) and HEX.fullmatch(v) for v in colors.values()):
                raise ValueError("incomplete or invalid palette colors: " + name)
        dark = typ == "dark"
        pairs = [
            (b30["white"], b30["one_bg"] if dark else b30["black"]),
            (b30["white"], b30["black2"] if dark else b30["black"]),
            (b30["black"], b30["blue"]),
            (b30["white"], b30["one_bg2"] if dark else b30["darker_black"]),
            (mix(b30["one_bg3"], b30["white"], .6) if dark else b30["grey_fg2"],
             b30["one_bg3"] if dark else b30["darker_black"]),
            (b30["black"] if dark else b30["white"], b30["green"] if dark else b30["black2"]),
            (b30["white"], b30["darker_black"] if dark else b30["black"]),
            (b30["white"], b30["one_bg"] if dark else b30["black2"]),
            (b30["white"], b30["one_bg2"] if dark else b30["darker_black"]),
            (b16["base05"], b16["base02"]),
        ]
        pairs += [(b16["base%02X" % i], b16[bg]) for i in range(3, 16) for bg in ("base00", "base01")]
        if any(contrast(fg, bg) < 4.5 for fg, bg in pairs):
            raise ValueError("insufficient selected text/background contrast: " + name)


def native_table(shared, native):
    # Studio/Grid are new native-only original records, not aliases for
    # retired POI IDs. Reject all other records, including held chrome data.
    if set(native) != set(TYPES) | set(NATIVE_ORIGINAL_TYPES):
        raise ValueError("unexpected native palette ids")
    native_original = {name: native[name] for name in NATIVE_ORIGINAL_TYPES}
    validate_original(native_original, NATIVE_ORIGINAL_TYPES)
    return {**shared, **native_original}


def native_list(table, source):
    m = re.search(r"var tcThemeList = \[\]tcThemeInfo\{\n(.*?)\n\}", source, re.S)
    if m is None:
        raise ValueError("missing native palette list")
    rows = re.findall(r'^\s*\{"([^"]+)", "([^"]+)", "([^"]+)"\},$', m.group(1), re.M)
    expected = [(name, TITLES[name], record["type"]) for name, record in table.items()]
    if rows != expected or len(m.group(1).splitlines()) != len(expected):
        raise ValueError("native palette list does not match data")


def hx(color):
    return "0x" + color[1:].lower()


def terminal_values(record):
    dark = record["type"] == "dark"
    b30, b16 = record["base_30"], record["base_16"]
    bg, fg = (b30["one_bg"] if dark else b30["black"]), b30["white"]
    colors = [b16[key] for key in ("base08", "base0B", "base0A", "base0D", "base0E", "base0C")]
    ansi = [bg if dark else "#000000", *colors, fg, b16["base03"], *colors,
            "#FFFFFF" if dark else fg]
    return hx(bg), hx(fg), hx(b16["base02"]), ", ".join(map(hx, ansi))


def render(shared, native, source):
    validate_original(shared)
    combined = native_table(shared, native)
    native_list(combined, source)
    go = ["// Code generated from shared/themes/base46/themes.json; DO NOT EDIT.",
          "// TestCatalogMatchesThemesJSON keeps it in sync.", "", "package themes", "", "var catalog = []entry{"]
    swift = ["// GENERATED by ios-native/scripts/gen-terminal-schemes.py from",
             "// original shared Tori palettes. Do not edit.", "", "extension TerminalScheme {",
             "    static let base46: [TerminalScheme] = ["]
    kotlin = ["// GENERATED by ios-native/scripts/gen-terminal-schemes.py from",
              "// original shared Tori palettes. Do not edit.", "",
              "package me.yetone.alma.artifacts", "",
              "internal val terminalSchemesBase46: List<TerminalScheme> = listOf("]
    for name, record in shared.items():
        title = TITLES[name]
        dark = "true" if record["type"] == "dark" else "false"
        bg, fg, sel, ansi = terminal_values(record)
        go.append('\t{"%s", "%s", "%s"},' % (name, record["name"], record["type"]))
        swift.append('        TerminalScheme(id: "%s", title: "%s", isDark: %s, background: %s, foreground: %s, selection: %s,' % (name, title, dark, bg, fg, sel))
        swift.append('                       ansi: [%s]),' % ansi)
        kotlin.append('    TerminalScheme(id = "%s", title = "%s", isDark = %s, background = %s, foreground = %s, selection = %s,' % (name, title, dark, bg, fg, sel))
        kotlin.append('        ansi = listOf(%s)),' % ansi)
    go += ["}", ""]
    swift += ["    ]", "}", ""]
    kotlin += [")", ""]
    return {NATIVE: json.dumps(combined, indent=2, ensure_ascii=False) + "\n",
            GO: "\n".join(go), SWIFT: "\n".join(swift), KOTLIN: "\n".join(kotlin)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true", help="verify current tables without changing files")
    mode.add_argument("--write", action="store_true", help="regenerate only the local derived tables")
    args = parser.parse_args()
    try:
        outputs = render(read_table((ROOT / SHARED).read_text(encoding="utf-8")),
                         read_table((ROOT / NATIVE).read_text(encoding="utf-8")),
                         (ROOT / NATIVE_LIST).read_text(encoding="utf-8"))
        drift = [path for path, text in outputs.items()
                 if not (ROOT / path).is_file() or (ROOT / path).read_bytes() != text.encode("utf-8")]
        if args.check and drift:
            raise ValueError("derived palette table drift: " + ", ".join(drift))
        if args.write:
            for path in drift:
                (ROOT / path).write_bytes(outputs[path].encode("utf-8"))
    except (OSError, ValueError, TypeError, KeyError) as exc:
        parser.exit(1, "Tori palette verification failed: %s\n" % exc)
    print("Verified four original shared palettes, three original native-only presets and derived platform catalogs; former held records excluded.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
