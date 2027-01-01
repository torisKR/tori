import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

// The old upstream launcher picked installed/downloaded Alma server copies,
// marked failed versions, and supervised/restarted children. Those are
// disabled in Tori source preview, not a supported installation or update
// path. Test the actual source boundary using only a synthetic guard copy.
const LAUNCHER = path.join(path.dirname(fileURLToPath(import.meta.url)), 'alma-server-launcher.sh');
const MESSAGE = 'Tori source preview: legacy Alma server launcher is disabled.';
const BODY_PREFIX = '#|';
const PREFIX = [
    `command printf '%s\\n' '${MESSAGE}' >&2`,
    'command exit 2',
    "case 'tori-preview-disabled' in",
    "    'legacy-alma-body-unreachable')",
];

const SUFFIX = ['        ;;', 'esac'];

function reviewedPrefix() {
    const raw = fs.readFileSync(LAUNCHER, 'utf8');
    expect(raw.startsWith('#!/bin/sh -p\n')).toBe(true);
    const lines = raw.trimEnd().split(/\r?\n/);
    while (lines.length && (!lines[0].trim() || lines[0].trimStart().startsWith('#'))) lines.shift();
    expect(lines.slice(0, PREFIX.length)).toEqual(PREFIX);
    expect(lines.slice(-SUFFIX.length)).toEqual(SUFFIX);
    expect(lines.slice(PREFIX.length, -SUFFIX.length).every(line => line.startsWith(BODY_PREFIX))).toBe(true);
    return lines.slice(0, PREFIX.length).join('\n') + '\n';
}

describe('Tori source-preview legacy server launcher refusal', () => {
    it('refuses before any legacy path, downloaded version or child resolution', () => {
        reviewedPrefix();
    });

    for (const supervised of ['', '1']) {
        it.skipIf(process.platform === 'win32')(`refuses the synthetic entry (supervised=${supervised || 'unset'})`, () => {
            const prefix = reviewedPrefix();
            const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'tori-launcher-refusal-'));
            try {
                const legacy = path.join(tmp, 'legacy-data');
                const version = path.join(legacy, 'server', 'versions', '0.4.1200', 'VERSION');
                const sentinel = path.join(tmp, 'legacy-child-ran');
                fs.mkdirSync(path.dirname(version), { recursive: true });
                fs.writeFileSync(version, 'synthetic downloaded version\n');
                const fixture = path.join(tmp, 'guard.sh');
                // Never execute the retained real launcher body.
                fs.writeFileSync(fixture, prefix + BODY_PREFIX + 'printf "legacy child ran\\n" > "$SENTINEL"\n' + SUFFIX.join('\n') + '\n');
                const child = spawnSync('/bin/sh', [fixture, 'serve', '--data-dir', legacy], {
                    cwd: tmp,
                    env: {
                        PATH: '/nonexistent',
                        HOME: tmp,
                        XDG_DATA_HOME: tmp,
                        ALMA_DATA_DIR: legacy,
                        ALMA_SERVER_SUPERVISED: supervised,
                        ALMA_SERVER_HOME: legacy,
                        ALMA_GO_SERVER: '0',
                        SENTINEL: sentinel,
                    },
                    encoding: 'utf8',
                    timeout: 2000,
                });
                expect(child.error).toBeUndefined();
                expect(child.status).toBe(2);
                expect(child.stderr).toBe(MESSAGE + '\n');
                expect(child.stdout).toBe('');
                expect(fs.existsSync(sentinel)).toBe(false);
                expect(fs.readFileSync(version, 'utf8')).toBe('synthetic downloaded version\n');
            } finally {
                fs.rmSync(tmp, { recursive: true, force: true });
            }
        });
    }
});
