-- Automated Lua 5.1 unit test + Go -> JS -> Lua 5.1 SF1 parity check.
-- Usage: lua5.1 addon/SimForever/tests/test_core.lua [SF1_STRING_FROM_GO]

local addonDir = "addon/SimForever"
local ns = {}

local function loadModule(relPath)
  local chunk, err = loadfile(addonDir .. "/" .. relPath)
  assert(chunk, "loadfile failed for " .. relPath .. ": " .. tostring(err))
  return chunk("SimForever", ns)
end

local Base64 = loadModule("Core/Base64.lua")
local Json = loadModule("Core/Json.lua")
local SPX1 = loadModule("Core/SPX1.lua")
local Defaults = loadModule("Core/Defaults.lua")
local TalentData = loadModule("Core/TalentData.lua")
local Scorer = loadModule("Core/Scorer.lua")

-- 1. Base64URL tests
local cases = { "", "a", "ab", "abc", "hello world!", "{\"v\":1,\"cls\":\"WARRIOR\"}" }
for _, s in ipairs(cases) do
  local enc, eErr = Base64.Encode(s)
  assert(not eErr and not enc:find("="), "Base64 encode failed for: " .. s)
  local dec, dErr = Base64.Decode(enc)
  assert(not dErr and dec == s, "Base64 round-trip mismatch: got " .. tostring(dec) .. " want " .. s)
end

-- 2. JSON round-trip tests
local obj = {
  v = 1,
  cls = "WARRIOR",
  spec = "fury",
  dps = 616.2,
  caps = { meleeHit = 8, spellHit = 17, curHit = 7, hitNeeded = 1 },
  w = { str = 2.0, ap = 1.0, crit = 4.155, hit = 3.16 },
  up = {
    { id = 17068, n = "Deathbringer", slot = 14, dps = 631.8, pct = 2.68, err = 0.23, tie = 1, cat = "raids", src = "Onyxia's Lair · Onyxia", u = true },
  },
  note = "quoted \"test\" line\n2",
}
local jStr = Json.Encode(obj)
local jOut, jErr = Json.Decode(jStr)
assert(not jErr, "Json.Decode error: " .. tostring(jErr))
assert(jOut.cls == "WARRIOR" and jOut.dps == 616.2 and jOut.up[1].id == 17068, "JSON round-trip mismatch")
assert(jOut.note == obj.note, "JSON escape round-trip mismatch")
assert(Json.Encode({ id = 0 }) == '{"id":0}', "Empty gear slot must encode as JSON object, got " .. tostring(Json.Encode({ id = 0 })))

-- 3. SF1 encode/decode + legacy SPX1 decode
local sfStr, sErr = SPX1.Encode(obj)
assert(not sErr and sfStr:sub(1, 4) == "SF1:", "SF1 Encode failed")
local sfOut, sDecErr = SPX1.Decode(sfStr)
assert(not sDecErr and sfOut.cls == "WARRIOR" and sfOut._byItem[17068].pct == 2.68, "SF1 decode/index failed")
assert(sfOut._byItem[17068].n == "Deathbringer" and sfOut._byItem[17068].cat == "raids" and sfOut._byItem[17068].u == true, "SF1 metadata fields lost")
assert(sfOut._bySlot[14] and sfOut._bySlot[14][1].id == 17068, "SF1 _bySlot index missing")

local legacyStr = "SPX1:" .. sfStr:sub(5)
local legOut, lErr = SPX1.Decode(legacyStr)
assert(not lErr and legOut.cls == "WARRIOR" and legOut._byItem[17068].pct == 2.68, "Legacy SPX1 decode failed")

-- 4. Defaults for all 9 classes
for _, cls in ipairs({ "WARRIOR", "PALADIN", "HUNTER", "ROGUE", "PRIEST", "SHAMAN", "MAGE", "WARLOCK", "DRUID" }) do
  local d = Defaults.GetForClass(cls)
  assert(d.cls == cls and d.source == "default" and next(d.w) ~= nil, "Default missing for " .. cls)
end

