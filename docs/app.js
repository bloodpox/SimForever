import { parseProfile } from './lib/profile-parser.js';

const SLOT_NAMES = [
  'Head', 'Neck', 'Shoulder', 'Back', 'Chest', 'Wrist', 'Hands', 'Waist', 'Legs',
  'Feet', 'Finger 1', 'Finger 2', 'Trinket 1', 'Trinket 2', 'Main Hand', 'Off Hand', 'Ranged',
];

const CLASS_COLORS = {
  warrior: '#C69B6D',
  paladin: '#F48CBA',
  hunter: '#AAD372',
  rogue: '#FFF468',
  priest: '#FFFFFF',
  shaman: '#0070DD',
  mage: '#3FC7EB',
  warlock: '#8788EE',
  druid: '#FF7C0A',
};

const STAT_LABELS = {
  str: 'Strength',
  agi: 'Agility',
  sta: 'Stamina',
  int: 'Intellect',
  spi: 'Spirit',
  ap: 'Attack Power',
  rap: 'Ranged AP',
  fap: 'Feral AP',
  sp: 'Spell Power',
  heal: 'Healing Power',
  arc: 'Arcane SP',
  fir: 'Fire SP',
  fro: 'Frost SP',
  hol: 'Holy SP',
  nat: 'Nature SP',
  sha: 'Shadow SP',
  pierce: 'Spell Piercing',
  hit: 'Hit Rating',
  crit: 'Crit Rating',
  haste: 'Haste Rating',
  arp: 'Armor Pen',
  exp: 'Expertise',
  mp5: 'MP5',
  mhDps: 'Main Hand DPS',
  ohDps: 'Off Hand DPS',
  rngDps: 'Ranged DPS',
};

const SPEC_LABELS = {
  fury: 'Fury',
  arms: 'Arms',
  protwarrior: 'Protection',
  fire: 'Fire',
  arcane: 'Arcane',
  frost: 'Frost',
  combat: 'Combat',
  assassination: 'Assassination',
  subtlety: 'Subtlety',
  destruction: 'Destruction',
  affliction: 'Affliction',
  demonology: 'Demonology',
  bm: 'Beast Mastery',
  mm: 'Marksmanship',
  sv: 'Survival',
  balance: 'Balance',
  feralcat: 'Feral Cat',
  feralbear: 'Feral Bear',
  shadow: 'Shadow',
  retribution: 'Retribution',
  protpaladin: 'Protection',
  enhancement: 'Enhancement',
  elemental: 'Elemental',
};

const SOURCE_LABELS = {
  raids: 'Raids',
  dungeons: 'Dungeons',
  quests: 'Quests',
  rep: 'Reputation',
  pvp: 'PvP',
  crafted: 'Crafted',
  vendor: 'Vendor',
};

const SOURCE_BADGE_LABELS = {
  raids: 'Raid',
  dungeons: 'Dungeon',
  quests: 'Quest',
  rep: 'Rep',
  pvp: 'PvP',
  crafted: 'Crafted',
  vendor: 'Vendor',
};

const DEFAULT_ENCOUNTERS = [
  {
    id: 'baseline',
    name: 'Baseline — Raid Target',
    shortName: 'Baseline (1T)',
    style: 'Single-Target',
    defaultDuration: 180,
    description: 'Standard Patchwerk-style Level 63 single-target raid boss (3731 armor, 180s).',
  },
  {
    id: 'wild_king',
    name: 'The Wild King',
    shortName: 'Wild King (1T + Add)',
    style: 'ST + Periodic Add',
    defaultDuration: 180,
    description: 'Hyjal Summit — Valdrus Blackthorne (~92% single-target with a periodic Wild Spirit add every 42s for 12s).',
  },
  {
    id: 'council',
    name: 'Council of Thorns',
    shortName: 'Council (4T Cleave)',
    style: '4-Target Cleave',
    defaultDuration: 150,
    description: 'Hyjal Summit — 4 simultaneous Level 63 bosses active for the full fight (sustained cleave & multi-DoT).',
  },
  {
    id: 'elder_minderel',
    name: 'Elder Minderel',
    shortName: 'Minderel (1+3 Adds)',
    style: 'Add-Heavy Waves',
    defaultDuration: 180,
    description: 'Hyjal Summit — Elder Minderel (~55% boss / ~45% recurring 3-add waves lasting 25s every 40s for AoE & cleave).',
  },
];

const WASM_VERSION = '0.4.5';
const WASM_URL = `./wasm/simforever.wasm.gz?v=${WASM_VERSION}`;
const WASM_POOL_SIZE = Math.max(2, Math.min(Math.max(2, (navigator.hardwareConcurrency || 4) - 1), 8));

const state = {
  specsByClass: {},
  encounters: DEFAULT_ENCOUNTERS,
  backend: 'http', // 'http' (local Go server) | 'wasm' (client-side Web Worker pool on GitHub Pages)
  compiledWasmPromise: null,
  wasmPool: [],
  workerSeq: 0,
  runSeq: 0,
  activeAbort: null,
  elapsedTimer: null,
  runStartedAt: 0,
  lastResult: null,
  lastInspect: null,
  showAllUpgrades: false,
  upgradeFilterCat: 'all',
  upgradeFilterSlot: 'all',
  upgradeSearch: '',
  importCollapsed: false,
  inspectSeq: 0,
};

async function getCompiledWasm() {
  if (state.compiledWasmPromise) return state.compiledWasmPromise;
  state.compiledWasmPromise = (async () => {
    const res = await fetch(WASM_URL);
    if (!res.ok) {
      throw new Error(`Failed to fetch WASM (${WASM_URL}): HTTP ${res.status}`);
    }
    let raw = await res.arrayBuffer();
    const bytes = new Uint8Array(raw);
    if (bytes.length >= 2 && bytes[0] === 0x1f && bytes[1] === 0x8b) {
      if (typeof DecompressionStream === 'undefined') {
        throw new Error('Your browser does not support DecompressionStream for gzipped WASM.');
      }
      const stream = new Response(raw).body.pipeThrough(new DecompressionStream('gzip'));
      raw = await new Response(stream).arrayBuffer();
    }
    let module = null;
    try {
      if (typeof WebAssembly.compile === 'function') {
        module = await WebAssembly.compile(raw);
      }
    } catch {
      module = null;
    }
    return { module, buffer: raw };
  })().catch((err) => {
    state.compiledWasmPromise = null;
    throw err;
  });
  return state.compiledWasmPromise;
}

