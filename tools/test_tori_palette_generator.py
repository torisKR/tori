"""Offline generator invariants and mutation tests; no app or backend launch."""
import copy
import runpy
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
G = runpy.run_path(str(ROOT / "ios-native/scripts/gen-terminal-schemes.py"))


class PaletteGeneratorTests(unittest.TestCase):
    def setUp(self):
        self.shared = G["read_table"]((ROOT / G["SHARED"]).read_text(encoding="utf-8"))
        self.native = G["read_table"]((ROOT / G["NATIVE"]).read_text(encoding="utf-8"))
        self.source = (ROOT / G["NATIVE_LIST"]).read_text(encoding="utf-8")

    def render(self):
        return G["render"](self.shared, self.native, self.source)

    def test_actual_generated_bytes(self):
        outputs = self.render()
        self.assertEqual(set(outputs), {G["NATIVE"], G["GO"], G["SWIFT"], G["KOTLIN"]})
        for path, text in outputs.items():
            self.assertEqual((ROOT / path).read_bytes(), text.encode("utf-8"), path)
        for record in self.shared.values():
            bg, fg, _, ansi = G["terminal_values"](record)
            self.assertEqual(len(ansi.split(", ")), 16)
            self.assertGreaterEqual(G["contrast"]("#" + fg[2:], "#" + bg[2:]), 4.5)

    def test_duplicate_key(self):
        with self.assertRaises(ValueError):
            G["read_table"]('{"a":1,"a":2}')

    def test_missing_role(self):
        del self.shared["tori-harbor"]["base_16"]["base08"]
        with self.assertRaisesRegex(ValueError, "incomplete"):
            self.render()

    def test_invalid_hex(self):
        self.shared["tori-orbit"]["base_30"]["white"] = "#FFF"
        with self.assertRaisesRegex(ValueError, "invalid palette colors"):
            self.render()

    def test_wrong_mode(self):
        self.shared["tori-daybreak"]["type"] = "dark"
        with self.assertRaisesRegex(ValueError, "metadata"):
            self.render()

    def test_low_contrast(self):
        row = self.shared["tori-harbor"]["base_30"]
        row["white"] = row["one_bg"]
        with self.assertRaisesRegex(ValueError, "contrast"):
            self.render()

    def test_removed_ordinary_id_not_reintroduced(self):
        self.native["nord"] = copy.deepcopy(self.native["tori-harbor"])
        with self.assertRaisesRegex(ValueError, "unexpected native"):
            self.render()

    def test_held_records_absent_from_actual_native_catalog(self):
        self.assertEqual(self.native, self.shared)
        self.assertEqual(list(self.native), list(self.shared))

    def test_held_special_reintroduction_rejected(self):
        for theme in ("poi-light", "poi-machine", "poi-samaritan", "win98", "winxp", "longhorn", "longhorn-dark"):
            with self.subTest(theme=theme):
                old = self.native.copy()
                self.native[theme] = copy.deepcopy(self.shared["tori-harbor"])
                try:
                    with self.assertRaisesRegex(ValueError, "unexpected native"):
                        self.render()
                finally:
                    self.native = old

    def test_held_verbatim_visual_sources_absent(self):
        root = ROOT / "desktop-native/internal/app"
        for filename in ("lz_winxp_tiles_gen.go", "z6r_svg.go"):
            # These files formerly held the original CSS's verbatim SVGs.
            with self.subTest(filename=filename):
                path = root / filename
                self.assertNotIn("<svg", path.read_text(encoding="utf-8") if path.exists() else "")
        doc = (root / "bp_genui_doc_gen.go").read_text(encoding="utf-8")
        for name in ("bpgWin98CSS", "bpgWinXPCSS", "bpgLonghornCSS", "bpgLonghornDarkCSS"):
            self.assertNotIn(f"var {name} = `", doc)

    def test_legacy_chrome_selection_and_minesweeper_hook_excluded(self):
        root = ROOT / "desktop-native/internal/app"
        editor = (root / "settings_themeconfig_editor.go").read_text(encoding="utf-8")
        for choice in ("win98·", "winxp·", "longhorn·", "longhorn-dark·"):
            self.assertNotIn(choice, editor)
        palette = (root / "palette_i18n.go").read_text(encoding="utf-8")
        self.assertIn("func (a *App) palRetro(dark bool) bool { return false }", palette)
        mine = (root / "gwmine_minesweeper.go").read_text(encoding="utf-8")
        self.assertNotIn('palHooks["open-minesweeper"] =', mine)

    def test_native_picker_order_or_type_drift(self):
        self.source = self.source.replace(
            '{"tori-harbor", "Tori Harbor", "dark"}',
            '{"tori-harbor", "Tori Harbor", "light"}',
        )
        with self.assertRaisesRegex(ValueError, "native palette list"):
            self.render()


if __name__ == "__main__":
    unittest.main()
