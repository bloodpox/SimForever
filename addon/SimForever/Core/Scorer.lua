-- Pure Lua 5.1 item scoring engine: exact SF1/SPX1 sim verdicts first, EP weight fallback second.
local _, ns = ...
ns = ns or {}

local Scorer = {}

-- Maps WoW GetItemStats() keys to compact SF1 stat keys.
Scorer.STAT_KEY_MAP = {
  ITEM_MOD_STRENGTH_SHORT                 = "str",
  ITEM_MOD_AGILITY_SHORT                  = "agi",
  ITEM_MOD_STAMINA_SHORT                  = "sta",
  ITEM_MOD_INTELLECT_SHORT                = "int",
  ITEM_MOD_SPIRIT_SHORT                   = "spi",
  ITEM_MOD_ATTACK_POWER_SHORT             = "ap",
  ITEM_MOD_RANGED_ATTACK_POWER_SHORT      = "rap",
  ITEM_MOD_FERAL_ATTACK_POWER_SHORT       = "fap",
  ITEM_MOD_SPELL_POWER_SHORT              = "sp",
  ITEM_MOD_SPELL_DAMAGE_DONE_SHORT        = "sp",
  ITEM_MOD_SPELL_HEALING_DONE_SHORT       = "heal",
  ITEM_MOD_HIT_RATING_SHORT               = "hit",
  ITEM_MOD_HIT_MELEE_RATING_SHORT         = "hit",
  ITEM_MOD_HIT_RANGED_RATING_SHORT        = "hit",
  ITEM_MOD_HIT_SPELL_RATING_SHORT         = "hit",
  ITEM_MOD_CRIT_RATING_SHORT              = "crit",
  ITEM_MOD_CRIT_MELEE_RATING_SHORT        = "crit",
  ITEM_MOD_CRIT_RANGED_RATING_SHORT       = "crit",
  ITEM_MOD_CRIT_SPELL_RATING_SHORT        = "crit",
  ITEM_MOD_HASTE_RATING_SHORT             = "haste",
  ITEM_MOD_HASTE_MELEE_RATING_SHORT       = "haste",
  ITEM_MOD_HASTE_RANGED_RATING_SHORT      = "haste",
  ITEM_MOD_HASTE_SPELL_RATING_SHORT       = "haste",
  ITEM_MOD_ARMOR_PENETRATION_RATING_SHORT = "arp",
  ITEM_MOD_EXPERTISE_RATING_SHORT         = "exp",
  ITEM_MOD_MANA_REGENERATION_SHORT        = "mp5",
  ITEM_MOD_POWER_REGEN0_SHORT             = "mp5",
  ITEM_MOD_SPELL_PENETRATION_SHORT        = "pierce",
  ITEM_MOD_DAMAGE_PER_SECOND_SHORT        = "dps",
}

-- WoWSims ItemSlot (0..16) -> human-readable slot label.
Scorer.SLOT_NAMES = {
  [0]  = "Head",
  [1]  = "Neck",
  [2]  = "Shoulder",
  [3]  = "Back",
  [4]  = "Chest",
  [5]  = "Wrist",
  [6]  = "Hands",
  [7]  = "Waist",
  [8]  = "Legs",
  [9]  = "Feet",
  [10] = "Finger 1",
  [11] = "Finger 2",
  [12] = "Trinket 1",
  [13] = "Trinket 2",
  [14] = "Main Hand",
  [15] = "Off Hand",
  [16] = "Ranged",
}

-- INVTYPE_* -> list of WoWSims slot indices (1-based Lua table).
Scorer.EQUIP_LOC_SLOTS = {
  INVTYPE_HEAD           = { 0 },
  INVTYPE_NECK           = { 1 },
  INVTYPE_SHOULDER       = { 2 },
  INVTYPE_CLOAK          = { 3 },
  INVTYPE_CHEST          = { 4 },
  INVTYPE_ROBE           = { 4 },
  INVTYPE_WRIST          = { 5 },
  INVTYPE_HAND           = { 6 },
  INVTYPE_WAIST          = { 7 },
  INVTYPE_LEGS           = { 8 },
  INVTYPE_FEET           = { 9 },
  INVTYPE_FINGER         = { 10, 11 },
  INVTYPE_TRINKET        = { 12, 13 },
  INVTYPE_WEAPONMAINHAND = { 14 },
  INVTYPE_WEAPON         = { 14, 15 },
  INVTYPE_2HWEAPON       = { 14 }, -- compares vs MH + OH combined
  INVTYPE_WEAPONOFFHAND  = { 15 },
  INVTYPE_SHIELD         = { 15 },
  INVTYPE_HOLDABLE       = { 15 },
  INVTYPE_RANGED         = { 16 },
  INVTYPE_RANGEDRIGHT    = { 16 },
  INVTYPE_THROWN         = { 16 },
  INVTYPE_RELIC          = { 16 },
}

