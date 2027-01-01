// Synthetic review image only. No path SQLite open, addon, application,
// service, user database, or mutation of emitted bytes.
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { DatabaseSync } from 'node:sqlite';

const chunks = [];
let size = 0;
for await (const c of process.stdin) {
  size += c.length;
  assert(size <= 24 * 1024 * 1024, 'bounded synthetic fixture');
  chunks.push(c);
}
const fixture = JSON.parse(Buffer.concat(chunks).toString('utf8'));
const image = Buffer.from(fixture.image, 'base64');
assert(image.length > 0 && image.length <= 16 * 1024 * 1024);
assert.equal(createHash('sha256').update(image).digest('hex'), fixture.sha256);

const actual = new DatabaseSync(':memory:');
const reference = new DatabaseSync(':memory:');
try {
  actual.deserialize(image);
  for (const d of [actual, reference]) {
    d.exec('PRAGMA temp_store=MEMORY; PRAGMA foreign_keys=ON');
    assert.equal(d.prepare('PRAGMA temp_store').get().temp_store, 2);
    assert.equal(d.prepare('PRAGMA foreign_keys').get().foreign_keys, 1);
  }
  for (const statement of fixture.statements) {
    if (statement.args.length) reference.prepare(statement.sql).run(...statement.args);
    else reference.exec(statement.sql); // reviewed multi-statement reference constants
  }
  const catalog = d => d.prepare("SELECT type,name,tbl_name,coalesce(sql,'') AS sql FROM main.sqlite_schema ORDER BY type,name").all();
  const expected = catalog(reference);
  assert.equal(JSON.stringify(catalog(actual)), JSON.stringify(expected), "exact detached catalog differs");
  const count = type => expected.filter(r => r.type === type && !r.name.startsWith('sqlite_')).length;
  assert.equal(count('table'), 88);
  assert.equal(count('index'), 132);
  assert.equal(count('trigger'), 8);
  for (const row of expected) {
    if (row.type !== 'table' || row.name.startsWith('messages_fts') ||
        ['tori_database_identity', 'fts_metadata'].includes(row.name)) continue;
    assert.match(row.name, /^[a-z][a-z0-9_]*$/);
    assert.equal(actual.prepare('SELECT 1 FROM main."' + row.name + '" LIMIT 1').get(), undefined);
  }
  for (const name of ['tori_database_identity','fts_metadata']) {
    const rows = d => d.prepare('SELECT key,value FROM main.' + name + ' ORDER BY key').all();
    assert.deepEqual(rows(actual), rows(reference));
  }
  assert.equal(actual.prepare("SELECT value FROM fts_metadata WHERE key='tori_message_fts_generation'").get().value, 'ordinary80-fts-core-candidate');
  assert.equal(actual.prepare("SELECT value FROM tori_database_identity WHERE key='memory_state'").get().value, 'vector-required-unavailable');
  for (const name of ['messages_fts','messages_fts_content','messages_fts_docsize','messages_fts_idx']) {
    assert.equal(actual.prepare('SELECT 1 FROM main.' + name + ' LIMIT 1').get(), undefined);
  }
  for (const name of ['messages_fts_data','messages_fts_config']) {
    const rows = d => d.prepare('SELECT * FROM main.' + name + ' ORDER BY 1').all();
    assert.deepEqual(rows(actual), rows(reference));
  }
  assert.equal(actual.prepare('PRAGMA integrity_check(1)').get().integrity_check, 'ok');
  assert.equal(actual.prepare('PRAGMA foreign_key_check').all().length, 0);
  const v = actual.prepare('SELECT sqlite_version() AS version').get().version;
  assert.equal(createHash('sha256').update(image).digest('hex'), fixture.sha256);
  console.log(JSON.stringify({status:'detached-review-only',sqlite:v,bytes:image.length,sha256:fixture.sha256,tables:88,indexes:132,triggers:8,readyForApp:false}));
} finally {
  actual.close();
  reference.close();
}
