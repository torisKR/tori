// Source-preview directory selection is intentionally narrower than the
// inherited headless server's arbitrary --data-dir override. Match native
// os.UserConfigDir()/Tori and validate before loading the server graph.
import fs from 'node:fs';
import path from 'node:path';

type Env = Record<string, string | undefined>;

export const PREVIEW_DATA_ROOT_ERROR = 'Tori source preview data directory denied';
const dataKeys = new Set(['TORI_DATA_DIR', 'ALMA_DATA_DIR', 'ALMA_USER_DATA_DIR']);
const legacySegments = new Set(['alma', '.alma', 'alma-native', 'com.yetone.alma']);

function deny(): never { throw new Error(PREVIEW_DATA_ROOT_ERROR); }

// Validate raw input before joining; cleaning could conceal traversal, a
// drive-relative path, or another spelling of an inherited Alma directory.
function requireCleanDirectory(raw: string | undefined, platform: NodeJS.Platform): string {
    if (!raw || /[\u0000-\u001f\u007f]/u.test(raw)) return deny();
    const windows = platform === 'win32';
    const p = windows ? path.win32 : path.posix;
    const root = p.parse(raw).root;
    if (!p.isAbsolute(raw) || raw === root || p.resolve(raw) !== raw) return deny();
    if (windows ? !/^[A-Za-z]:\\/u.test(raw) : raw.includes('\\')) return deny();
    for (const segment of raw.slice(root.length).split(p.sep)) {
        if (!segment || legacySegments.has(segment.toLowerCase())) return deny();
        // Keep this preview off UNC/device/ADS/DOS short or device aliases.
        if (windows && (/[<>:"|?*~\/]/u.test(segment) || /[. ]$/u.test(segment)
            || /^(?:CON|PRN|AUX|NUL|CLOCK\$|CONIN\$|CONOUT\$|COM[1-9¹²³]|LPT[1-9¹²³])(?:\.|$)/iu.test(segment))) return deny();
    }
    return raw;
}

function windowsAppData(env: Env): string | undefined {
    // The actual Windows environment is case-insensitive. Reject conflicting
    // aliases even on a synthetic/plain record used by offline tests.
    let selected: string | undefined;
    for (const name of Object.keys(env)) {
        const value = env[name];
        if (name.toUpperCase() !== 'APPDATA' || !value) continue;
        if (selected && selected !== value) return deny();
        selected = value;
    }
    return selected;
}

export function previewDataRootPath(env: Env, platform: NodeJS.Platform = process.platform): string {
    if (platform === 'win32') {
        return path.win32.join(requireCleanDirectory(windowsAppData(env), platform), 'Tori');
    }
    if (platform === 'darwin') {
        return path.posix.join(requireCleanDirectory(env.HOME, platform), 'Library', 'Application Support', 'Tori');
    }
    const base = env.XDG_CONFIG_HOME
        ? requireCleanDirectory(env.XDG_CONFIG_HOME, platform)
        : path.posix.join(requireCleanDirectory(env.HOME, platform), '.config');
    return path.posix.join(base, 'Tori');
}

function inspectDirectoryChain(dir: string, mustExist = false): void {
    const { root } = path.parse(dir);
    let current = root;
    for (const segment of ['', ...dir.slice(root.length).split(path.sep)]) {
        if (segment) current = path.join(current, segment);
        let stat: fs.Stats;
        try {
            stat = fs.lstatSync(current);
        } catch (err) {
            // A missing ancestor means its descendants cannot exist at this
            // instant. Any other metadata error is a closed gate.
            if (!mustExist && (err as NodeJS.ErrnoException).code === 'ENOENT' && current !== root) return;
            return deny();
        }
        if (stat.isSymbolicLink() || !stat.isDirectory()) return deny();
        try {
            // Windows junctions are exposed as symbolic links by lstat.
            // Additionally refuse a realpath redirect (but ordinary Windows
            // filesystem case normalization is not a redirect). Not every
            // reparse tag or mount type is exposed by Node's stat API.
            const actual = fs.realpathSync.native(current);
            if (process.platform === 'win32' ? actual.toLowerCase() !== current.toLowerCase() : actual !== current) return deny();
        } catch {
            return deny();
        }
        if (current === dir && process.platform !== 'win32'
            && ((stat.mode & 0o7777) !== 0o700 || typeof process.geteuid !== 'function' || stat.uid !== process.geteuid())) return deny();
    }
}

// Snapshot only: does not inspect descendants, hold directory handles or
// protect against concurrent path replacement, bind mounts, ACLs or every
// Windows reparse type. No directory creation on a failed selector check.
export function requirePreviewDataRoot(env: Env, explicit?: string): string {
    const expected = previewDataRootPath(env);
    if (explicit !== undefined && explicit !== expected) return deny();
    for (const key of Object.keys(env)) {
        const value = env[key];
        if (dataKeys.has(key.toUpperCase()) && value && value !== expected) return deny();
    }
    inspectDirectoryChain(expected);
    return expected;
}

export function configurePreviewDataRoot(env: Env, explicit?: string): string {
    const expected = requirePreviewDataRoot(env, explicit);
    try {
        fs.mkdirSync(expected, { recursive: true, mode: 0o700 });
    } catch {
        return deny();
    }
    // Recheck newly created components and exact private leaf permissions
    // before issuing any downstream read/write through inherited paths.
    inspectDirectoryChain(expected, true);
    for (const key of Object.keys(env)) {
        if (dataKeys.has(key.toUpperCase())) delete env[key];
    }
    for (const key of dataKeys) env[key] = expected;
    return expected;
}
