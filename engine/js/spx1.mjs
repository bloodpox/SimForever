export const SF1_PREFIX = 'SF1:';
export const SPX1_PREFIX = SF1_PREFIX;
export const LEGACY_SPX1_PREFIX = 'SPX1:';
export const SF1_VERSION = 1;
export const SPX1_VERSION = SF1_VERSION;

function bytesToBase64Url(bytes) {
  let b64;
  if (typeof Buffer !== 'undefined') {
    b64 = Buffer.from(bytes).toString('base64');
  } else {
    let bin = '';
    for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
    b64 = btoa(bin);
  }
  return b64.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function base64UrlToBytes(str) {
  const b64 = str.replace(/-/g, '+').replace(/_/g, '/');
  const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
  if (typeof Buffer !== 'undefined') {
    return new Uint8Array(Buffer.from(padded, 'base64'));
  }
  const bin = atob(padded);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function encodeSF1(payload) {
  const p = { ...payload, v: payload?.v ?? SF1_VERSION };
  if (p.v !== SF1_VERSION) {
    throw new Error(`Unsupported SF1 version: ${p.v}`);
  }
  if (!p.cls) {
    throw new Error('SF1 payload missing cls');
  }
  if (!p.w) p.w = {};
  const utf8 = new TextEncoder().encode(JSON.stringify(p));
  return SF1_PREFIX + bytesToBase64Url(utf8);
}

export function decodeSF1(input) {
  const trimmed = String(input || '').trim();
  let encoded;
  if (trimmed.startsWith(SF1_PREFIX)) {
    encoded = trimmed.slice(SF1_PREFIX.length);
  } else if (trimmed.startsWith(LEGACY_SPX1_PREFIX)) {
    encoded = trimmed.slice(LEGACY_SPX1_PREFIX.length);
  } else {
    throw new Error(`Invalid prefix (expected "${SF1_PREFIX}" or legacy "${LEGACY_SPX1_PREFIX}")`);
  }
  const bytes = base64UrlToBytes(encoded);
  const jsonText = new TextDecoder().decode(bytes);
  const payload = JSON.parse(jsonText);
  if (payload?.v !== SF1_VERSION) {
    throw new Error(`Unsupported SF1 version: ${payload?.v}`);
  }
  return payload;
}

export const encodeSPX1 = encodeSF1;
export const decodeSPX1 = decodeSF1;