function createWorkerHandle() {
  const w = new Worker(`./sim-worker.js?v=${WASM_VERSION}`);
  const pending = new Map();
  const handle = {
    worker: w,
    pending,
    dead: false,
    initPromise: null,
    preparedRunId: null,
    preparePromise: null,
    call(action, payload) {
      if (handle.dead) {
        return Promise.reject(new Error('WASM worker was terminated'));
      }
      return new Promise((resolve, reject) => {
        const id = ++state.workerSeq;
        pending.set(id, { resolve, reject });
        try {
          w.postMessage({ id, action, payload });
        } catch (err) {
          pending.delete(id);
          reject(err);
        }
      });
    },
    async ensureInit() {
      if (handle.initPromise) return handle.initPromise;
      handle.initPromise = (async () => {
        const compiled = await getCompiledWasm();
        if (compiled.module) {
          try {
            await handle.call('init', { module: compiled.module });
            return;
          } catch {
            // Fall back to cloning ArrayBuffer if structured clone of WebAssembly.Module fails.
          }
        }
        await handle.call('init', { buffer: compiled.buffer.slice(0) });
      })().catch((err) => {
        handle.initPromise = null;
        throw err;
      });
      return handle.initPromise;
    },
    async ensurePrepared(runId, preparePayload) {
      await handle.ensureInit();
      if (handle.preparedRunId === runId && handle.preparePromise) {
        return handle.preparePromise;
      }
      handle.preparedRunId = runId;
      handle.preparePromise = handle.call('prepare', preparePayload).then((res) => {
        if (!res?.ok) throw new Error(res?.error || 'Failed to prepare WASM session');
        return res;
      }).catch((err) => {
        if (handle.preparedRunId === runId) {
          handle.preparedRunId = null;
          handle.preparePromise = null;
        }
        throw err;
      });
      return handle.preparePromise;
    },
    terminate() {
      handle.dead = true;
      w.terminate();
      for (const entry of pending.values()) {
        entry.reject(new Error('Simulation cancelled'));
      }
      pending.clear();
    },
  };
  w.onmessage = (ev) => {
    const { id, ok, data, error } = ev.data || {};
    const entry = pending.get(id);
    if (!entry) return;
    pending.delete(id);
    if (ok) entry.resolve(data);
    else entry.reject(new Error(error || 'WASM worker error'));
  };
  w.onerror = (ev) => {
    const msg = ev?.message || 'WASM worker failed to load';
    handle.dead = true;
    for (const entry of pending.values()) {
      entry.reject(new Error(msg));
    }
    pending.clear();
  };
  return handle;
}

function ensureWasmWorker() {
  state.wasmPool = state.wasmPool.filter((h) => !h.dead);
  if (state.wasmPool.length === 0) {
    state.wasmPool.push(createWorkerHandle());
  }
  return state.wasmPool[0];
}

function ensureWasmPool(size = WASM_POOL_SIZE) {
  state.wasmPool = state.wasmPool.filter((h) => !h.dead);
  while (state.wasmPool.length < size) {
    state.wasmPool.push(createWorkerHandle());
  }
  return state.wasmPool.slice(0, size);
}

function resetWasmPool() {
  for (const h of state.wasmPool) {
    try { h.terminate(); } catch { /* ignore */ }
  }
  state.wasmPool = [];
}

async function workerCall(action, payload) {
  const w = ensureWasmWorker();
  await w.ensureInit();
  return w.call(action, payload);
}

async function runPoolTasks(pool, items, taskFn, abortState) {
  if (items.length === 0) return;
  let nextIdx = 0;
  let firstErr = null;
  const runners = pool.map(async (w) => {
    while (!abortState.aborted && !firstErr) {
      const idx = nextIdx++;
      if (idx >= items.length) break;
      try {
        await taskFn(w, items[idx], idx);
      } catch (err) {
        if (!abortState.aborted && !firstErr) {
          firstErr = err;
        }
        break;
      }
    }
  });
  await Promise.all(runners);
  if (abortState.aborted) {
    throw new Error('__CANCELLED__');
  }
  if (firstErr) {
    throw firstErr;
  }
}