-- Rating points per 1% hit in WoW Forever (matches core.HitRatingPerHitPercent).
Scorer.HIT_RATING_PER_PCT = 10

function Scorer.NormalizeStats(rawStats)
  local out = {}
  if type(rawStats) ~= "table" then return out end
  for k, v in pairs(rawStats) do
    if type(v) == "number" and v ~= 0 then
      local mapped = Scorer.STAT_KEY_MAP[k] or k
      out[mapped] = (out[mapped] or 0) + v
    end
  end
  return out
end

function Scorer.ScoreStats(normStats, weights, slotIdx)
  local total = 0
  if type(normStats) ~= "table" or type(weights) ~= "table" then
    return 0
  end
  for k, v in pairs(normStats) do
    if k == "dps" then
      if slotIdx == 15 then
        total = total + v * (weights.ohDps or 0)
      elseif slotIdx == 16 then
        total = total + v * (weights.rngDps or 0)
      else
        total = total + v * (weights.mhDps or 0)
      end
    else
      local w = weights[k]
      if type(w) == "number" then
        total = total + v * w
      end
    end
  end
  return total
end

-- Applies hit-cap discounting when candidate adds hit above remaining hitNeeded.
local function applyHitCapAdjustment(rawDelta, candHitRating, wornHitRating, weights, caps)
  local hitOverCap = false
  if not caps or type(weights.hit) ~= "number" or weights.hit <= 0 then
    return rawDelta, hitOverCap
  end
  local netHitRating = (candHitRating or 0) - (wornHitRating or 0)
  if netHitRating <= 0 then
    return rawDelta, hitOverCap
  end
  local neededPct = caps.hitNeeded or 0
  local maxUsefulRating = math.max(0, neededPct) * Scorer.HIT_RATING_PER_PCT
  if netHitRating > maxUsefulRating then
    local wastedRating = netHitRating - maxUsefulRating
    rawDelta = rawDelta - wastedRating * weights.hit
    hitOverCap = true
  end
  return rawDelta, hitOverCap
end

