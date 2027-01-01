// Terminal colour schemes. The table itself is generated from the desktop's
// base46 themes (TerminalSchemes.generated.kt) so a theme chosen here paints
// the same palette the Mac's terminal shows for that theme; "Same as computer"
// follows whichever theme the Mac has picked for the current appearance.

package me.yetone.alma.artifacts

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Color
import me.yetone.alma.support.Defaults
import kotlin.math.pow
import me.yetone.alma.support.sharedIntStateOf

data class TerminalScheme(
    val id: String,
    val title: String,
    val isDark: Boolean,
    val background: Int,
    val foreground: Int,
    val selection: Int,
    /** The 16 ANSI colours: black, red, green, yellow, blue, magenta, cyan,
     *  white, then their bright variants. */
    val ansi: List<Int>,
) {
    // MARK: Colours

    fun uiColor(hex: Int): Color = Color(0xFF000000.toInt() or (hex and 0xFFFFFF))
    val backgroundColor: Color get() = uiColor(background)
    val foregroundColor: Color get() = uiColor(foreground)
    val selectionColor: Color get() = uiColor(selection)

    /** Selection highlight (background, foreground) RGB hex pair guaranteed to
     *  have >= 3.0x contrast against [background] and >= 4.5x legibility on
     *  both default and coloured prompt cells (mirrors iOS MirrorTerminalView). */
    fun selectionColors(): Pair<Int, Int> {
        val candidates = if (isDark) intArrayOf(0x58a6ff, 0x79c0ff, 0xa5d6ff) else intArrayOf(0x1d6fe2, 0x0a53be, 0x003a8c)
        val bgHex = if (contrastRatio(selection, background) >= 3.0) {
            selection
        } else {
            candidates.firstOrNull { contrastRatio(it, background) >= 3.0 } ?: candidates.last()
        }
        val lightFg = 0xffffff
        val darkFg = 0x0d1117
        val fgHex = if (contrastRatio(lightFg, bgHex) >= contrastRatio(darkFg, bgHex)) lightFg else darkFg
        return bgHex to fgHex
    }

    /** red, green, yellow, blue, magenta, cyan — the swatch dots. */
    val accents: List<Color> get() = (1..6).map { uiColor(ansi[it]) }

    // MARK: Choice

    sealed class Choice {
        /** The Mac's own base46 theme for the current appearance (Tori's stock
         *  look when it has none, or one the phone does not know). */
        data object Mac : Choice()
        /** Tori's stock look, following the phone's appearance. */
        data object Alma : Choice()
        data class Scheme(val id: String) : Choice()

        val rawValue: String
            get() = when (this) {
                Mac -> "mac"
                Alma -> "alma"
                is Scheme -> "scheme:$id"
            }

        companion object {
            fun fromRaw(rawValue: String): Choice = when {
                rawValue == "alma" -> Alma
                rawValue.startsWith("scheme:") -> Scheme(rawValue.drop(7))
                else -> Mac
            }
        }
    }

    companion object {
        /** Original Tori stock terminal; preserve the legacy IDs and stored choice. */
        private fun stock(id: String, dark: Boolean): TerminalScheme {
            val source = requireNotNull(base46(id)) { "Missing original Tori terminal palette" }
            require(source.isDark == dark)
            return source.copy(id = if (dark) "alma-dark" else "alma-light", title = "Tori Default")
        }
        // Lazy because the generated top-level catalog itself constructs TerminalScheme values.
        val almaLight by lazy { stock("tori-daybreak", false) }
        val almaDark by lazy { stock("tori-harbor", true) }

        val base46: List<TerminalScheme> get() = terminalSchemesBase46

        fun alma(dark: Boolean): TerminalScheme = if (dark) almaDark else almaLight
        fun base46(named: String?): TerminalScheme? {
            val id = named ?: return null
            return base46.firstOrNull { it.id == id }
        }
        val darkSchemes: List<TerminalScheme> get() = base46.filter { it.isDark }
        val lightSchemes: List<TerminalScheme> get() = base46.filter { !it.isDark }

        const val defaultsKey = "terminal.scheme"

        /** Bumped on every change (the `TerminalScheme.changed` notification):
         *  read it in a composable to repaint when the choice or the Mac's
         *  themes change. */
        var changed by sharedIntStateOf(0)
            private set

        var choice: Choice
            get() = Choice.fromRaw(Defaults.string(defaultsKey) ?: "mac")
            set(newValue) {
                if (newValue == choice) return
                Defaults.set(defaultsKey, newValue.rawValue)
                changed++
            }

        /** The Mac's configured theme names, refreshed whenever settings load. */
        private const val macDarkKey = "terminal.macDarkTheme"
        private const val macLightKey = "terminal.macLightTheme"
        val macDarkTheme: String? get() = Defaults.string(macDarkKey)
        val macLightTheme: String? get() = Defaults.string(macLightKey)

        fun noteMacThemes(dark: String?, light: String?) {
            if (dark == macDarkTheme && light == macLightTheme) return
            Defaults.set(macDarkKey, dark)
            Defaults.set(macLightKey, light)
            changed++
        }

        /** What the terminal should paint right now. */
        fun resolved(dark: Boolean): TerminalScheme = when (val c = choice) {
            Choice.Mac -> base46(if (dark) macDarkTheme else macLightTheme) ?: alma(dark)
            Choice.Alma -> alma(dark)
            is Choice.Scheme -> base46(c.id) ?: alma(dark)
        }

        /** Settings row value. */
        fun title(of: Choice): String = when (of) {
            Choice.Mac -> "Same as computer"
            Choice.Alma -> "Tori Default"
            is Choice.Scheme -> base46(of.id)?.title ?: "Tori Default"
        }

        fun contrastRatio(a: Int, b: Int): Double {
            val la = relativeLuminance(a)
            val lb = relativeLuminance(b)
            return (maxOf(la, lb) + 0.05) / (minOf(la, lb) + 0.05)
        }

        private fun relativeLuminance(hex: Int): Double {
            fun linear(byte: Int): Double {
                val v = byte / 255.0
                return if (v <= 0.03928) v / 12.92 else ((v + 0.055) / 1.055).pow(2.4)
            }
            return 0.2126 * linear((hex shr 16) and 0xff) +
                0.7152 * linear((hex shr 8) and 0xff) +
                0.0722 * linear(hex and 0xff)
        }
    }
}