async function runWasmAnalysis(req, onProgress, abortState) {
  const runId = `run_${Date.now()}_${++state.runSeq}`;
  const mode = (req.mode || 'all').toLowerCase();
  const pool = ensureWasmPool(WASM_POOL_SIZE);
  const w0 = pool[0];
  const workerCount = pool.length;

  const preparePayload = {
    runId,
    profileText: req.profileText,
    spec: req.spec || '',
    encounter: req.encounter || 'baseline',
    mode,
    sources: req.sources || [],
    iterations: req.iterations || 1000,
    duration: req.duration || 180,
    seed: 12345,
  };

  onProgress(2, `Preparing simulation (${workerCount} workers)…`, 'Resolving character gear, talents, and raid buffs.');
  const prep = await w0.ensurePrepared(runId, preparePayload);
  if (abortState.aborted) throw new Error('__CANCELLED__');

  // Kick off preparation on peer workers in the background while baseline runs.
  for (let i = 1; i < pool.length; i++) {
    pool[i].ensurePrepared(runId, preparePayload).catch(() => {});
  }

  // 1. Baseline chunks (2% -> 10%)
  const chunks = Array.isArray(prep.chunks) && prep.chunks.length > 0
    ? prep.chunks
    : [{ startIter: 0, count: req.iterations || 1000 }];
  const baseByStart = new Map();
  let baseDone = 0;
  onProgress(3, 'Running baseline simulation…', `0/${chunks.length} chunks across ${workerCount} workers`);
  await runPoolTasks(pool, chunks, async (w, ch) => {
    await w.ensurePrepared(runId, preparePayload);
    const res = await w.call('run-baseline-chunk', {
      runId,
      startIter: ch.startIter,
      count: ch.count,
    });
    if (!res?.ok) throw new Error(res?.error || 'Baseline chunk failed');
    baseByStart.set(ch.startIter, res.values || []);
    baseDone++;
    const pct = 3 + (baseDone / chunks.length) * 7;
    onProgress(pct, 'Running baseline simulation…', `${baseDone}/${chunks.length} chunks across ${workerCount} workers`);
  }, abortState);

  const baseValues = [];
  for (const ch of chunks) {
    const arr = baseByStart.get(ch.startIter) || [];
    for (let i = 0; i < arr.length; i++) baseValues.push(arr[i]);
  }
  const screenChunk = chunks[0];
  const screenBase = baseByStart.get(screenChunk.startIter) || [];

  // 2. Stat Weights (10% -> 35%)
  let weights = {};
  if (mode === 'weights' || mode === 'all') {
    const laneCount = prep.weightLaneCount || 0;
    const laneOutputs = [];
    if (laneCount > 0) {
      const lanes = Array.from({ length: laneCount }, (_, i) => i);
      let done = 0;
      onProgress(10, 'Calculating stat weights…', `0/${laneCount} lanes across ${workerCount} workers`);
      await runPoolTasks(pool, lanes, async (w, laneIdx) => {
        await w.ensurePrepared(runId, preparePayload);
        const res = await w.call('run-weight-lane', { runId, laneIdx });
        if (!res?.ok) throw new Error(res?.error || `Weight lane ${laneIdx} failed`);
        laneOutputs.push(res.output);
        done++;
        const pct = 10 + (done / laneCount) * 23;
        onProgress(pct, 'Calculating stat weights…', `${done}/${laneCount} lanes across ${workerCount} workers`);
      }, abortState);

      onProgress(34, 'Computing EP weights…', 'Combining paired stat differences.');
      const fw = await w0.call('finish-weights', { runId, outputs: laneOutputs });
      if (!fw?.ok) throw new Error(fw?.error || 'Failed to compute stat weights');
      weights = fw.weights || {};
    }
  }

  // 3. Gear Upgrades (35% -> 98%)
  const allStats = [];
  if (mode === 'upgrades' || mode === 'all') {
    onProgress(36, 'Selecting candidate upgrades…', 'Filtering gear sources and single-change swaps.');
    const plan = await w0.call('plan-upgrades', { runId, weights });
    if (!plan?.ok) throw new Error(plan?.error || 'Failed to plan upgrades');
    const candCount = plan.candidateCount || 0;

    if (candCount > 0) {
      // Round 1 Screen (38% -> 75%)
      const candIndices = Array.from({ length: candCount }, (_, i) => i);
      const screenStats = [];
      let done = 0;
      onProgress(38, `Screening ${candCount} gear upgrades…`, `0/${candCount} candidates (${screenChunk.count} iters) across ${workerCount} workers`);
      await runPoolTasks(pool, candIndices, async (w, candIdx) => {
        await w.ensurePrepared(runId, preparePayload);
        const res = await w.call('run-upgrade-candidate', {
          runId,
          weights,
          candIdx,
          startIter: 0,
          count: screenChunk.count,
          baseValues: screenBase,
        });
        if (!res?.ok) throw new Error(res?.error || `Upgrade candidate ${candIdx} failed`);
        screenStats.push(res.stats);
        allStats.push(res.stats);
        done++;
        const pct = 38 + (done / candCount) * 37;
        onProgress(pct, `Screening ${candCount} gear upgrades…`, `${done}/${candCount} candidates (${screenChunk.count} iters) across ${workerCount} workers`);
      }, abortState);

      // Round 2 Refine (75% -> 98%)
      if (chunks.length > 1) {
        onProgress(76, 'Selecting top upgrades to refine…', 'Identifying leading and near-tie candidates.');
        const sr = await w0.call('select-refine', { runId, screenStats, maxRefine: 18 });
        if (!sr?.ok) throw new Error(sr?.error || 'Failed to select refinement candidates');
        const refineIndices = Array.isArray(sr.indices) ? sr.indices : [];
        const refineTasks = [];
        for (const candIdx of refineIndices) {
          for (let ci = 1; ci < chunks.length; ci++) {
            refineTasks.push({ candIdx, ch: chunks[ci] });
          }
        }
        if (refineTasks.length > 0) {
          let rDone = 0;
          onProgress(77, `Refining top ${refineIndices.length} upgrades…`, `0/${refineTasks.length} chunks across ${workerCount} workers`);
          await runPoolTasks(pool, refineTasks, async (w, task) => {
            await w.ensurePrepared(runId, preparePayload);
            const chBase = baseByStart.get(task.ch.startIter) || [];
            const res = await w.call('run-upgrade-candidate', {
              runId,
              weights,
              candIdx: task.candIdx,
              startIter: task.ch.startIter,
              count: task.ch.count,
              baseValues: chBase,
            });
            if (!res?.ok) throw new Error(res?.error || `Refine candidate ${task.candIdx} failed`);
            allStats.push(res.stats);
            rDone++;
            const pct = 77 + (rDone / refineTasks.length) * 20;
            onProgress(pct, `Refining top ${refineIndices.length} upgrades…`, `${rDone}/${refineTasks.length} chunks across ${workerCount} workers`);
          }, abortState);
        }
      }
    }
  }

  onProgress(98, 'Finalizing results & SF1 string…', 'Encoding upgrade table and hit caps.');
  const finalRes = await w0.call('finish-analyze', {
    runId,
    baseValues,
    weights,
    allStats,
  });
  if (!finalRes?.ok) throw new Error(finalRes?.error || 'Failed to finalize simulation');
  onProgress(100, 'Done', '');
  return finalRes;
}

async function apiCall(action, payload = {}) {
  if (state.backend === 'wasm') {
    const data = await workerCall(action, payload);
    return { ok: Boolean(data?.ok), status: data?.ok ? 200 : 400, data };
  }
  let url = './api/health';
  let opts = { method: 'GET' };
  if (action === 'sample') {
    url = `./api/sample?format=${encodeURIComponent(payload.format || 'json')}`;
  } else if (action !== 'health') {
    url = `./api/${action}`;
    opts = {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    };
  }
  const res = await fetch(url, opts);
  const data = await res.json();
  return { ok: res.ok && Boolean(data?.ok), status: res.status, data };
}

const el = (id) => document.getElementById(id);

function escapeHtml(s) {
  return String(s ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function itemLinkHtml(id, itemsMap, opts = {}) {
  if (!id) return '<span class="muted">Empty</span>';
  const meta = itemsMap?.[String(id)];
  const name = meta?.name || `Item #${id}`;
  const q = meta?.quality > 0 ? meta.quality : 1;
  const uniqueBadge = opts.showUnique && meta?.unique ? '<span class="tag-unique">Unique</span>' : '';
  return `<a class="item-link q${q}" href="https://www.wowhead.com/forever/item=${id}" data-wowhead="item=${id}&amp;domain=forever" target="_blank" rel="noopener">${escapeHtml(name)}</a>${uniqueBadge}`;
}

function formatSourceText(meta, fallbackRow) {
  if (fallbackRow?.src) return fallbackRow.src;
  if (!meta?.sourceZone) return '—';
  if (meta.sourceCategory === 'rep' && meta.sourceBoss) {
    return `${meta.sourceZone} (${meta.sourceBoss})`;
  }
  return meta.sourceBoss ? `${meta.sourceZone} · ${meta.sourceBoss}` : meta.sourceZone;
}

function formatSourceHtml(meta, fallbackRow) {
  const cat = meta?.sourceCategory || fallbackRow?.cat || '';
  const text = formatSourceText(meta, fallbackRow);
  const badge = cat && SOURCE_BADGE_LABELS[cat]
    ? `<span class="src-badge src-${escapeHtml(cat)}">${escapeHtml(SOURCE_BADGE_LABELS[cat])}</span>`
    : '';
  return `${badge}${escapeHtml(text)}`;
}

function getSelectedSources() {
  return Array.from(document.querySelectorAll('input[name="gearSource"]:checked')).map((i) => i.value);
}

function getSelectedEncounterMeta() {
  const id = el('encounterSelect')?.value || 'baseline';
  return state.encounters.find((e) => e.id === id) || DEFAULT_ENCOUNTERS.find((e) => e.id === id) || DEFAULT_ENCOUNTERS[0];
}

const ENCOUNTER_ICONS = {
  baseline: '<svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7"><circle cx="10" cy="10" r="6.5"/><circle cx="10" cy="10" r="2.2" fill="currentColor"/></svg>',
  wild_king: '<svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M3 14.5L5.2 6l4.8 4L14.8 6 17 14.5H3z" stroke-linejoin="round"/><path d="M4.5 17h11" stroke-linecap="round"/></svg>',
  council: '<svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7"><circle cx="6.5" cy="7.5" r="2.2"/><circle cx="13.5" cy="7.5" r="2.2"/><circle cx="10" cy="12" r="2.4"/><path d="M3 16.5c.6-2 1.8-3 3.5-3M17 16.5c-.6-2-1.8-3-3.5-3" stroke-linecap="round"/></svg>',
  elder_minderel: '<svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M10 3L12.5 8 17 9.2l-3.5 3.3.9 4.5-4.4-2.3-4.4 2.3.9-4.5L3 9.2 7.5 8 10 3z" stroke-linejoin="round"/></svg>',
};

function renderEncounterCards() {
  const wrap = el('encounterCards');
  if (!wrap) return;
  const curId = el('encounterSelect')?.value || 'baseline';
  wrap.innerHTML = state.encounters.map((e) => {
    const shortTitle = (e.name || e.id).replace(/^Baseline\s*[—-]\s*Raid Target$/i, 'Baseline');
    const iconSvg = ENCOUNTER_ICONS[e.id] || ENCOUNTER_ICONS.baseline;
    return `
      <button type="button" class="enc-card${e.id === curId ? ' active' : ''}" data-enc="${escapeHtml(e.id)}" role="radio" aria-checked="${e.id === curId ? 'true' : 'false'}">
        <span class="enc-icon" aria-hidden="true">${iconSvg}</span>
        <span class="enc-body">
          <div class="enc-card-top">
            <strong>${escapeHtml(shortTitle)}</strong>
            <span class="enc-dur">${Math.round(e.defaultDuration || 180)}s</span>
          </div>
          <span class="enc-style">${escapeHtml(e.style || '')}</span>
        </span>
      </button>`;
  }).join('');
  wrap.querySelectorAll('.enc-card').forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.dataset.enc;
      if (!id) return;
      el('encounterSelect').value = id;
      updateEncounterInfo(true);
    });
  });
}

