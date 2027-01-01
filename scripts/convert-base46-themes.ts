// The historical floating upstream converter is retired in Tori.
// Generate only from the original local palette table:
// python3 ios-native/scripts/gen-terminal-schemes.py --write
console.error("Tori no longer downloads upstream theme palettes. Use the local generator documented in docs/theme-licenses/NOTICE.md.");
process.exitCode = 1;
