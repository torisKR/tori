'use strict';
// Independently authored fixture, only the verified source-built addon and
// locked JavaScript wrapper. No normal package resolver, file database,
// external extension, agent, account, app, provider, credential or network.
const assert = require('node:assert/strict');
const path = require('node:path');
assert.equal(process.platform, 'win32');
assert.equal(process.arch, 'x64');
assert.equal(process.version, 'v24.24.0');
assert.equal(process.versions.modules, '137');
assert.equal(process.versions.napi, '10');
const [wrapper, nativeBinding] = process.argv.slice(2);
assert.equal(process.argv.length, 4);
assert.ok(path.isAbsolute(wrapper) && path.isAbsolute(nativeBinding));
assert.ok(wrapper.endsWith(path.join('wrapper', 'lib', 'index.js')));
assert.ok(nativeBinding.endsWith(path.join('out', 'better_sqlite3.node')));
const Database = require(wrapper);
let db;
let proof;
try {
  // The exact production wrapper has a supported explicit nativeBinding
  // option. It does not follow the separate bindings package's lookup path.
  db = new Database(':memory:', { nativeBinding });
  assert.equal(db.memory, true);
  assert.equal(db.open, true);
  assert.equal(db.prepare('SELECT sqlite_version() AS version').get().version, '3.50.2');
  const databases = db.pragma('database_list');
  assert.ok(databases.some(row => row.name === 'main'));
  assert.ok(databases.every(row => row.file === '' || row.file === null));
  assert.equal(db.pragma('foreign_keys', { simple: true }), 1);
  assert.ok(db.pragma('compile_options').some(row => row.compile_options === 'ENABLE_FTS5'));
  db.exec('CREATE TABLE fixture(id INTEGER PRIMARY KEY, body TEXT NOT NULL); CREATE VIRTUAL TABLE fixture_fts USING fts5(body);');
  const insert = db.prepare('INSERT INTO fixture(body) VALUES (?)');
  const index = db.prepare('INSERT INTO fixture_fts(body) VALUES (?)');
  db.transaction(() => { insert.run('synthetic orchard'); index.run('synthetic orchard'); })();
  assert.equal(db.prepare('SELECT body FROM fixture WHERE id = ?').get(1).body, 'synthetic orchard');
  assert.equal(db.prepare('SELECT count(*) AS total FROM fixture_fts WHERE fixture_fts MATCH ?').get('orchard').total, 1);
  assert.throws(() => db.transaction(() => { insert.run('discarded test row'); throw new Error('fixture rollback'); })(), /fixture rollback/);
  assert.equal(db.prepare('SELECT count(*) AS total FROM fixture').get().total, 1);
  proof = {nodeVersion:'v24.24.0',moduleABI:137,napiVersion:10,sqliteVersion:'3.50.2',
    inMemoryOnly:true,explicitNativeBinding:true,fts5RoundTrip:true,transactionRollback:true,
    foreignKeysEnabled:true,actualAppRuntimeVerified:false,normalBindingResolutionVerified:false,releaseReady:false};
} finally {
  if (db && db.open) db.close();
}
assert.equal(db.open, false);
process.stdout.write(JSON.stringify(proof));
