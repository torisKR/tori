"""Source-only parity for original Tori syntax and terminal default inputs."""
import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TABLE = json.loads((ROOT / "shared/themes/base46/themes.json").read_text())
DARK = TABLE["tori-harbor"]["base_16"]
LIGHT = TABLE["tori-daybreak"]["base_16"]
ROLES = {
    "base": "base05", "comment": "base03", "keyword": "base0E",
    "string": "base0B", "number": "base09", "type": "base0A",
    "funcName": "base0D", "attr": "base09", "added": "base0B",
    "removed": "base08", "hunk": "base0D",
}


def luminance(color):
    channels = [int(color[i:i+2], 16) / 255 for i in (1, 3, 5)]
    return sum(w * (v / 12.92 if v <= .04045 else ((v + .055) / 1.055) ** 2.4)
               for w, v in zip((.2126, .7152, .0722), channels))


def contrast(a, b):
    lo, hi = sorted((luminance(a), luminance(b)))
    return (hi + .05) / (lo + .05)


class ToriDefaultPalettes(unittest.TestCase):
    def text(self, rel):
        return (ROOT / rel).read_text()

    def test_swift_syntax_roles_match_original(self):
        source = self.text("ios-native/Alma/Markdown/NativeHighlighter.swift")
        for mode, table in (("dark", DARK), ("light", LIGHT)):
            with self.subTest(mode=mode):
                block = re.search(r"static let " + mode + r" = Palette\((.*?)\n\s*\)", source, re.S)
                self.assertIsNotNone(block)
                colors = dict(re.findall(r"(\w+): UIColor\(hex: 0x([0-9a-fA-F]{6})\)", block.group(1)))
                self.assertEqual({k: "#" + v.upper() for k, v in colors.items()},
                                 {k: table[role] for k, role in ROLES.items()})

    def test_android_syntax_roles_match_original(self):
        source = self.text("android-native/app/src/main/java/me/yetone/alma/markdown/MarkdownBlocks.kt")
        roles = {"base": "base05", "comment": "base03", "keyword": "base0E", "string": "base0B",
                 "number": "base09", "type": "base0A", "funcName": "base0D", "attr": "base09",
                 "variable": "base08", "escape": "base0C"}
        for name, table in (("toriHarbor", DARK), ("toriDaybreak", LIGHT)):
            with self.subTest(name=name):
                block = re.search(r"private val " + name + r" = toriSyntaxPalette\((.*?)\n\s*\)", source, re.S)
                self.assertIsNotNone(block)
                colors = dict(re.findall(r"(\w+) = 0x([0-9a-fA-F]{6})", block.group(1)))
                self.assertEqual({k: "#" + v.upper() for k, v in colors.items()},
                                 {k: table[role] for k, role in roles.items()})
        self.assertNotIn("atomOneDark", source)
        self.assertNotIn("private val xcode", source)

    def test_terminal_defaults_reference_generated_original_modes(self):
        swift = self.text("ios-native/Alma/Artifacts/TerminalScheme.swift")
        kotlin = self.text("android-native/app/src/main/java/me/yetone/alma/artifacts/TerminalScheme.kt")
        for source in (swift, kotlin):
            self.assertRegex(source, r"almaLight\s*(?:=|by lazy\s*\{)\s*stock\(.*?tori-daybreak")
            self.assertRegex(source, r"almaDark\s*(?:=|by lazy\s*\{)\s*stock\(.*?tori-harbor")
            self.assertNotIn("0xe45649", source.lower())
            self.assertNotIn("0x282c34", source.lower())

    def test_no_legacy_default_color_loading_on_named_native_paths(self):
        for path in ("desktop-native/internal/app/w2_mdtheme.go",
                     "desktop-native/internal/app/e1_term.go",
                     "desktop-native/internal/app/artifacts_term_view.go",
                     "desktop-native/internal/app/artifacts_files_code.go",
                     "desktop-native/internal/app/mainpane.go"):
            source = self.text(path).lower()
            for old in ("#abb2bf", "#e06c75", "#e45649", "#c678dd", "#3a3c42", "#c8cad0"):
                self.assertNotIn(old, source, path)
        swift = self.text("ios-native/Alma/Markdown/MarkdownBlocks.swift")
        self.assertNotIn('setTheme(to: "atom-one-dark")', swift)
        self.assertNotIn('setTheme(to: "xcode")', swift)

    def test_original_text_contrast_on_default_code_surfaces(self):
        # Stock light/dark Markdown code surfaces remain independent of the
        # syntax palette; include Soft Dark and the generated palette base.
        for palette, backgrounds in ((DARK, ("#1F1F23", "#26262B", DARK["base00"], DARK["base01"])),
                                     (LIGHT, ("#F9F9FB", LIGHT["base00"], LIGHT["base01"]))):
            for role in ("base03", "base05", "base08", "base09", "base0A", "base0B", "base0C", "base0D", "base0E"):
                for bg in backgrounds:
                    self.assertGreaterEqual(contrast(palette[role], bg), 4.5, (role, palette[role], bg))


if __name__ == "__main__":
    unittest.main()
