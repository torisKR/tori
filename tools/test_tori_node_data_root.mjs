// The dormant pre-import data-root selection and actual shim path selector,
// exercised with fresh synthetic files only, not the application graph. The
// actual serve entry is blocked earlier (test_tori_node_background_preview).
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { stripTypeScriptTypes } from 'node:module';
import { runInNewContext } from 'node:vm';
import test from 'node:test';

import * as policy from '../electron/headless/preview-data-root.ts';
const entry = fs.readFileSync(new URL('../electron/headless/server-entry.ts', import.meta.url), 'utf8');
const shim = fs.readFileSync(new URL('../electron/headless/electron-shim.ts', import.meta.url), 'utf8');
const serveStart = entry.indexOf('async function serve(options: CliOptions)');
const rootStart = entry.indexOf('    const underGo =', serveStart);
const rootEnd = entry.indexOf('    if (stdinWatchdogRequested)', rootStart);
const stageGate = entry.indexOf('if (!TORI_REVIEWED_BACKEND_STAGE)', serveStart);
assert.ok(serveStart >= 0 && rootStart > serveStart && rootEnd > rootStart &&
    stageGate > serveStart && stageGate < rootStart &&
    entry.indexOf("await import('../server.js')", rootEnd) > rootEnd);
const servePrefix = stripTypeScriptTypes('async function dormantRootSelection(options: CliOptions) {\n' +
    entry.slice(rootStart, rootEnd) + '\nreturn process.env;\n}\ndormantRootSelection(options);');
const shimStart = shim.indexOf('function getDefaultUserDataPath(): string');
const shimEnd = shim.indexOf('// ---------------------------------------------------------------------------', shimStart);
assert.ok(shimStart >= 0 && shimEnd > shimStart);
const shimSelector = stripTypeScriptTypes(shim.slice(shimStart, shimEnd) + '\ngetDefaultUserDataPath();');

const rejected = /Tori source preview data directory denied/i;
function subjectEnv(root) {
    return { HOME: root, XDG_CONFIG_HOME: path.join(root, 'config'), XDG_DATA_HOME: path.join(root, 'data'), TORI_SOURCE_PREVIEW: '1' };
}
function fixture(t) {
    const dir = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'tori-node-root-')));
    t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
    const env = subjectEnv(dir);
    const expected = path.join(dir, 'config', 'Tori');
    return { dir, env, expected };
}
async function runServe(env, dataDir) {
    return await runInNewContext(servePrefix, {
        ...policy, process: { env, platform: 'linux', exit(code) { throw Error('exit ' + code); } },
        console: { error() {} }, path, options: { dataDir }, timeout: 1000,
    }, { timeout: 1000 });
}
function runShim(env, platform = 'linux') {
    return runInNewContext(shimSelector, {
        ...policy, process: { env, platform }, path, os: { homedir: () => env.HOME }, previewUserDataPath: undefined,
    }, { timeout: 1000 });
}

test('dormant root-selection block pins all three Node data environment selectors before importing the graph', async t => {
    const { env, expected } = fixture(t);
    env.ALMA_USER_DATA_DIR = expected;
    await runServe(env);
    assert.equal(env.TORI_DATA_DIR, expected);
    assert.equal(env.ALMA_DATA_DIR, expected);
    assert.equal(env.ALMA_USER_DATA_DIR, expected);
    assert.equal(fs.lstatSync(expected).mode & 0o7777, 0o700, 'startup creates only the private leaf');
});

test('actual shim preview data path agrees with native UserConfigDir rather than headless XDG_DATA_HOME', t => {
    const { env, expected } = fixture(t);
    assert.equal(runShim(env), expected);
});

for (const selector of ['cli', 'TORI_DATA_DIR', 'ALMA_DATA_DIR', 'alma_data_dir', 'ALMA_USER_DATA_DIR', 'alma_user_data_dir']) {
    test('dormant root-selection block rejects mismatched ' + selector + ' without writes', async t => {
        const { dir, env, expected } = fixture(t);
        const legacy = path.join(dir, 'Alma');
        fs.mkdirSync(legacy);
        fs.writeFileSync(path.join(legacy, 'sentinel'), 'original');
        if (selector !== 'cli') env[selector] = legacy;
        await assert.rejects(runServe(env, selector === 'cli' ? legacy : undefined), /exit 1|data directory denied/i);
        assert.equal(fs.existsSync(expected), false);
        assert.deepEqual(fs.readdirSync(legacy), ['sentinel']);
        assert.equal(fs.readFileSync(path.join(legacy, 'sentinel'), 'utf8'), 'original');
    });
}

