/* Classic Web Worker running SimForever's Go/WebAssembly engine 100% client-side. */
'use strict';

importScripts('./wasm/wasm_exec.js?v=0.4.5');

const WASM_URL = './wasm/simforever.wasm.gz?v=0.4.5';

let readyPromise = null;
let wasmExited = false;
let wasmExitError = null;

async function decompressIfGzip(raw) {
  const bytes = new Uint8Array(raw);
  // Sniff gzip magic bytes (0x1f 0x8b) so this works with query strings and any server Content-Encoding.
  if (bytes.length >= 2 && bytes[0] === 0x1f && bytes[1] === 0x8b) {
    if (typeof DecompressionStream === 'undefined') {
      throw new Error('Your browser does not support DecompressionStream for gzipped WASM.');
    }
    const stream = new Response(raw).body.pipeThrough(new DecompressionStream('gzip'));
    return await new Response(stream).arrayBuffer();
  }
  return raw;
}

async function fetchWasmBytes(url) {
  const res = await fetch(url);
  if (!res.ok) {
    throw new Error(`Failed to fetch ${url} (HTTP ${res.status})`);
  }
  const raw = await res.arrayBuffer();
  return await decompressIfGzip(raw);
}

function initWasm(initPayload) {
  if (wasmExited) {
    return Promise.reject(wasmExitError || new Error('SimForever WASM runtime exited.'));
  }
  if (readyPromise) return readyPromise;
  readyPromise = new Promise(async (resolve, reject) => {
    try {
      const go = new Go();
      let settled = false;
      const doneResolve = () => {
        if (!settled) {
          settled = true;
          resolve();
        }
      };
      const doneReject = (err) => {
        if (!settled) {
          settled = true;
          reject(err);
        }
      };
      self.sfWasmReady = doneResolve;

      let instance;
      if (initPayload && initPayload.module) {
        instance = await WebAssembly.instantiate(initPayload.module, go.importObject);
      } else if (initPayload && initPayload.buffer) {
        const buf = await decompressIfGzip(initPayload.buffer);
        const res = await WebAssembly.instantiate(buf, go.importObject);
        instance = res.instance;
      } else {
        const buf = await fetchWasmBytes(WASM_URL);
        const res = await WebAssembly.instantiate(buf, go.importObject);
        instance = res.instance;
      }

      go.run(instance)
        .then(() => {
          wasmExited = true;
          wasmExitError = new Error('SimForever WASM runtime exited unexpectedly.');
          doneReject(wasmExitError);
        })
        .catch((err) => {
          wasmExited = true;
          wasmExitError = err instanceof Error ? err : new Error(String(err));
          console.error('SimForever WASM exited:', err);
          doneReject(wasmExitError);
        });
    } catch (err) {
      readyPromise = null;
      reject(err);
    }
  });
  return readyPromise;
}

function callGoAsync(fnName, payload) {
  return new Promise((resolve, reject) => {
    if (wasmExited) {
      reject(wasmExitError || new Error('SimForever WASM runtime exited.'));
      return;
    }
    const fn = self[fnName];
    if (typeof fn !== 'function') {
      reject(new Error(`WASM export ${fnName} is not available.`));
      return;
    }
    let done = false;
    const cb = (raw) => {
      if (done) return;
      done = true;
      resolve(raw);
    };
    try {
      fn(JSON.stringify(payload || {}), cb);
    } catch (err) {
      if (!done) {
        done = true;
        reject(err);
      }
    }
  });
}

const ASYNC_EXPORTS = {
  prepare: 'sfPrepare',
  'run-baseline-chunk': 'sfRunBaselineChunk',
  'run-weight-lane': 'sfRunWeightLane',
  'finish-weights': 'sfFinishWeights',
  'plan-upgrades': 'sfPlanUpgrades',
  'run-upgrade-candidate': 'sfRunUpgradeCandidate',
  'select-refine': 'sfSelectRefine',
  'finish-analyze': 'sfFinishAnalyze',
};

self.onmessage = async (ev) => {
  const { id, action, payload } = ev.data || {};
  try {
    if (action === 'init') {
      await initWasm(payload);
      self.postMessage({ id, ok: true, data: { ok: true } });
      return;
    }

    await initWasm();
    if (wasmExited) {
      throw wasmExitError || new Error('SimForever WASM runtime exited.');
    }

    let raw;
    if (ASYNC_EXPORTS[action]) {
      raw = await callGoAsync(ASYNC_EXPORTS[action], payload);
    } else {
      switch (action) {
        case 'health':
          raw = self.sfHealth();
          break;
        case 'sample':
          raw = self.sfSample((payload && payload.format) || 'json');
          break;
        case 'inspect':
          raw = self.sfInspect(JSON.stringify(payload || {}));
          break;
        case 'decode-sf1':
          raw = self.sfDecodeSF1(JSON.stringify(payload || {}));
          break;
        default:
          throw new Error(`Unknown worker action: ${action}`);
      }
    }

    if (typeof raw !== 'string') {
      throw new Error(`WASM returned empty result for ${action}`);
    }
    const data = JSON.parse(raw);
    self.postMessage({ id, ok: true, data });
  } catch (err) {
    self.postMessage({ id, ok: false, error: err && err.message ? err.message : String(err) });
  }
};