-- 5. Scorer tests
local ctx = {
  spec = "fury",
  weights = sfOut.w,
  caps = { meleeHit = 8, spellHit = 17, curHit = 7, hitNeeded = 1 },
  spx1 = sfOut,
  canDualWield = true,
  equipped = {
    [10] = { id = 1001, equipLoc = "INVTYPE_FINGER", stats = { ITEM_MOD_STRENGTH_SHORT = 10 } },
    [11] = { id = 1002, equipLoc = "INVTYPE_FINGER", stats = { ITEM_MOD_STRENGTH_SHORT = 20 } },
    [14] = { id = 1003, equipLoc = "INVTYPE_WEAPON", stats = { ITEM_MOD_DAMAGE_PER_SECOND_SHORT = 40, ITEM_MOD_STRENGTH_SHORT = 10 } },
    [15] = { id = 1004, equipLoc = "INVTYPE_WEAPON", stats = { ITEM_MOD_DAMAGE_PER_SECOND_SHORT = 35, ITEM_MOD_STRENGTH_SHORT = 5 } },
  },
}
ctx.weights.mhDps = 10
ctx.weights.ohDps = 3

-- 5a. Exact sim verdict takes precedence
local simV = Scorer.EvaluateItem(ctx, { id = 17068, equipLoc = "INVTYPE_WEAPON", stats = {} })
assert(simV and simV.source == "sim" and simV.isUpgrade and simV.pct == 2.68, "Exact sim verdict failed")

-- 5b. Ring compares against weaker slot (Finger 1 = 10 str)
local ringV = Scorer.EvaluateItem(ctx, { id = 9991, equipLoc = "INVTYPE_FINGER", stats = { ITEM_MOD_STRENGTH_SHORT = 15 } })
assert(ringV and ringV.source == "ep" and ringV.slot == 10 and ringV.isUpgrade, "Ring weaker-slot test failed")

-- 5c. Hit cap discounting: +20 hit rating (2%) when only 1% (10 rating) is needed
local hitV = Scorer.EvaluateItem(ctx, {
  id = 9992,
  equipLoc = "INVTYPE_FINGER",
  stats = { ITEM_MOD_STRENGTH_SHORT = 10, ITEM_MOD_HIT_RATING_SHORT = 20 },
})
assert(hitV and hitV.hitOverCap == true, "Expected hitOverCap=true")
assert(math.abs(hitV.deltaEp - 31.6) < 0.01, "Expected 10 wasted hit rating discounted, got deltaEp=" .. tostring(hitV.deltaEp))

-- 5d. 2H compares against MH + OH combined
local twoHV = Scorer.EvaluateItem(ctx, {
  id = 9993,
  equipLoc = "INVTYPE_2HWEAPON",
  stats = { ITEM_MOD_DAMAGE_PER_SECOND_SHORT = 60, ITEM_MOD_STRENGTH_SHORT = 25 },
})
assert(twoHV and twoHV.slotLabel == "MH + OH", "2H comparison slotLabel mismatch: " .. tostring(twoHV and twoHV.slotLabel))

-- 5e. Unique ring already equipped in Finger 2 must NOT suggest replacing weaker Finger 1
local uniqV = Scorer.EvaluateItem(ctx, {
  id = 1002,
  unique = true,
  equipLoc = "INVTYPE_FINGER",
  stats = { ITEM_MOD_STRENGTH_SHORT = 20 },
})
assert(uniqV and uniqV.slot == 11 and uniqV.isTie and not uniqV.isUpgrade,
  "Unique equipped ring should compare against its own slot (11) as a tie, got slot=" .. tostring(uniqV and uniqV.slot))

-- 5f. AssignUniqueUpgrades prevents a unique ring from occupying both Finger 1 and Finger 2
local assigned, blocked = Scorer.AssignUniqueUpgrades({
  { id = 280212, n = "Band of Fallen Ambition", slot = 10, pct = 4.2, err = 0.2, u = true },
  { id = 280212, n = "Band of Fallen Ambition", slot = 11, pct = 3.8, err = 0.2, u = true },
  { id = 19384,  n = "Master Dragonslayer's Ring", slot = 11, pct = 2.1, err = 0.2, u = true },
}, ctx.equipped)
assert(assigned[10] and assigned[10].id == 280212, "Expected Band in Finger 1")
assert(assigned[11] and assigned[11].id == 19384, "Expected second-best ring in Finger 2")
assert(blocked[11] and blocked[11].id == 280212 and blocked[11].usedInSlot == 10, "Expected blocked unique record for Finger 2")

