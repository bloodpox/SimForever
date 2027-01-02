/* Classic Web Worker running SimForever's Go/WebAssembly engine 100% client-side. */
'use strict';

importScripts('./wasm/wasm_exec.js');

let readyPromise = null;

async function fetchWasmBytes(url) {
  const res = await fetch(url);
  if (!res.ok) {
    throw new Error(`Failed to fetch ${url} (HTTP ${res.status})`);
  }
  const raw = await res.arrayBuffer();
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

function initWasm() {
  if (readyPromise) return readyPromise;
  readyPromise = new Promise(async (resolve, reject) => {
    try {
      const go = new Go();
      self.sfWasmReady = () => resolve();
      const buf = await fetchWasmBytes('./wasm/simforever.wasm.gz?v=0.4.1');
      const { instance } = await WebAssembly.instantiate(buf, go.importObject);
      go.run(instance).catch((err) => {
        console.error('SimForever WASM exited:', err);
      });
    } catch (err) {
      reject(err);
    }
  });
  return readyPromise;
}

self.onmessage = async (ev) => {
  const { id, action, payload } = ev.data || {};
  try {
    await initWasm();
    let raw;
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
      case 'analyze':
        raw = self.sfAnalyze(JSON.stringify(payload || {}));
        break;
      case 'decode-sf1':
        raw = self.sfDecodeSF1(JSON.stringify(payload || {}));
        break;
      default:
        throw new Error(`Unknown worker action: ${action}`);
    }
    const data = JSON.parse(raw);
    self.postMessage({ id, ok: true, data });
  } catch (err) {
    self.postMessage({ id, ok: false, error: err && err.message ? err.message : String(err) });
  }
};