test('matching selectors with case-folded names become the exact three canonical values', async t => {
    const { env, expected } = fixture(t);
    Object.assign(env, { tori_data_dir: expected, ALMA_DATA_DIR: expected, alma_user_data_dir: expected });
    await runServe(env, expected);
    assert.equal(env.TORI_DATA_DIR, expected);
    assert.equal(env.ALMA_DATA_DIR, expected);
    assert.equal(env.ALMA_USER_DATA_DIR, expected);
    assert.ok(!('tori_data_dir' in env));
    assert.ok(!('alma_user_data_dir' in env));
});

test('an exact CLI path cannot hide a mismatched environment path', async t => {
    const { env, expected } = fixture(t);
    env.TORI_DATA_DIR = expected + '-lookalike';
    await assert.rejects(runServe(env, expected), /exit 1/);
    assert.equal(fs.existsSync(expected), false);
});

for (const type of ['leaf-link', 'ancestor-link', 'dangling-link', 'ancestor-file', 'leaf-file', 'leaf-wide', 'legacy-base']) {
    test('dormant root-selection block refuses ' + type + ' even when selector spelling equals expected', async t => {
        const { dir, env, expected } = fixture(t);
        const legacy = path.join(dir, 'Alma');
        fs.mkdirSync(legacy);
        fs.writeFileSync(path.join(legacy, 'sentinel'), 'untouched');
        switch (type) {
            case 'leaf-link':
                fs.mkdirSync(path.dirname(expected));
                fs.symlinkSync(legacy, expected, 'dir');
                break;
            case 'ancestor-link':
                fs.symlinkSync(legacy, env.XDG_CONFIG_HOME, 'dir');
                break;
            case 'dangling-link':
                fs.mkdirSync(path.dirname(expected));
                fs.symlinkSync(path.join(legacy, 'missing'), expected, 'dir');
                break;
            case 'ancestor-file':
                fs.writeFileSync(env.XDG_CONFIG_HOME, 'untouched-parent');
                break;
            case 'leaf-file':
                fs.mkdirSync(path.dirname(expected));
                fs.writeFileSync(expected, 'untouched-leaf');
                break;
            case 'leaf-wide':
                fs.mkdirSync(expected, { recursive: true, mode: 0o755 });
                fs.chmodSync(expected, 0o755);
                break;
            case 'legacy-base':
                env.XDG_CONFIG_HOME = legacy;
                break;
        }
        const explicit = path.join(env.XDG_CONFIG_HOME, 'Tori');
        await assert.rejects(runServe(env, explicit), /exit 1/);
        assert.deepEqual(fs.readdirSync(legacy), ['sentinel']);
        assert.equal(fs.readFileSync(path.join(legacy, 'sentinel'), 'utf8'), 'untouched');
        if (type === 'leaf-wide') assert.equal(fs.statSync(expected).mode & 0o7777, 0o755);
        if (type === 'leaf-file') assert.equal(fs.readFileSync(expected, 'utf8'), 'untouched-leaf');
        if (type === 'ancestor-file') assert.equal(fs.readFileSync(env.XDG_CONFIG_HOME, 'utf8'), 'untouched-parent');
    });
}

for (const [name, spelling] of [
    ['traversal', dir => dir + '/one/../two'],
    ['repeated separator', dir => dir + '//two'],
    ['legacy dot segment', dir => path.join(dir, '.AlMa', 'config')],
    ['legacy app identity', dir => path.join(dir, 'COM.YETONE.ALMA', 'config')],
    ['legacy native segment', dir => path.join(dir, 'ALMA-native', 'config')],
]) {
    test('dormant root-selection block refuses ambiguous configured base ' + name, async t => {
        const { dir, env } = fixture(t);
        env.XDG_CONFIG_HOME = spelling(dir);
        await assert.rejects(runServe(env), /exit 1/);
        assert.deepEqual(fs.readdirSync(dir), []);
    });
}

test('root and ambiguous explicit spellings are denied without filesystem operations', t => {
    assert.throws(() => policy.previewDataRootPath({ XDG_CONFIG_HOME: '/' }, 'linux'), rejected);
    assert.throws(() => policy.previewDataRootPath({ XDG_CONFIG_HOME: 'relative' }, 'linux'), rejected);
    const { env, expected } = fixture(t);
    for (const raw of ['Tori', expected + '/', expected.toLowerCase(), expected + '/../Tori']) {
        assert.throws(() => policy.requirePreviewDataRoot(env, raw), rejected);
    }
    assert.equal(fs.existsSync(expected), false);
});

