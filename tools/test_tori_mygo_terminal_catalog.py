"""Pure checks of the local original terminal catalog; no runtime or downloads."""

import copy
import runpy
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
G = runpy.run_path(str(ROOT / "tools/generate_tori_mygo_terminal_catalog.py"))


class MyGoTerminalCatalogTests(unittest.TestCase):
    def setUp(self):
        self.table = G["read_table"]((ROOT / G["SOURCE"]).read_text(encoding="utf-8"))

    def render(self):
        return G["render"](self.table)

    def test_exact_generated_bytes_and_original_roles(self):
        rendered = self.render()
        self.assertEqual(rendered.encode("utf-8"), (ROOT / G["OUTPUT"]).read_bytes())
        self.assertEqual(rendered.count("[22]uint32"), 4)
        self.assertIn("each individual theme belongs to the author", rendered)
        self.assertNotIn('{"Dracula"', rendered)
        for name, row in self.table.items():
            colors = G["terminal_values"](row)
            self.assertEqual(len(colors), 22)
            self.assertEqual(colors[4], colors[20], name)
            self.assertEqual(colors[16], colors[19], name)
            self.assertEqual(colors[16], colors[21], name)
            self.assertEqual(colors[17], colors[18], name)
            self.assertGreaterEqual(G["contrast"](colors[20], colors[21]), 4.5)

    def test_duplicate_rejected(self):
        with self.assertRaisesRegex(ValueError, "duplicate JSON key"):
            G["read_table"]('{"a":{"b":1,"b":2}}')

    def test_legacy_id_rejected(self):
        self.table["dracula"] = copy.deepcopy(self.table["tori-harbor"])
        with self.assertRaisesRegex(ValueError, "IDs"):
            self.render()

    def test_incomplete_role_rejected(self):
        del self.table["tori-orbit"]["base_16"]["base08"]
        with self.assertRaisesRegex(ValueError, "incomplete"):
            self.render()

    def test_invalid_hex_rejected(self):
        self.table["tori-glacier"]["base_30"]["white"] = "#123"
        with self.assertRaisesRegex(ValueError, "invalid palette"):
            self.render()

    def test_wrong_mode_rejected(self):
        self.table["tori-harbor"]["type"] = "light"
        with self.assertRaisesRegex(ValueError, "metadata"):
            self.render()

    def test_low_contrast_rejected(self):
        row = self.table["tori-daybreak"]
        row["base_16"]["base0D"] = row["base_30"]["black"]
        with self.assertRaisesRegex(ValueError, "contrast"):
            self.render()

    def test_legacy_fetch_not_available(self):
        root = ROOT / "desktop-native/third_party/mygo/plugins/terminal/internal/libbuild"
        wrapper = (root / "themes.go").read_text(encoding="utf-8")
        main = (root / "main.go").read_text(encoding="utf-8")
        self.assertNotIn('"net/http"', wrapper)
        self.assertNotIn("fetch(", wrapper)
        self.assertIn('exec.Command("python3", script, "--write")', wrapper)
        self.assertIn('"generate_tori_mygo_terminal_catalog.py"', wrapper)
        self.assertEqual(main.count("writeThemes("), 1)
        self.assertIn("if *themes {\n\t\twriteThemes(*src)\n\t\treturn\n\t}", main)


if __name__ == "__main__":
    unittest.main()
