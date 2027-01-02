const SLOT_ORDER = {
  head: 0,
  neck: 1,
  shoulder: 2,
  shoulders: 2,
  back: 3,
  chest: 4,
  wrist: 5,
  wrists: 5,
  hands: 6,
  waist: 7,
  legs: 8,
  feet: 9,
  finger1: 10,
  finger2: 11,
  trinket1: 12,
  trinket2: 13,
  main_hand: 14,
  off_hand: 15,
  ranged: 16,
};

const CLASS_TOKENS = new Set([
  'warrior', 'paladin', 'hunter', 'rogue', 'priest', 'shaman', 'mage', 'warlock', 'druid',
]);

function parseSimCItem(rhs) {
  const item = { id: 0 };
  for (const raw of rhs.split(',')) {
    const part = raw.trim();
    if (part.startsWith('id=')) {
      const id = Number.parseInt(part.slice(3), 10);
      if (Number.isFinite(id)) item.id = id;
    } else if (part.startsWith('enchant_id=')) {
      const e = Number.parseInt(part.slice(11), 10);
      if (Number.isFinite(e) && e > 0) item.enchant = e;
    }
  }
  return item.id > 0 ? item : null;
}

export function parseProfile(rawInput) {
  const trimmed = String(rawInput || '').trim();
  if (!trimmed) throw new Error('Empty profile input');

  if (trimmed.startsWith('{')) {
    const data = JSON.parse(trimmed);
    if (!data.class) throw new Error('JSON profile missing "class"');
    const items = Array.from({ length: 17 }, (_, i) => {
      const it = data.gear?.items?.[i];
      return it && it.id > 0 ? { id: Number(it.id), ...(it.enchant ? { enchant: Number(it.enchant) } : {}) } : null;
    });
    return {
      flavor: data.flavor || 'forever',
      name: data.name || '',
      class: String(data.class).toLowerCase(),
      spec: String(data.spec || '').toLowerCase(),
      race: String(data.race || '').toLowerCase(),
      level: Number(data.level || 60),
      talents: String(data.talents || ''),
      gear: { items },
      bags: Array.isArray(data.bags)
        ? data.bags.filter((b) => b && b.id > 0).map((b) => ({ id: Number(b.id), ...(b.enchant ? { enchant: Number(b.enchant) } : {}) }))
        : [],
    };
  }

  // SimC-Forever text format
  const items = Array.from({ length: 17 }, () => null);
  const bags = [];
  let charClass = '';
  let name = '';
  let spec = '';
  let race = '';
  let level = 60;
  let talents = '';

  for (const rawLine of trimmed.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    if (line.startsWith('#')) {
      const unc = line.replace(/^#+\s*/, '');
      const eq = unc.indexOf('=');
      if (eq > 0) {
        const slot = unc.slice(0, eq).trim().toLowerCase();
        if (slot in SLOT_ORDER) {
          const it = parseSimCItem(unc.slice(eq + 1));
          if (it) bags.push(it);
        }
      }
      continue;
    }
    const eq = line.indexOf('=');
    if (eq <= 0) continue;
    const key = line.slice(0, eq).trim().toLowerCase();
    const val = line.slice(eq + 1).trim().replace(/^"|"$/g, '');
    if (CLASS_TOKENS.has(key)) {
      charClass = key;
      name = val;
    } else if (key === 'level') {
      level = Number.parseInt(val, 10) || 60;
    } else if (key === 'race') {
      race = val.toLowerCase();
    } else if (key === 'spec' && val.toLowerCase() !== 'unknown') {
      spec = val.toLowerCase();
    } else if (key === 'talents') {
      talents = val;
    } else if (key in SLOT_ORDER) {
      const it = parseSimCItem(val);
      if (it) items[SLOT_ORDER[key]] = it;
    }
  }

  if (!charClass) throw new Error('SimC profile missing class declaration');
  return { flavor: 'forever', name, class: charClass, spec, race, level, talents, gear: { items }, bags };
}
