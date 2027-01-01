import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const root = new URL('../', import.meta.url);
const read = path => readFileSync(new URL(path, root), 'utf8');

const pins = [
  {
    name: '@ai-sdk/provider-utils',
    version: '5.0.10',
    snapshot: '5.0.10(zod@4.3.5)',
    integrity: 'sha512-uPyec0+85dwxZYXtb8qe8gCjhjDfxP4LCDo/uRQS/iG+FIgYbHPRhr/ys281udG90bTaE18+5cxWraYaf8oHCw==',
  },
  {
    name: '@mixmark-io/domino',
    version: '2.2.0',
    snapshot: '2.2.0',
    integrity: 'sha512-Y28PR25bHXUg88kCV7nivXrP2Nj2RueZ3/l/jdx6J9f8J4nsEGcgX0Qe6lt7Pa+J79+kPiJU3LguR6O/6zrLOw==',
  },
];

function assertDirectPins(packageText, lockText) {
  const pkg = JSON.parse(packageText);
  const [importer, rest] = lockText.split('\npackages:\n');
  assert.ok(rest && importer.includes('\nimporters:\n\n  .:\n    dependencies:\n'));
  const [packages, snapshots] = rest.split('\nsnapshots:\n');
  assert.ok(snapshots);
  for (const {name,version,snapshot,integrity} of pins) {
    assert.equal(pkg.dependencies[name], version, 'missing reviewed direct version: ' + name);
    const entry = "      '" + name + "':\n        specifier: " + version + "\n        version: " + snapshot + "\n";
    assert.equal(importer.split(entry).length, 2, 'unexpected or missing root peer snapshot: ' + name);
    const integrityEntry = "  '" + name + '@' + version + "':\n    resolution: {integrity: " + integrity + '}';
    assert.ok(packages.includes(integrityEntry), 'unexpected locked archive integrity: ' + name);
    const snapshotHeader = "  '" + name + '@' + snapshot + "':";
    assert.equal(snapshots.split(snapshotHeader).length, 2, 'unexpected or missing exact snapshot: ' + name);
  }
  assert.ok(!Object.hasOwn(pkg.dependencies, '@botiverse/raft-sdk'));
  assert.ok(!lockText.includes('@botiverse/raft-sdk'));
}

test('direct runtime roots use reviewed exact package pins and existing lock snapshots', () => {
  assertDirectPins(read('package.json'), read('pnpm-lock.yaml'));
});

test('wrong provider peer or missing direct dependency is refused', () => {
  const p = read('package.json');
  const l = read('pnpm-lock.yaml');
  assert.throws(() => assertDirectPins(p.replace('"@mixmark-io/domino": "2.2.0",', ''), l));
  assert.throws(() => assertDirectPins(p, l.replace(
    "      '@ai-sdk/provider-utils':\n        specifier: 5.0.10\n        version: 5.0.10(zod@4.3.5)",
    "      '@ai-sdk/provider-utils':\n        specifier: 5.0.10\n        version: 5.0.10(zod@3.25.76)")));
});