function populateEncounterList(encounters) {
  if (!Array.isArray(encounters) || encounters.length === 0) return;
  state.encounters = encounters;
  if (!encounters.some((e) => e.id === el('encounterSelect').value)) {
    el('encounterSelect').value = encounters[0].id;
  }
  renderEncounterCards();
  updateEncounterInfo(false);
}

function updateEncounterInfo(syncDuration = false) {
  const meta = getSelectedEncounterMeta();
  const desc = el('encounterDesc');
  if (desc) desc.textContent = meta.description || '';
  document.querySelectorAll('#encounterCards .enc-card').forEach((btn) => {
    const active = btn.dataset.enc === meta.id;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-checked', active ? 'true' : 'false');
  });
  if (syncDuration && el('durationInput') && meta.defaultDuration > 0) {
    el('durationInput').value = String(meta.defaultDuration);
  }
}

function renderTalentsDrawer(info) {
  const titleEl = el('talentsDrawerTitle');
  const grid = el('talentsDrawerGrid');
  if (!titleEl || !grid) return;

  const alloc = Array.isArray(info?.allocatedTalents) ? info.allocatedTalents : [];
  const treeNames = Array.isArray(info?.treeNames) && info.treeNames.length === 3
    ? info.treeNames
    : ['Tree 1', 'Tree 2', 'Tree 3'];
  const treePoints = Array.isArray(info?.treePoints) ? info.treePoints : [0, 0, 0];

  if (alloc.length === 0) {
    titleEl.textContent = 'No individual talent points detected — using WoWSims preset talents for the selected spec.';
    grid.innerHTML = '';
    return;
  }

  const totalPts = treePoints[0] + treePoints[1] + treePoints[2];
  const specLabel = SPEC_LABELS[info.spec] || info.spec || 'Auto';
  titleEl.innerHTML = `<strong>${escapeHtml(specLabel)}</strong> · ${treePoints.join('/')} (${totalPts} points across ${alloc.length} talents)`;

  const byTree = new Map();
  for (const tn of treeNames) byTree.set(tn, []);
  for (const t of alloc) {
    const key = t.tree || 'Other';
    if (!byTree.has(key)) byTree.set(key, []);
    byTree.get(key).push(t);
  }

  const cols = [];
  for (const [name, list] of byTree.entries()) {
    const idx = treeNames.indexOf(name);
    const pts = idx >= 0 ? treePoints[idx] : list.reduce((a, x) => a + (x.points || 0), 0);
    const rows = list.length
      ? list.map((t) => `
          <div class="talent-item">
            <span>${escapeHtml(t.name)}</span>
            <span class="talent-rank">${t.points}${t.maxPoints ? `/${t.maxPoints}` : ''}</span>
          </div>`).join('')
      : '<div class="muted" style="font-size:12px;">No points</div>';
    cols.push(`
      <div class="talent-col">
        <div class="talent-col-head"><span>${escapeHtml(name)}</span><span>${pts} pts</span></div>
        ${rows}
      </div>`);
  }
  grid.innerHTML = cols.join('');
}

// Greedy unique-, category-limit-aware assignment across slots for upgrades.
function assignBestUpgradesBySlot(up, equipped, items) {
  const wornBySlot = new Map();
  const wornCatCounts = new Map();
  for (const eq of equipped || []) {
    if (eq?.id > 0) {
      wornBySlot.set(eq.slot, eq.id);
      const m = items?.[String(eq.id)];
      if (m?.limitCategory > 0) {
        wornCatCounts.set(m.limitCategory, (wornCatCounts.get(m.limitCategory) || 0) + 1);
      }
    }
  }

  const sorted = (up || [])
    .filter((u) => u.pct > Math.max(u.err || 0, 0.05))
    .slice()
    .sort((a, b) => b.pct - a.pct);

  const assignedBySlot = new Map();
  const usedUniqueIds = new Set();
  const usedItemSlot = new Map();
  const blockedBySlot = new Map();

  for (const u of sorted) {
    if (assignedBySlot.has(u.slot)) continue;
    const meta = items?.[String(u.id)];
    const isUnique = Boolean(meta?.unique || u.u);

    if (isUnique) {
      let wornElsewhere = false;
      for (const [s, wid] of wornBySlot.entries()) {
        if (s !== u.slot && wid === u.id) {
          wornElsewhere = true;
          break;
        }
      }
      if (usedUniqueIds.has(u.id) || wornElsewhere) {
        if (!blockedBySlot.has(u.slot)) {
          blockedBySlot.set(u.slot, {
            id: u.id,
            usedInSlot: usedItemSlot.get(u.id),
            reason: 'Unique',
          });
        }
        continue;
      }
    }

    if (meta?.limitCategory > 0 && meta?.limitQuantity > 0) {
      const replacingMeta = items?.[String(wornBySlot.get(u.slot) || 0)];
      const replacingSameCat = replacingMeta?.limitCategory === meta.limitCategory ? 1 : 0;
      const curCount = (wornCatCounts.get(meta.limitCategory) || 0) - replacingSameCat;
      if (curCount + 1 > meta.limitQuantity) {
        continue;
      }
      wornCatCounts.set(meta.limitCategory, curCount + 1);
    }

    assignedBySlot.set(u.slot, u);
    usedItemSlot.set(u.id, u.slot);
    if (isUnique) usedUniqueIds.add(u.id);
    if (wornBySlot.has(u.slot)) {
      const oldId = wornBySlot.get(u.slot);
      wornBySlot.set(u.slot, u.id);
      const oldMeta = items?.[String(oldId)];
      if (oldMeta?.limitCategory > 0 && (!meta || meta.limitCategory !== oldMeta.limitCategory)) {
        wornCatCounts.set(oldMeta.limitCategory, Math.max(0, (wornCatCounts.get(oldMeta.limitCategory) || 1) - 1));
      }
    }
  }

  return { assignedBySlot, blockedBySlot };
}