-- Evaluates a single candidate item against currently equipped gear.
function Scorer.EvaluateItem(ctx, candidate)
  if type(ctx) ~= "table" or type(candidate) ~= "table" then
    return nil
  end
  local spec = ctx.spec or (ctx.spx1 and ctx.spx1.spec) or ""

  -- 1. Prefer exact simulated upgrade verdict if this item ID was evaluated by WoWSims.
  if candidate.id and ctx.spx1 and ctx.spx1._byItem and ctx.spx1._byItem[candidate.id] then
    local row = ctx.spx1._byItem[candidate.id]
    local pct = row.pct or 0
    local err = row.err or 0
    local isTie = math.abs(pct) <= math.max(err, 0.05)
    -- If this item is Unique and already equipped in a DIFFERENT slot, do not flag as upgrade.
    local uniqueBlocked = false
    if (candidate.unique or row.u) and ctx.equipped then
      for s = 0, 16 do
        local worn = ctx.equipped[s]
        if s ~= row.slot and worn and worn.id == candidate.id then
          uniqueBlocked = true
          break
        end
      end
    end
    return {
      source = "sim",
      spec = spec,
      pct = pct,
      err = err,
      dps = row.dps or 0,
      tie = row.tie or 1,
      slot = row.slot,
      slotLabel = Scorer.SLOT_NAMES[row.slot] or "Equipped",
      isUpgrade = (not uniqueBlocked) and (not isTie) and pct > 0,
      isTie = isTie,
      hitOverCap = false,
      uniqueBlocked = uniqueBlocked,
    }
  end

  -- 2. Fallback: EP weight comparison against currently equipped slot(s).
  local slots = Scorer.EQUIP_LOC_SLOTS[candidate.equipLoc]
  if not slots then
    return nil
  end

  local weights = ctx.weights or (ctx.spx1 and ctx.spx1.w) or {}
  local caps = ctx.caps or (ctx.spx1 and ctx.spx1.caps)
  local equipped = ctx.equipped or {}
  local candNorm = Scorer.NormalizeStats(candidate.stats)

  local targetSlot = slots[1]
  local wornScore = 0
  local wornHit = 0
  local candScore = 0
  local slotLabel = Scorer.SLOT_NAMES[targetSlot] or "Slot"

  if candidate.equipLoc == "INVTYPE_2HWEAPON" then
    local mh = equipped[14]
    local oh = equipped[15]
    local mhStats = mh and Scorer.NormalizeStats(mh.stats) or {}
    local ohStats = oh and Scorer.NormalizeStats(oh.stats) or {}
    wornScore = Scorer.ScoreStats(mhStats, weights, 14) + Scorer.ScoreStats(ohStats, weights, 15)
    wornHit = (mhStats.hit or 0) + (ohStats.hit or 0)
    candScore = Scorer.ScoreStats(candNorm, weights, 14)
    targetSlot = 14
    slotLabel = oh and "MH + OH" or "Main Hand"
  elseif candidate.equipLoc == "INVTYPE_FINGER" or candidate.equipLoc == "INVTYPE_TRINKET" then
    local candidateSlots = slots
    -- A Unique item already equipped in one paired slot can only replace that same copy.
    if candidate.unique and candidate.id then
      for i = 1, #slots do
        local worn = equipped[slots[i]]
        if worn and worn.id == candidate.id then
          candidateSlots = { slots[i] }
          break
        end
      end
    end
    local bestDelta = nil
    for i = 1, #candidateSlots do
      local s = candidateSlots[i]
      local worn = equipped[s]
      local wStats = worn and Scorer.NormalizeStats(worn.stats) or {}
      local ws = Scorer.ScoreStats(wStats, weights, s)
      local cs = Scorer.ScoreStats(candNorm, weights, s)
      local d = cs - ws
      if bestDelta == nil or d > bestDelta then
        bestDelta = d
        targetSlot = s
        wornScore = ws
        candScore = cs
        wornHit = wStats.hit or 0
      end
    end
    slotLabel = Scorer.SLOT_NAMES[targetSlot] or slotLabel
  elseif candidate.equipLoc == "INVTYPE_WEAPON" then
    local considerSlots = { 14 }
    if ctx.canDualWield then
      considerSlots[2] = 15
    end
    if candidate.unique and candidate.id then
      for i = 1, #considerSlots do
        local worn = equipped[considerSlots[i]]
        if worn and worn.id == candidate.id then
          considerSlots = { considerSlots[i] }
          break
        end
      end
    end
    local bestDelta = nil
    for i = 1, #considerSlots do
      local s = considerSlots[i]
      local worn = equipped[s]
      local wStats = worn and Scorer.NormalizeStats(worn.stats) or {}
      local ws = Scorer.ScoreStats(wStats, weights, s)
      local cs = Scorer.ScoreStats(candNorm, weights, s)
      local d = cs - ws
      if bestDelta == nil or d > bestDelta then
        bestDelta = d
        targetSlot = s
        wornScore = ws
        candScore = cs
        wornHit = wStats.hit or 0
      end
    end
    slotLabel = Scorer.SLOT_NAMES[targetSlot] or slotLabel
  else
    local worn = equipped[targetSlot]
    local wStats = worn and Scorer.NormalizeStats(worn.stats) or {}
    wornScore = Scorer.ScoreStats(wStats, weights, targetSlot)
    wornHit = wStats.hit or 0
    candScore = Scorer.ScoreStats(candNorm, weights, targetSlot)
  end

  local rawDelta = candScore - wornScore
  local adjDelta, hitOverCap = applyHitCapAdjustment(rawDelta, candNorm.hit or 0, wornHit, weights, caps)

  local pct = 0
  if wornScore > 0 then
    pct = (adjDelta / math.max(wornScore, 1)) * 100
  elseif adjDelta > 0 then
    pct = 100
  end
  local isTie = math.abs(adjDelta) < 0.05

  return {
    source = "ep",
    spec = spec,
    deltaEp = adjDelta,
    score = candScore,
    equippedScore = wornScore,
    pct = pct,
    err = 0,
    slot = targetSlot,
    slotLabel = slotLabel,
    isUpgrade = (not isTie) and adjDelta > 0,
    isTie = isTie,
    hitOverCap = hitOverCap,
  }
