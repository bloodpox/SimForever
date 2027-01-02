-- Baseline fallback stat weights derived from WoWSims Forever class presets.
-- Used ONLY before a player imports their personalized SPX1: string.
local _, ns = ...
ns = ns or {}

local Defaults = {}

Defaults.BY_CLASS = {
  WARRIOR = {
    spec = "fury",
    ref = "ap",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 8 },
    w = { str = 2.2, agi = 1.7, ap = 1.0, crit = 2.26, hit = 2.8, haste = 1.76, arp = 0.39, exp = 2.35, mhDps = 12.6, ohDps = 2.66 },
  },
  PALADIN = {
    spec = "retribution",
    ref = "ap",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 8 },
    w = { str = 2.1, agi = 1.1, ap = 1.0, sp = 0.55, crit = 2.4, hit = 3.2, haste = 1.5, mhDps = 14.0 },
  },
  HUNTER = {
    spec = "mm",
    ref = "ap",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 8 },
    w = { agi = 2.1, int = 0.4, ap = 1.0, rap = 1.0, crit = 2.6, hit = 3.4, haste = 1.9, arp = 0.45, rngDps = 11.5 },
  },
  ROGUE = {
    spec = "combat",
    ref = "ap",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 8 },
    w = { agi = 2.0, str = 1.0, ap = 1.0, crit = 2.1, hit = 3.1, haste = 2.2, exp = 2.4, arp = 0.4, mhDps = 12.0, ohDps = 3.5 },
  },
  PRIEST = {
    spec = "shadow",
    ref = "sp",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 17 },
    w = { sp = 1.0, sha = 1.0, hit = 1.6, crit = 0.6, haste = 0.85, int = 0.3, spi = 0.15, mp5 = 0.2 },
  },
  SHAMAN = {
    spec = "enhancement",
    ref = "ap",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 8 },
    w = { str = 2.0, agi = 1.5, ap = 1.0, sp = 0.6, crit = 2.2, hit = 3.1, haste = 1.9, int = 0.35, mhDps = 11.0, ohDps = 3.0 },
  },
  MAGE = {
    spec = "fire",
    ref = "sp",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 17 },
    w = { sp = 1.0, fir = 1.0, hit = 1.85, crit = 0.95, haste = 1.05, int = 0.38, spi = 0.12, mp5 = 0.18 },
  },
  WARLOCK = {
    spec = "destruction",
    ref = "sp",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 17 },
    w = { sp = 1.0, fir = 0.95, sha = 0.95, hit = 1.9, crit = 0.9, haste = 1.0, int = 0.28, spi = 0.1 },
  },
  DRUID = {
    spec = "balance",
    ref = "sp",
    caps = { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 17 },
    w = { sp = 1.0, nat = 0.7, arc = 0.7, hit = 1.75, crit = 0.88, haste = 0.92, int = 0.35, spi = 0.18, mp5 = 0.2 },
  },
}

Defaults.STAT_ORDER = {
  "str", "agi", "int", "spi", "sta",
  "ap", "rap", "fap",
  "sp", "heal", "arc", "fir", "fro", "hol", "nat", "sha", "pierce",
  "hit", "crit", "haste", "arp", "exp", "mp5",
  "mhDps", "ohDps", "rngDps",
}

Defaults.STAT_LABELS = {
  str = "Strength",
  agi = "Agility",
  sta = "Stamina",
  int = "Intellect",
  spi = "Spirit",
  ap = "Attack Power",
  rap = "Ranged AP",
  fap = "Feral AP",
  sp = "Spell Power",
  heal = "Healing Power",
  arc = "Arcane SP",
  fir = "Fire SP",
  fro = "Frost SP",
  hol = "Holy SP",
  nat = "Nature SP",
  sha = "Shadow SP",
  pierce = "Spell Piercing",
  hit = "Hit Rating",
  crit = "Crit Rating",
  haste = "Haste Rating",
  arp = "Armor Pen",
  exp = "Expertise",
  mp5 = "MP5",
  mhDps = "Main Hand DPS",
  ohDps = "Off Hand DPS",
  rngDps = "Ranged DPS",
}

function Defaults.GetForClass(classToken)
  local key = type(classToken) == "string" and classToken:upper() or "WARRIOR"
  local src = Defaults.BY_CLASS[key] or Defaults.BY_CLASS.WARRIOR
  local wCopy = {}
  for k, v in pairs(src.w) do
    wCopy[k] = v
  end
  return {
    v = 1,
    ts = 0,
    eng = "default",
    cls = key,
    spec = src.spec,
    dps = 0,
    ref = src.ref,
    caps = {
      meleeHit = src.caps.meleeHit,
      spellHit = src.caps.spellHit,
      curHit = src.caps.curHit,
      hitNeeded = src.caps.hitNeeded,
    },
    w = wCopy,
    source = "default",
  }
end

ns.Defaults = Defaults
return Defaults