test('existing private Tori root is preserved; leaf owner must match effective uid, not real uid', async t => {
    const { env, expected } = fixture(t);
    fs.mkdirSync(expected, { recursive: true, mode: 0o700 });
    fs.writeFileSync(path.join(expected, 'sentinel'), 'original');
    const getuid = process.getuid;
    const geteuid = process.geteuid;
    try {
        process.getuid = () => geteuid() + 1;
        await runServe(env, expected);
        assert.equal(fs.readFileSync(path.join(expected, 'sentinel'), 'utf8'), 'original');
        process.getuid = getuid;
        process.geteuid = () => getuid() + 1;
        await assert.rejects(runServe(env, expected), /exit 1/);
    } finally {
        process.getuid = getuid;
        process.geteuid = geteuid;
    }
});

test('post-create inspection fails closed if the directory disappeared before reinspection', async t => {
    const { env, expected } = fixture(t);
    const mkdir = fs.mkdirSync;
    try {
        fs.mkdirSync = (...args) => {
            const result = mkdir(...args);
            if (args[0] === expected) fs.rmdirSync(expected);
            return result;
        };
        await assert.rejects(runServe(env, expected), /exit 1/);
        assert.equal(env.TORI_DATA_DIR, undefined);
    } finally {
        fs.mkdirSync = mkdir;
    }
});

test('Linux missing/empty XDG_CONFIG_HOME uses HOME/.config, never XDG_DATA_HOME', async t => {
    const { dir, env } = fixture(t);
    delete env.XDG_CONFIG_HOME;
    const expected = path.join(dir, '.config', 'Tori');
    await runServe(env);
    assert.equal(env.TORI_DATA_DIR, expected);
    assert.equal(fs.statSync(expected).mode & 0o7777, 0o700);
    assert.equal(fs.existsSync(path.join(dir, 'data')), false);
});

test('synthetic platform lexical defaults agree with native os.UserConfigDir', () => {
    assert.equal(policy.previewDataRootPath({ HOME: '/Users/example' }, 'darwin'), '/Users/example/Library/Application Support/Tori');
    assert.equal(policy.previewDataRootPath({ AppData: 'C:\\Users\\Example\\AppData\\Roaming' }, 'win32'), 'C:\\Users\\Example\\AppData\\Roaming\\Tori');
    assert.equal(policy.previewDataRootPath({ XDG_CONFIG_HOME: '/absolute/config', XDG_DATA_HOME: '/other' }, 'linux'), '/absolute/config/Tori');
});

for (const raw of ['', 'relative', 'C:\\', 'C:Users\\Example', 'C:/Users/Example', '\\\\server\\share', '\\\\?\\C:\\Example', 'C:\\Example\\..\\Legacy', 'C:\\Example\\Alma', 'C:\\Example\\ALMA-NATIVE', 'C:\\Example\\.~', 'C:\\EXAMPL~1', 'C:\\Example\\NUL.txt', 'C:\\Example\\LPT¹', 'C:\\Example\\name. ', 'C:\\Example:alt', 'C:\\Example\\a?b', 'C:\\Example\\']) {
    test('synthetic Windows lexical path denies unsafe config spelling ' + JSON.stringify(raw), () => {
        assert.throws(() => policy.previewDataRootPath({ APPDATA: raw }, 'win32'), rejected);
    });
}

test('Windows case-folded AppData aliases must agree', () => {
    const src = 'C:\\Users\\Example\\AppData';
    assert.equal(policy.previewDataRootPath({ APPDATA: src, AppData: src }, 'win32'), src + '\\Tori');
    assert.throws(() => policy.previewDataRootPath({ APPDATA: src, AppData: src + '2' }, 'win32'), rejected);
});

const { parseArgs } = await import('../electron/headless/cli.ts');
test('actual CLI parse refuses repeat --data-dir in preview, preserving ordinary nonpreview behavior', () => {
    const args = ['--data-dir=/synthetic/legacy', '--data-dir', '/synthetic/config/Tori'];
    assert.match(parseArgs(args, { TORI_SOURCE_PREVIEW: '1' }).error, /cannot be repeated/);
    assert.equal(parseArgs(args, {}).dataDir, '/synthetic/config/Tori');
    assert.equal(parseArgs(['--data-dir=/synthetic/config/Tori'], { TORI_SOURCE_PREVIEW: '1' }).dataDir, '/synthetic/config/Tori');
});

test('ordinary nonpreview shim keeps explicit and headless XDG_DATA_HOME paths', t => {
    const { env, expected } = fixture(t);
    delete env.TORI_SOURCE_PREVIEW;
    assert.equal(runShim(env), path.join(env.XDG_DATA_HOME, 'Tori'));
    env.ALMA_DATA_DIR = expected;
    assert.equal(runShim(env), expected);
});