function refreshWowhead() {
  try {
    if (window.$WowheadPower?.refreshLinks) window.$WowheadPower.refreshLinks();
  } catch { /* non-fatal */ }
}

function populateSpecSelect(cls, preferredSpec) {
  const sel = el('specSelect');
  const specs = state.specsByClass[cls] || (preferredSpec ? [preferredSpec] : ['default']);
  sel.innerHTML = specs
    .map((s) => `<option value="${escapeHtml(s)}"${s === preferredSpec ? ' selected' : ''}>${escapeHtml(SPEC_LABELS[s] || s)}</option>`)
    .join('');
}

function setImportCollapsed(collapsed) {
  state.importCollapsed = collapsed;
  const wrap = el('importBodyWrap');
  const btn = el('collapseImportBtn');
  if (wrap) wrap.classList.toggle('hidden', collapsed);
  if (btn) btn.textContent = collapsed ? 'Expand' : 'Collapse';
}

function inspectProfileInput() {
  const raw = el('profileInput').value.trim();
  const strip = el('detectStrip');
  const errBox = el('parseError');
  errBox.classList.add('hidden');
  if (!raw) {
    strip.classList.add('hidden');
    el('talentsDrawer')?.classList.add('hidden');
    state.lastInspect = null;
    return null;
  }
  try {
    const p = parseProfile(raw);
    const clsKey = (p.class || '').toLowerCase();
    const clsColor = CLASS_COLORS[clsKey] || '#38bdf8';
    el('detName').textContent = p.name || 'Unnamed';
    el('detName').style.color = clsColor;
    el('detClass').textContent = p.class.toUpperCase();
    el('detClassDot').style.background = clsColor;
    el('detRace').textContent = p.race || 'default';
    el('detTalents').textContent = '…';
    el('detTalentCount')?.classList.add('hidden');
    el('detEq').textContent = String(p.gear.items.filter(Boolean).length);
    populateSpecSelect(p.class, p.spec);
    strip.classList.remove('hidden');

    const seq = ++state.inspectSeq;
    apiCall('inspect', { profileText: raw })
      .then(({ ok, data: info }) => {
        if (seq !== state.inspectSeq || !ok || !info?.ok) return;
        state.lastInspect = info;
        const pts = Array.isArray(info.treePoints) ? info.treePoints : [0, 0, 0];
        const total = pts[0] + pts[1] + pts[2];
        const allocCount = Array.isArray(info.allocatedTalents) ? info.allocatedTalents.length : 0;
        el('detTalents').textContent = total > 0 ? pts.join('/') : 'Preset';
        const cntBadge = el('detTalentCount');
        if (cntBadge) {
          if (allocCount > 0) {
            cntBadge.textContent = `View ${allocCount}`;
            cntBadge.classList.remove('hidden');
          } else {
            cntBadge.classList.add('hidden');
          }
        }
        if (info.spec) {
          populateSpecSelect(info.class || p.class, info.spec);
        }
        if (!el('talentsDrawer')?.classList.contains('hidden')) {
          renderTalentsDrawer(info);
        }
      })
      .catch(() => {
        if (seq === state.inspectSeq) el('detTalents').textContent = 'Preset';
      });
    return p;
  } catch (err) {
    strip.classList.add('hidden');
    el('talentsDrawer')?.classList.add('hidden');
    errBox.textContent = err.message;
    errBox.classList.remove('hidden');
    return null;
  }
}

