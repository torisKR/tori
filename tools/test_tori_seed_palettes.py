"""Source-only policy checks for the remaining native palette seed paths."""
import json
import re
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
NATIVE = ROOT / "desktop-native/internal/app"
THEMES = json.loads((ROOT / "shared/themes/base46/themes.json").read_text())
DATA = (NATIVE / "settings_themeconfig_data.go").read_text()


class ToriSeedSourceTests(unittest.TestCase):
    def test_no_inherited_seed_payloads_or_anchor(self):
        block = DATA.split("func tcGenerate(", 1)[1].split("// ---- color-groups-config.ts", 1)[0].lower()
        for token in ("#abb2bf", "#282c34", "#e06c75", "#c678dd", "#81a1c1",
                      "#1a1b26", "#2e3440", "#272822", "#e0def4", "#a7c080"):
            self.assertNotIn(token, block)
        for token in ('"nord", "nord"', '"monokai", "monokai"'):
            self.assertNotIn(token, block)

    def test_share_initial_surface_uses_original_mode_roles(self):
        source = (NATIVE / "qw_share.go").read_text()
        self.assertNotIn("light-dark(#ffffff, #282c34)", source)
        self.assertIn('tcThemes["tori-daybreak"].Base30["black"]', source)
        self.assertIn('tcThemes["tori-harbor"].Base30["one_bg"]', source)

    def test_adaptive_launcher_colors_match_original_modes_only(self):
        xml = ET.parse(ROOT / "android-native/app/src/main/res/values/colors.xml")
        values = {e.attrib["name"]:e.text for e in xml.getroot().findall("color")}
        self.assertEqual(values["ic_launcher_background"], THEMES["tori-daybreak"]["base_30"]["black"])
        self.assertEqual(values["ic_launcher_dark_background"], THEMES["tori-harbor"]["base_30"]["one_bg"])
        # The generic launch/widget colors are unrelated; leave them alone.
        self.assertEqual(values["launch_background"], "#FFFFFF")
        self.assertEqual(values["widget_bg"], "#FFFFFF")


if __name__ == "__main__":
    unittest.main()
