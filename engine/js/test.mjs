import assert from 'node:assert/strict';
import fs from 'node:fs';
import { parseProfile } from './profile-parser.mjs';
import { decodeSF1, decodeSPX1, encodeSF1, LEGACY_SPX1_PREFIX } from './spx1.mjs';

// 1. JS SF1 round-trip
const sample = {
  v: 1,
  ts: 1798700000,
  eng: 'wowsims-forever@test',
  cls: 'WARRIOR',
  spec: 'fury',
  dps: 842.5,
  ref: 'ap',
  caps: { meleeHit: 8, spellHit: 17, curHit: 6, hitNeeded: 2 },
  w: { str: 2.15, agi: 1.62, ap: 1, hit: 4.85, crit: 2.21, mhDps: 12.4 },
  up: [{
    id: 17068,
    n: 'Deathbringer',
    slot: 14,
    dps: 879.2,
    pct: 4.36,
    err: 0.24,
    tie: 1,
    cat: 'raids',
    src: "Onyxia's Lair · Onyxia",
    u: true,
  }],
};
const enc = encodeSF1(sample);
assert.ok(enc.startsWith('SF1:'));
assert.ok(!enc.includes('='));
const dec = decodeSF1(enc);
assert.deepEqual(dec, sample);

// 1b. Legacy SPX1 prefix backwards-compat
const legacyEnc = LEGACY_SPX1_PREFIX + enc.slice('SF1:'.length);
assert.deepEqual(decodeSPX1(legacyEnc), sample);

// 2. Profile parser tests (JSON & SimC-Forever)
const jsonProf = parseProfile(fs.readFileSync(new URL('../testdata/fury_sample.json', import.meta.url), 'utf8'));
assert.equal(jsonProf.class, 'warrior');
assert.equal(jsonProf.spec, 'fury');
assert.ok(jsonProf.bags.length >= 3);

const simcProf = parseProfile(fs.readFileSync(new URL('../testdata/fury_sample.simc', import.meta.url), 'utf8'));
assert.equal(simcProf.class, 'warrior');
assert.equal(simcProf.spec, 'fury');
assert.equal(simcProf.gear.items[0].id, 12640);
assert.ok(simcProf.bags.length >= 3);

// 3. Optional cross-language check against Go engine output if passed on argv
const sfArg = process.argv[2];
if (sfArg) {
  assert.ok(sfArg.startsWith('SF1:') || sfArg.startsWith('SPX1:'), 'Expected SF1: or SPX1: prefix');
  const goPayload = decodeSF1(sfArg);
  assert.equal(goPayload.v, 1);
  assert.equal(goPayload.cls, 'WARRIOR');
  assert.ok(goPayload.dps > 0);
  assert.ok(goPayload.w.ap === 1);
  if (goPayload.up?.length) {
    assert.ok(goPayload.up[0].n, 'Expected upgrade item name (n) in SF1 payload');
    assert.ok(goPayload.up[0].cat, 'Expected upgrade category (cat) in SF1 payload');
    assert.ok(goPayload.up[0].src, 'Expected upgrade source (src) in SF1 payload');
  }
  console.log('Cross-language Go -> JS SF1 decode OK:', goPayload.cls, goPayload.spec, `dps=${goPayload.dps}`, `upgrades=${goPayload.up?.length || 0}`);
}

console.log('All JS SF1/SPX1 & profile-parser tests passed!');