end

-- Greedy unique-aware slot assignment matching the SimForever web calculator.
-- Returns assignedBySlot[slotIdx] = row, blockedBySlot[slotIdx] = { id, name, usedInSlot }.
function Scorer.AssignUniqueUpgrades(upList, equipped)
  local assignedBySlot = {}
  local blockedBySlot = {}
  if type(upList) ~= "table" then
    return assignedBySlot, blockedBySlot
  end

  local wornBySlot = {}
  if type(equipped) == "table" then
    for s = 0, 16 do
      local eq = equipped[s]
      if eq and eq.id and eq.id > 0 then
        wornBySlot[s] = eq.id
      end
    end
  end

  local sorted = {}
  for i = 1, #upList do
    local u = upList[i]
    if type(u) == "table" and u.slot ~= nil then
      local threshold = math.max(u.err or 0, 0.05)
      if (u.pct or 0) > threshold then
        sorted[#sorted + 1] = u
      end
    end
  end
  table.sort(sorted, function(a, b)
    if (a.pct or 0) ~= (b.pct or 0) then
      return (a.pct or 0) > (b.pct or 0)
    end
    return (a.id or 0) < (b.id or 0)
  end)

  local usedUniqueIds = {}
  local usedItemSlot = {}
  for i = 1, #sorted do
    local u = sorted[i]
    local s = u.slot
    if not assignedBySlot[s] then
      local skip = false
      if u.u and u.id then
        local wornElsewhere = false
        for ws, wid in pairs(wornBySlot) do
          if ws ~= s and wid == u.id then
            wornElsewhere = true
            break
          end
        end
        if usedUniqueIds[u.id] or wornElsewhere then
          if not blockedBySlot[s] then
            blockedBySlot[s] = {
              id = u.id,
              name = u.n,
              usedInSlot = usedItemSlot[u.id],
            }
          end
          skip = true
        end
      end
      if not skip then
        assignedBySlot[s] = u
        if u.id then
          usedItemSlot[u.id] = s
          if u.u then
            usedUniqueIds[u.id] = true
          end
        end
        wornBySlot[s] = u.id
      end
    end
  end

  return assignedBySlot, blockedBySlot
end

-- Evaluates all equippable bag items against current gear.
-- bagEntries: array of { bag, slot, id, link, name, equipLoc, stats, unique }
-- Returns { byBagSlot = { [bag] = { [slot] = verdict } }, bestByEquipSlot = { [equipSlot] = entryWithVerdict }, count = N }
function Scorer.ScanBagItems(ctx, bagEntries)
  local byBagSlot = {}
  local bestByEquipSlot = {}
  local count = 0
  if type(ctx) ~= "table" or type(bagEntries) ~= "table" then
    return { byBagSlot = byBagSlot, bestByEquipSlot = bestByEquipSlot, count = 0 }
  end

  for i = 1, #bagEntries do
    local entry = bagEntries[i]
    if entry and entry.bag ~= nil and entry.slot ~= nil then
      local verdict = Scorer.EvaluateItem(ctx, entry)
      if verdict and verdict.isUpgrade then
        if not byBagSlot[entry.bag] then
          byBagSlot[entry.bag] = {}
        end
        byBagSlot[entry.bag][entry.slot] = verdict
        count = count + 1

        local es = verdict.slot
        if es ~= nil then
          local prev = bestByEquipSlot[es]
          if not prev or (verdict.pct or 0) > (prev.verdict.pct or 0) then
            bestByEquipSlot[es] = {
              bag = entry.bag,
              slot = entry.slot,
              id = entry.id,
              link = entry.link,
              name = entry.name,
              verdict = verdict,
            }
          end
        end
      end
    end
  end

  return {
    byBagSlot = byBagSlot,
    bestByEquipSlot = bestByEquipSlot,
    count = count,
  }
end

ns.Scorer = Scorer
return Scorer