function renderUpgradesTab(data) {
  const { payload, upgrades, details, sources, candidateCount, items } = data;
  const allUp = upgrades || payload.up || [];
  if (allUp.length === 0) {
    el('upgradesBody').innerHTML = `<p class="muted">No upgrades were evaluated. Check at least one gear source and click <strong>Best Upgrades</strong>.</p>`;
    return;
  }

  const posCount = allUp.filter((u) => u.pct > Math.max(u.err || 0, 0.05)).length;
  const maxPosPct = Math.max(0.5, ...allUp.map((u) => u.pct || 0));

  const catPresent = new Set(allUp.map((u) => items?.[String(u.id)]?.sourceCategory || u.cat || '').filter(Boolean));
  const filterCats = ['all', ...['raids', 'dungeons', 'quests', 'rep', 'pvp', 'crafted', 'vendor'].filter((c) => catPresent.has(c))];

  const searchLower = state.upgradeSearch.trim().toLowerCase();
  const visible = allUp
    .map((u, i) => ({ u, i }))
    .filter(({ u }) => {
      const isPos = u.pct > Math.max(u.err || 0, 0.05);
      if (!state.showAllUpgrades && !isPos) return false;
      const meta = items?.[String(u.id)];
      const cat = meta?.sourceCategory || u.cat || '';
      if (state.upgradeFilterCat !== 'all' && cat !== state.upgradeFilterCat) return false;
      if (state.upgradeFilterSlot !== 'all' && String(u.slot) !== state.upgradeFilterSlot) return false;
      if (searchLower) {
        const hay = `${meta?.name || u.n || ''} ${formatSourceText(meta, u)} ${SLOT_NAMES[u.slot] || ''}`.toLowerCase();
        if (!hay.includes(searchLower)) return false;
      }
      return true;
    });

  const sourceText = (sources || []).map((k) => SOURCE_LABELS[k] || k).join(', ') || 'All Sources';
  const catPills = filterCats.map((c) => {
    const lbl = c === 'all' ? 'All' : (SOURCE_BADGE_LABELS[c] || c);
    return `<button type="button" class="filter-pill${state.upgradeFilterCat === c ? ' active' : ''}" data-cat="${escapeHtml(c)}">${escapeHtml(lbl)}</button>`;
  }).join('');
  const slotOptions = `<option value="all">All Slots</option>` + SLOT_NAMES
    .map((n, idx) => `<option value="${idx}"${state.upgradeFilterSlot === String(idx) ? ' selected' : ''}>${escapeHtml(n)}</option>`)
    .join('');

  const rows = visible.map(({ u, i }) => {
    const isTie = Math.abs(u.pct) <= Math.max(u.err || 0, 0.05);
    const cls = isTie ? 'pill-tie' : u.pct > 0 ? 'pill-up' : 'pill-down';
    const label = isTie ? `~${u.pct >= 0 ? '+' : ''}${u.pct.toFixed(2)}% tie` : `${u.pct > 0 ? '+' : ''}${u.pct.toFixed(2)}%`;
    const barW = u.pct > 0 ? Math.min(100, (u.pct / maxPosPct) * 100) : 0;
    const det = details?.[i];
    const parts = [];
    if (det?.replacesId) {
      parts.push(`Replaces ${escapeHtml(items?.[String(det.replacesId)]?.name || `#${det.replacesId}`)}`);
    }
    if (det?.movedId && det.movedTo >= 0 && SLOT_NAMES[det.movedTo]) {
      parts.push(`${escapeHtml(items?.[String(det.movedId)]?.name || `#${det.movedId}`)} → ${escapeHtml(SLOT_NAMES[det.movedTo])}`);
    }
    const swapText = parts.length > 0 ? parts.join(' · ') : '—';
    const meta = items?.[String(u.id)];
    return `
      <tr>
        <td>${itemLinkHtml(u.id, items, { showUnique: true })}</td>
        <td>${escapeHtml(SLOT_NAMES[u.slot] || `Slot ${u.slot}`)}</td>
        <td class="muted">${formatSourceHtml(meta, u)}</td>
        <td class="muted">${swapText}</td>
        <td class="num">${u.dps.toFixed(1)}</td>
        <td class="num"><span class="pct-cell">${u.pct > 0 ? `<span class="pct-bar"><i style="width:${barW.toFixed(0)}%"></i></span>` : ''}<span class="pill ${cls}">${label}</span></span></td>
        <td class="num muted">±${(u.err || 0).toFixed(2)}%</td>
        <td class="num">#${u.tie || 1}</td>
      </tr>`;
  }).join('');

  el('upgradesBody').innerHTML = `
    <div class="upgrades-toolbar">
      <span class="muted">Evaluated <strong>${candidateCount || allUp.length}</strong> items (${escapeHtml(sourceText)}) · Showing <strong>${visible.length}</strong> (${posCount} clear upgrades)</span>
      <label class="inline-field" style="cursor:pointer;">
        <input id="showAllUpgradesChk" type="checkbox"${state.showAllUpgrades ? ' checked' : ''} />
        <span>Show downgrades &amp; ties</span>
      </label>
    </div>
    <div class="upgrades-filters">
      ${catPills}
      <select id="upgradeSlotFilter" class="filter-select" aria-label="Filter by slot">${slotOptions}</select>
      <input id="upgradeSearchInput" class="filter-search" type="search" placeholder="Search item or boss…" value="${escapeHtml(state.upgradeSearch)}" />
    </div>
    ${visible.length === 0 ? '<p class="muted">No items match the current filters.</p>' : `
    <table>
      <thead>
        <tr>
          <th>Item</th>
          <th>Slot</th>
          <th>Source</th>
          <th>Swap</th>
          <th class="num">Sim DPS</th>
          <th class="num">Change vs Worn</th>
          <th class="num">Paired SE</th>
          <th class="num">Tie</th>
        </tr>
      </thead>
      <tbody>${rows}</tbody>
    </table>`}`;

  el('showAllUpgradesChk')?.addEventListener('change', (ev) => {
    state.showAllUpgrades = ev.target.checked;
    renderUpgradesTab(data);
    refreshWowhead();
  });
  el('upgradesBody').querySelectorAll('.filter-pill').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.upgradeFilterCat = btn.dataset.cat || 'all';
      renderUpgradesTab(data);
      refreshWowhead();
    });
  });
  el('upgradeSlotFilter')?.addEventListener('change', (ev) => {
    state.upgradeFilterSlot = ev.target.value || 'all';
    renderUpgradesTab(data);
    refreshWowhead();
  });
  el('upgradeSearchInput')?.addEventListener('input', (ev) => {
    state.upgradeSearch = ev.target.value || '';
    const cursor = ev.target.selectionStart;
    renderUpgradesTab(data);
    const nextInput = el('upgradeSearchInput');
    if (nextInput) {
      nextInput.focus();
      try { nextInput.setSelectionRange(cursor, cursor); } catch { /* ignore */ }
    }
    refreshWowhead();
  });
}

