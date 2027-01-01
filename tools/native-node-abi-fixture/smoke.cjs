'use strict';
// Only the two newly compiled original fixtures are loaded by absolute path.
const assert = require('node:assert/strict');
const path = require('node:path');
const [target, napiPath, v8Path] = process.argv.slice(2);
assert.equal(process.argv.length, 5);
assert.ok(path.isAbsolute(napiPath) && path.isAbsolute(v8Path));
assert.equal(process.version, 'v24.24.0');
assert.equal(process.versions.modules, '137');
assert.equal(process.versions.napi, '10');
assert.deepEqual([process.platform, process.arch],
  target === 'macos-arm64' ? ['darwin', 'arm64'] : ['win32', 'x64']);
const napi = require(napiPath);
const v8 = require(v8Path);
assert.equal(napi.moduleABI, 137);
assert.equal(napi.napiVersion, 10);
assert.equal(v8.moduleABI, 137);
for (const fixture of [napi, v8]) {
  assert.equal(fixture.roundTrip(25), 42);
  assert.equal(fixture.roundTrip(-17), 0);
  assert.throws(() => fixture.roundTrip('invalid'));
}
console.log(JSON.stringify({target, nodeVersion: process.version, moduleABI: Number(process.versions.modules),
  napiVersion: Number(process.versions.napi), syntheticNapiRoundTrip: 42, syntheticV8RoundTrip: 42,
  actualAppRuntimeVerified: false, releaseReady: false}));