-- 5g. ScanBagItems flags only genuine upgrades and respects unique equipped items
local scan = Scorer.ScanBagItems(ctx, {
  { bag = 0, slot = 1, id = 9991, link = "|Hitem:9991|h[Test Upgrade Ring]|h", name = "Test Upgrade Ring", equipLoc = "INVTYPE_FINGER", stats = { ITEM_MOD_STRENGTH_SHORT = 15 } },
  { bag = 0, slot = 2, id = 9994, link = "|Hitem:9994|h[Bad Ring]|h", name = "Bad Ring", equipLoc = "INVTYPE_FINGER", stats = { ITEM_MOD_STRENGTH_SHORT = 2 } },
  { bag = 0, slot = 3, id = 1002, link = "|Hitem:1002|h[Equipped Unique Ring]|h", name = "Equipped Unique Ring", equipLoc = "INVTYPE_FINGER", unique = true, stats = { ITEM_MOD_STRENGTH_SHORT = 20 } },
})
assert(scan.count == 1, "Expected exactly 1 bag upgrade, got " .. tostring(scan.count))
assert(scan.byBagSlot[0] and scan.byBagSlot[0][1] ~= nil, "Expected bag 0 slot 1 flagged")
assert(not scan.byBagSlot[0][2], "Downgrade ring must NOT be flagged")
assert(not scan.byBagSlot[0][3], "Duplicate unique equipped ring must NOT be flagged")
assert(scan.bestByEquipSlot[10] and scan.bestByEquipSlot[10].id == 9991, "Expected bestByEquipSlot[10] = 9991")