function renderResults(data) {
  state.lastResult = data;
  const { payload, upgrades, equipped, items } = data;
  const sfString = data.sf1 || data.spx1 || '';
  const allUp = upgrades || payload.up || [];
  const encMeta = data.encounter || state.encounters.find((e) => e.id === payload.enc) || getSelectedEncounterMeta();
  const specLabel = SPEC_LABELS[payload.spec] || payload.spec;

  const dpsLabel = el('resDpsLabel');
  if (dpsLabel) {
    dpsLabel.textContent = encMeta?.id && encMeta.id !== 'baseline'
      ? `Sim DPS · ${encMeta.name}`
      : 'Baseline DPS';
  }
  el('resDps').textContent = payload.dps.toFixed(1);
  el('resSpecMeta').textContent = `${payload.cls} · ${specLabel} · ${encMeta?.shortName || encMeta?.name || 'Baseline (1T)'}`;
  const resMetaBadge = el('resultsMetaBadge');
  if (resMetaBadge) {
    resMetaBadge.textContent = `${payload.cls} ${specLabel} · ${encMeta?.shortName || 'Baseline'}`;
  }
  const spxCtxBadge = el('spxContextBadge');
  if (spxCtxBadge) {
    spxCtxBadge.textContent = `${specLabel} · ${encMeta?.shortName || 'Baseline'}`;
  }
  el('resRef').textContent = (payload.ref || 'ap').toUpperCase();
  el('resEng').textContent = payload.eng || 'wowsims-forever';

  const isCaster = payload.ref === 'sp' || payload.ref === 'heal';
  const targetCap = isCaster ? payload.caps.spellHit : payload.caps.meleeHit;
  const curHit = payload.caps.curHit ?? 0;
  const needed = payload.caps.hitNeeded ?? Math.max(0, targetCap - curHit);
  const fillPct = Math.min(100, (curHit / Math.max(1, targetCap)) * 100);

  el('resHitText').textContent = `${curHit.toFixed(1)}% / ${targetCap.toFixed(1)}%`;
  const pill = el('resHitPill');
  const bar = el('resHitBar');
  bar.style.width = `${fillPct}%`;
  if (needed <= 0.01) {
    pill.textContent = 'Hit Capped';
    pill.className = 'pill pill-up';
    bar.className = 'meter-fill capped';
  } else {
    pill.textContent = `Need +${needed.toFixed(1)}%`;
    pill.className = 'pill pill-tie';
    bar.className = 'meter-fill';
  }

  el('spxOutput').value = sfString;
  el('spxLenBadge').textContent = `${sfString.length} bytes`;

  // Best Upgrades tab
  renderUpgradesTab(data);

  // Weights tab
  const wEntries = Object.entries(payload.w || {}).sort((a, b) => Math.abs(b[1]) - Math.abs(a[1]));
  if (wEntries.length === 0) {
    el('weightsBody').innerHTML = `<p class="muted">Run <strong>Stat Weights</strong> or <strong>Run Full Analysis</strong> to compute EP weights.</p>`;
  } else {
    const maxAbs = Math.max(0.01, ...wEntries.map(([, v]) => Math.abs(v)));
    const rows = wEntries.map(([k, v]) => {
      const width = Math.min(100, (Math.abs(v) / maxAbs) * 100);
      return `
        <tr>
          <td><strong>${escapeHtml(STAT_LABELS[k] || k)}</strong> <span class="muted">(${escapeHtml(k)})</span></td>
          <td class="num">${v.toFixed(3)}</td>
          <td><div class="bar-wrap"><div class="bar-fill" style="width:${width}%"></div></div></td>
        </tr>`;
    }).join('');
    el('weightsBody').innerHTML = `
      <div class="weights-toolbar">
        <span class="muted">Normalized to <strong>${escapeHtml((payload.ref || 'ap').toUpperCase())} = 1.000</strong> (${escapeHtml(encMeta?.shortName || 'Baseline')})</span>
        <button id="copyWeightsBtn" class="btn btn-ghost btn-sm" type="button">Copy Weights</button>
      </div>
      <table>
        <thead>
          <tr>
            <th>Stat</th>
            <th class="num">EP Weight (${escapeHtml((payload.ref || 'ap').toUpperCase())} = 1.000)</th>
            <th>Relative Value</th>
          </tr>
        </thead>
        <tbody>${rows}</tbody>
      </table>`;
    el('copyWeightsBtn')?.addEventListener('click', async () => {
      const text = `${payload.cls} ${specLabel} (${encMeta?.shortName || 'Baseline'}): `
        + wEntries.map(([k, v]) => `${k}=${v.toFixed(3)}`).join(', ');
      try { await navigator.clipboard.writeText(text); } catch { /* ignore */ }
      const btn = el('copyWeightsBtn');
      if (btn) {
        btn.textContent = 'Copied!';
        setTimeout(() => { btn.textContent = 'Copy Weights'; }, 1400);
      }
    });
  }

  // My Gear tab (enforces Unique / LimitCategory constraints across slots)
  const { assignedBySlot, blockedBySlot } = assignBestUpgradesBySlot(allUp, equipped, items);
  const rawBestBySlot = new Map();
  for (const u of allUp) {
    const prev = rawBestBySlot.get(u.slot);
    if (!prev || u.pct > prev.pct) rawBestBySlot.set(u.slot, u);
  }
  let upgradedSlots = 0;
  let bestSlotGain = 0;
  for (const u of assignedBySlot.values()) {
    upgradedSlots++;
    if (u.pct > bestSlotGain) bestSlotGain = u.pct;
  }
  const gearRows = (equipped || []).map((eq) => {
    const best = assignedBySlot.get(eq.slot);
    const blocked = blockedBySlot.get(eq.slot);
    const rawBest = rawBestBySlot.get(eq.slot);
    let upgradeCell = '<span class="muted">—</span>';
    if (best) {
      const bMeta = items?.[String(best.id)];
      upgradeCell = `<div>${itemLinkHtml(best.id, items, { showUnique: true })} <span class="pill pill-up">+${best.pct.toFixed(2)}%</span></div><div class="source-line">${formatSourceHtml(bMeta, best)}</div>`;
    } else if (blocked) {
      const bName = escapeHtml(items?.[String(blocked.id)]?.name || `Item #${blocked.id}`);
      const where = blocked.usedInSlot != null ? ` → ${escapeHtml(SLOT_NAMES[blocked.usedInSlot] || `Slot ${blocked.usedInSlot}`)}` : ' (already worn)';
      upgradeCell = `<span class="muted">No other upgrade (${bName} ${blocked.reason}${where})</span>`;
    } else if (rawBest) {
      upgradeCell = `<span class="muted">No upgrade (best evaluated ${rawBest.pct >= 0 ? '+' : ''}${rawBest.pct.toFixed(2)}%)</span>`;
    }
    return `
      <tr>
        <td>${escapeHtml(SLOT_NAMES[eq.slot] || `Slot ${eq.slot}`)}</td>
        <td>${itemLinkHtml(eq.id, items, { showUnique: true })}</td>
        <td>${upgradeCell}</td>
      </tr>`;
  }).join('');
  el('gearBody').innerHTML = `
    <div class="gear-summary-bar">
      <span><strong>${upgradedSlots} of 17</strong> slots have a clear upgrade${bestSlotGain > 0 ? ` · Top single-slot gain <strong style="color:var(--green);">+${bestSlotGain.toFixed(2)}%</strong>` : ''}</span>
      <span class="muted">Unique &amp; equip-limit rules enforced</span>
    </div>
    <table>
      <thead>
        <tr>
          <th>Slot</th>
          <th>Equipped</th>
          <th>Best Upgrade</th>
        </tr>
      </thead>
      <tbody>${gearRows}</tbody>
    </table>`;

  el('resultsSection').classList.remove('hidden');
  el('collapseImportBtn')?.classList.remove('hidden');
  refreshWowhead();
}

function setProgress(pct, label, detail = '') {
  if (label) el('loadingTitle').textContent = label;
  const detailEl = el('loadingDetail');
  if (detailEl && detail) detailEl.textContent = detail;
  const fill = el('loadingProgressFill');
  if (fill && typeof pct === 'number') {
    fill.style.width = `${Math.max(2, Math.min(100, pct)).toFixed(1)}%`;
  }
}

function updateElapsedMeta() {
  const meta = el('loadingMeta');
  if (!meta || !state.runStartedAt) return;
  const sec = (performance.now() - state.runStartedAt) / 1000;
  meta.textContent = state.backend === 'wasm'
    ? `${sec.toFixed(1)}s · ${WASM_POOL_SIZE} threads`
    : `${sec.toFixed(1)}s`;
}

function setBusy(busy, label = '', detail = 'Calculating paired deltas, stat weights, and raid hit caps.') {
  for (const id of ['runWeightsBtn', 'runUpgradesBtn', 'runAllBtn']) {
    el(id).disabled = busy;
  }
  const cancelBtn = el('cancelRunBtn');
  if (busy) {
    state.runStartedAt = performance.now();
    if (state.elapsedTimer) clearInterval(state.elapsedTimer);
    state.elapsedTimer = setInterval(updateElapsedMeta, 250);
    setProgress(state.backend === 'wasm' ? 2 : 35, label, detail);
    updateElapsedMeta();
    if (cancelBtn) cancelBtn.classList.toggle('hidden', state.backend !== 'wasm');
    el('loadingCard').classList.remove('hidden');
    el('runError').classList.add('hidden');
  } else {
    if (state.elapsedTimer) {
      clearInterval(state.elapsedTimer);
      state.elapsedTimer = null;
    }
    state.runStartedAt = 0;
    if (cancelBtn) cancelBtn.classList.add('hidden');
    el('loadingCard').classList.add('hidden');
  }
}

async function runAnalysis(mode) {
  const raw = el('profileInput').value.trim();
  if (!raw) {
    el('parseError').textContent = 'Paste a character export or click Load Sample first.';
    el('parseError').classList.remove('hidden');
    return;
  }
  const spec = el('specSelect').value || '';
  const encounter = el('encounterSelect')?.value || 'baseline';
  const encMeta = getSelectedEncounterMeta();
  const iterations = Number.parseInt(el('iterationsSelect').value, 10) || 1000;
  const duration = Number.parseFloat(el('durationInput').value) || encMeta.defaultDuration || 180;
  const sources = getSelectedSources();
  if ((mode === 'upgrades' || mode === 'all') && sources.length === 0) {
    el('parseError').textContent = 'Select at least one gear source (Raids, Dungeons, Quests, Reputation, or PvP).';
    el('parseError').classList.remove('hidden');
    return;
  }
  const label = mode === 'weights'
    ? `Calculating stat weights (${encMeta.shortName})…`
    : mode === 'upgrades'
      ? `Simulating best upgrades (${encMeta.shortName})…`
      : `Running full analysis (${encMeta.shortName})…`;

  const abortState = { aborted: false };
  state.activeAbort = abortState;
  setBusy(true, label);
  try {
    const req = { profileText: raw, spec, encounter, mode, sources, iterations, duration };
    let data;
    if (state.backend === 'wasm') {
      data = await runWasmAnalysis(req, setProgress, abortState);
    } else {
      const resp = await apiCall('analyze', req);
      if (!resp.ok || !resp.data?.ok) {
        throw new Error(resp.data?.error || `HTTP ${resp.status}`);
      }
      data = resp.data;
    }
    renderResults(data);
  } catch (err) {
    if (abortState.aborted || err?.message === '__CANCELLED__') {
      el('runError').textContent = 'Simulation cancelled.';
      el('runError').classList.remove('hidden');
    } else {
      el('runError').textContent = err.message;
      el('runError').classList.remove('hidden');
    }
  } finally {
    if (state.activeAbort === abortState) state.activeAbort = null;
    setBusy(false);
  }
}

async function loadSample(format) {
  try {
    const { ok, status, data } = await apiCall('sample', { format });
    if (!ok || !data?.ok) throw new Error(data?.error || `HTTP ${status}`);
    el('profileInput').value = data.profileText;
    setImportCollapsed(false);
    inspectProfileInput();
  } catch (err) {
    el('parseError').textContent = `Could not load sample: ${err.message}`;
    el('parseError').classList.remove('hidden');
  }
}

async function checkHealth() {
  const pill = el('engineStatus');
  const params = new URLSearchParams(window.location.search);
  const forceWasm = params.get('wasm') === '1';
  const forceHttp = params.get('http') === '1';
  const host = window.location.hostname;
  const isLocalHost = host === 'localhost' || host === '127.0.0.1' || host === '[::1]';
  const applyHealth = (data, labelSuffix = '') => {
    state.specsByClass = data.specs || {};
    if (Array.isArray(data.encounters) && data.encounters.length > 0) {
      populateEncounterList(data.encounters);
    }
    pill.textContent = `${data.engine || 'Engine Ready'}${labelSuffix}`;
    pill.classList.add('ok');
    inspectProfileInput();
  };

  if (!forceWasm && (isLocalHost || forceHttp)) {
    try {
      const ctrl = new AbortController();
      const timer = setTimeout(() => ctrl.abort(), 1200);
      const res = await fetch('./api/health', { signal: ctrl.signal });
      clearTimeout(timer);
      const ct = (res.headers.get('content-type') || '').toLowerCase();
      if (res.ok && ct.includes('application/json')) {
        const data = await res.json();
        if (data?.ok) {
          state.backend = 'http';
          applyHealth(data);
          return;
        }
      }
    } catch { /* fall through to browser WASM engine */ }
  }

  // Static hosting (GitHub Pages) or ?wasm=1 -> boot client-side Go/WASM Web Worker
  state.backend = 'wasm';
  pill.textContent = 'Loading WASM Engine…';
  try {
    const data = await workerCall('health', {});
    if (data?.ok) {
      applyHealth(data, ` · wasm (${WASM_POOL_SIZE}t)`);
    } else {
      pill.textContent = 'WASM Engine Error';
    }
  } catch (err) {
    pill.textContent = 'Engine Offline';
    console.error('SimForever WASM init failed:', err);
  }
}

function wireEvents() {
  el('profileInput').addEventListener('input', inspectProfileInput);
  el('loadJsonSampleBtn').addEventListener('click', () => loadSample('json'));
  el('loadSimcSampleBtn').addEventListener('click', () => loadSample('simc'));
  el('clearBtn').addEventListener('click', () => {
    el('profileInput').value = '';
    setImportCollapsed(false);
    inspectProfileInput();
  });
  el('collapseImportBtn')?.addEventListener('click', () => setImportCollapsed(!state.importCollapsed));

  el('toggleTalentsBtn')?.addEventListener('click', () => {
    const drawer = el('talentsDrawer');
    if (!drawer) return;
    const willOpen = drawer.classList.contains('hidden');
    drawer.classList.toggle('hidden', !willOpen);
    if (willOpen && state.lastInspect) {
      renderTalentsDrawer(state.lastInspect);
    }
  });
  el('closeTalentsBtn')?.addEventListener('click', () => {
    el('talentsDrawer')?.classList.add('hidden');
  });

  el('runWeightsBtn').addEventListener('click', () => runAnalysis('weights'));
  el('runUpgradesBtn').addEventListener('click', () => runAnalysis('upgrades'));
  el('runAllBtn').addEventListener('click', () => runAnalysis('all'));
  el('cancelRunBtn')?.addEventListener('click', () => {
    if (!state.activeAbort) return;
    state.activeAbort.aborted = true;
    resetWasmPool();
  });

  el('copySpxBtn').addEventListener('click', async () => {
    const val = el('spxOutput').value;
    if (!val) return;
    try {
      await navigator.clipboard.writeText(val);
    } catch {
      el('spxOutput').select();
      document.execCommand('copy');
    }
    const btn = el('copySpxBtn');
    const prev = btn.textContent;
    btn.textContent = 'Copied!';
    setTimeout(() => { btn.textContent = prev; }, 1400);
  });

  document.querySelectorAll('.tab-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('.tab-btn').forEach((b) => b.classList.remove('active'));
      document.querySelectorAll('.tab-panel').forEach((p) => p.classList.remove('active'));
      btn.classList.add('active');
      el(`tab-${btn.dataset.tab}`).classList.add('active');
    });
  });

  el('toggleInspectorBtn').addEventListener('click', () => {
    el('inspectorCard').classList.toggle('hidden');
  });
  el('closeInspectorBtn').addEventListener('click', () => {
    el('inspectorCard').classList.add('hidden');
  });
  el('inspectorDecodeBtn').addEventListener('click', async () => {
    const sf1 = el('inspectorInput').value.trim();
    el('inspectorError').classList.add('hidden');
    el('inspectorOutput').classList.add('hidden');
    try {
      const { ok, status, data } = await apiCall('decode-sf1', { sf1 });
      if (!ok || !data?.ok) throw new Error(data?.error || `HTTP ${status}`);
      el('inspectorOutput').textContent = JSON.stringify(data.payload, null, 2);
      el('inspectorOutput').classList.remove('hidden');
    } catch (err) {
      el('inspectorError').textContent = err.message;
      el('inspectorError').classList.remove('hidden');
    }
  });
}

wireEvents();
renderEncounterCards();
updateEncounterInfo(false);
checkHealth();