-- 4b. TalentData loads cleanly for all 9 classes
for _, cls in ipairs({ "WARRIOR", "PALADIN", "HUNTER", "ROGUE", "PRIEST", "SHAMAN", "MAGE", "WARLOCK", "DRUID" }) do
  local td = TalentData.ForClass(cls)
  assert(td and td.trees and #td.trees == 3 and td.specs and #td.specs == 3 and next(td.byDef) ~= nil, "TalentData missing for " .. cls)
end

-- 5h. Export.BuildPayload matches rank-invariant definitionId, infers spec from highest-point tree,
--     and exports EVERY allocated talent with points & maxPoints.
local Export = loadModule("Export.lua")
local origUnitName, origUnitClass, origUnitRace, origUnitLevel = UnitName, UnitClass, UnitRace, UnitLevel
local origSpecInfo, origTraits, origClassTalents = C_SpecializationInfo, C_Traits, C_ClassTalents
local origGetNumTalentTabs, origGetTalentTabInfo, origGetNumTalents, origGetTalentInfo = GetNumTalentTabs, GetTalentTabInfo, GetNumTalents, GetTalentInfo
UnitName = function() return "WarlockTest", "" end
UnitClass = function() return "Warlock", "WARLOCK" end
UnitRace = function() return "Orc", "Orc" end
UnitLevel = function() return 60 end
C_ClassTalents = { GetActiveConfigID = function() return 42 end }
C_SpecializationInfo = {
  GetActiveSpecGroup = function() return 1 end,
  GetCombatConfigIDForSpecGroup = function() return 42 end,
}

-- Affliction heavy: Suppression 5/5 (defId=135456, Rank-5 spellId=18178 NOT base 18174!),
-- Improved Corruption 5/5 (defId=135455), Shadow Mastery 5/5 (defId=135440), Wrack 1/1 (defId=135439),
-- vs Destruction: Improved Shadow Bolt 5/5 (defId=135403) => 16/0/5 => "affliction"
local wlMeta = TalentData.ForClass("WARLOCK")
local defImpCorr = wlMeta.byName["improved corruption"].defId
local defSM = wlMeta.byName["shadow mastery"].defId
local defWrack = wlMeta.byName["wrack"].defId
local defISB = wlMeta.byName["improved shadow bolt"].defId
local defBane = wlMeta.byName["bane"].defId
local defRuin = wlMeta.byName["ruin"].defId
local defConflag = wlMeta.byName["conflagrate"].defId
local defDemoEmb = wlMeta.byName["demonic embrace"].defId
local defUnholy = wlMeta.byName["unholy power"].defId
local defDemoPact = wlMeta.byName["demonic pact"].defId

local function makeMockTraits(nodeSpecs)
  local entries, defs = {}, {}
  for i, nsItem in ipairs(nodeSpecs) do
    entries[100 + i] = { definitionID = 200 + i }
    defs[200 + i] = { spellID = nsItem.spellId, overrideName = nsItem.name }
    if nsItem.defId then
      entries[100 + i].definitionID = nsItem.defId
      defs[nsItem.defId] = { spellID = nsItem.spellId, overrideName = nsItem.name }
    end
  end
  C_Traits = {
    GetConfigInfo = function(cid)
      if cid == 42 then return { treeIDs = { 100 } } end
    end,
    GetTreeNodes = function(tid)
      if tid ~= 100 then return {} end
      local ids = {}
      for i = 1, #nodeSpecs do ids[i] = i end
      return ids
    end,
    GetNodeInfo = function(_, nid)
      local s = nodeSpecs[nid]
      if not s then return { activeRank = 0 } end
      return { activeRank = s.rank, maxRanks = s.max or s.rank, isVisible = true, activeEntry = { entryID = 100 + nid } }
    end,
    GetEntryInfo = function(_, eid) return entries[eid] end,
    GetDefinitionInfo = function(did) return defs[did] end,
  }
end

makeMockTraits({
  { defId = 135456, spellId = 18178, rank = 5, max = 5 }, -- Suppression Rank-5 spellId!
  { defId = defImpCorr, spellId = 99999, rank = 5, max = 5 },
  { defId = defSM, spellId = 99998, rank = 5, max = 5 },
  { defId = defWrack, spellId = 1316697, rank = 1, max = 1 },
  { defId = defISB, spellId = 17793, rank = 5, max = 5 },
})
local expPayload = Export.BuildPayload("")
assert(expPayload.spec == "affliction", "Expected affliction from 16/0/5 treePoints, got " .. tostring(expPayload.spec))
assert(expPayload.treePoints[1] == 16 and expPayload.treePoints[2] == 0 and expPayload.treePoints[3] == 5, "Expected treePoints 16/0/5")
assert(expPayload.allocatedTalents and #expPayload.allocatedTalents == 5, "Expected 5 allocatedTalents, got " .. tostring(expPayload.allocatedTalents and #expPayload.allocatedTalents))
assert(expPayload.talentDefinitions and expPayload.talentDefinitions["135456"] == 5, "Expected Suppression defId 135456=5")
local expJson = Json.Encode(expPayload)
assert(expJson:find('"allocatedTalents":', 1, true), "Expected allocatedTalents in JSON")
assert(expJson:find('"Suppression"', 1, true), "Expected Suppression name in JSON")

-- Verify Destruction wins when Destro has most points
makeMockTraits({
  { defId = 135456, spellId = 18178, rank = 5, max = 5 },
  { defId = defISB, spellId = 17793, rank = 5, max = 5 },
  { defId = defBane, spellId = 17788, rank = 5, max = 5 },
  { defId = defRuin, spellId = 17959, rank = 5, max = 5 },
  { defId = defConflag, spellId = 1293817, rank = 1, max = 1 },
})
local destroBuild = Export.CollectTalents("WARLOCK")
assert(destroBuild.spec == "destruction" and destroBuild.treePoints[3] == 16, "Expected destruction from 5/0/16, got " .. tostring(destroBuild.spec))

-- Verify Demonology wins when Demo has most points
makeMockTraits({
  { defId = defDemoEmb, spellId = 18697, rank = 5, max = 5 },
  { defId = defUnholy, spellId = 18769, rank = 5, max = 5 },
  { defId = defDemoPact, spellId = 425464, rank = 1, max = 1 },
  { defId = defISB, spellId = 17793, rank = 5, max = 5 },
})
local demoBuild = Export.CollectTalents("WARLOCK")
assert(demoBuild.spec == "demonology" and demoBuild.treePoints[2] == 11, "Expected demonology from 0/11/5, got " .. tostring(demoBuild.spec))

-- Verify Classic fallback also detects spec and exports allocatedTalents
C_Traits = nil
C_ClassTalents = nil
C_SpecializationInfo = nil
GetNumTalentTabs = function() return 3 end
GetTalentTabInfo = function(t) return ({ "Affliction", "Demonology", "Destruction" })[t] end
GetNumTalents = function(t) return ({ 2, 1, 1 })[t] end
GetTalentInfo = function(t, i)
  if t == 1 and i == 1 then return "Suppression", "", 1, 2, 5, 5 end
  if t == 1 and i == 2 then return "Improved Corruption", "", 1, 3, 5, 5 end
  if t == 3 and i == 1 then return "Improved Shadow Bolt", "", 1, 2, 3, 5 end
  return "Unused", "", 1, 1, 0, 5
end
local classicBuild = Export.CollectTalents("WARLOCK")
assert(classicBuild.spec == "affliction" and classicBuild.totalPoints == 13 and #classicBuild.allocatedTalents == 3,
  "Classic fallback failed: spec=" .. tostring(classicBuild.spec) .. " total=" .. tostring(classicBuild.totalPoints))

UnitName, UnitClass, UnitRace, UnitLevel = origUnitName, origUnitClass, origUnitRace, origUnitLevel
C_SpecializationInfo, C_Traits, C_ClassTalents = origSpecInfo, origTraits, origClassTalents
GetNumTalentTabs, GetTalentTabInfo, GetNumTalents, GetTalentInfo = origGetNumTalentTabs, origGetTalentTabInfo, origGetNumTalents, origGetTalentInfo

-- 5i. MinimapButton angle-to-offset math
local MinimapButton = loadModule("MinimapButton.lua")
local mx0, my0 = MinimapButton.CoordsForAngle(0, 80)
assert(math.abs(mx0 - 80) < 0.001 and math.abs(my0) < 0.001, "Expected CoordsForAngle(0, 80) == (80, 0)")
local mx90, my90 = MinimapButton.CoordsForAngle(90, 80)
assert(math.abs(mx90) < 0.001 and math.abs(my90 - 80) < 0.001, "Expected CoordsForAngle(90, 80) == (0, 80)")
local mx225, my225 = MinimapButton.CoordsForAngle(225, 80)
assert(mx225 < 0 and my225 < 0 and math.abs((mx225 * mx225 + my225 * my225) - 6400) < 0.01, "Expected CoordsForAngle(225, 80) in SW quadrant on radius 80")

-- 6. Optional live Go SF1 string parity check
local goSf = arg and arg[1]
if goSf and goSf ~= "" then
  assert(goSf:sub(1, 4) == "SF1:", "Expected SF1: prefix from Go engine")
  local goOut, gErr = SPX1.Decode(goSf)
  assert(not gErr, "Lua failed to decode live Go SF1: " .. tostring(gErr))
  assert(goOut.cls == "WARRIOR" and goOut.spec == "fury" and goOut.dps > 0, "Unexpected live Go SF1 fields")
  assert(goOut.w.ap == 1, "Expected ap=1 in live Go SF1")
  assert(goOut.caps.curHit == 7 and goOut.caps.hitNeeded == 1, "Expected curHit=7, hitNeeded=1")
  assert(goOut.up and #goOut.up > 0 and goOut.up[1].n and goOut.up[1].cat and goOut.up[1].src, "Expected metadata (n, cat, src) in live Go SF1")
  print(string.format("Cross-language Go -> Lua 5.1 SF1 decode OK: %s %s dps=%.1f upgrades=%d",
    goOut.cls, goOut.spec, goOut.dps, #goOut.up))
end

print("All Lua 5.1 SimForever v0.2 core tests passed!")
