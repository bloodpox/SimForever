-- Builds a SimForever JSON Export string compatible with the SimForever Web Calculator.
-- Safe wrappers for WoW Forever 1.60.1 (Interface 16001) quirks:
--   - UnitName returns (firstName, surname) instead of (name, realm)
--   - C_Item / C_Container namespaces with global fallbacks
--   - C_Traits rank-invariant definitionId + spellId + name talent matching
local _, ns = ...
ns = ns or {}

local Json = ns.Json
local TalentData = ns.TalentData
local Export = {}

-- Maps WoW InventorySlotId -> WoWSims ItemSlot index (0..16)
local WOW_INV_SLOTS = {
  [0]  = 1,  -- Head
  [1]  = 2,  -- Neck
  [2]  = 3,  -- Shoulder
  [3]  = 15, -- Back
  [4]  = 5,  -- Chest
  [5]  = 9,  -- Wrist
  [6]  = 10, -- Hands
  [7]  = 6,  -- Waist
  [8]  = 7,  -- Legs
  [9]  = 8,  -- Feet
  [10] = 11, -- Finger1
  [11] = 12, -- Finger2
  [12] = 13, -- Trinket1
  [13] = 14, -- Trinket2
  [14] = 16, -- MainHand
  [15] = 17, -- OffHand
  [16] = 18, -- Ranged
}

local function getNumSlots(bag)
  if C_Container and C_Container.GetContainerNumSlots then
    return C_Container.GetContainerNumSlots(bag) or 0
  elseif GetContainerNumSlots then
    return GetContainerNumSlots(bag) or 0
  end
  return 0
end

local function getContainerLink(bag, slot)
  if C_Container and C_Container.GetContainerItemLink then
    return C_Container.GetContainerItemLink(bag, slot)
  elseif GetContainerItemLink then
    return GetContainerItemLink(bag, slot)
  end
  return nil
end

local function getItemEquipLoc(itemLink)
  if not itemLink then return nil end
  if C_Item and C_Item.GetItemInfoInstant then
    local _, _, _, equipLoc = C_Item.GetItemInfoInstant(itemLink)
    return equipLoc
  elseif GetItemInfoInstant then
    local _, _, _, equipLoc = GetItemInfoInstant(itemLink)
    return equipLoc
  elseif GetItemInfo then
    local _, _, _, _, _, _, _, _, equipLoc = GetItemInfo(itemLink)
    return equipLoc
  end
  return nil
end

local function getSpellDisplayName(spellId, overrideName)
  if type(overrideName) == "string" and overrideName ~= "" then
    return overrideName
  end
  if spellId and spellId > 0 then
    if C_Spell and C_Spell.GetSpellName then
      local ok, nm = pcall(C_Spell.GetSpellName, spellId)
      if ok and type(nm) == "string" and nm ~= "" then
        return nm
      end
    end
    if GetSpellInfo then
      local ok, nm = pcall(GetSpellInfo, spellId)
      if ok and type(nm) == "string" and nm ~= "" then
        return nm
      end
    end
  end
  return nil
end

local function inferSpecFromTreePoints(clsMeta, treePoints)
  if not clsMeta or not clsMeta.specs or not treePoints then return "" end
  local bestTree, bestPts = 1, (treePoints[1] or 0)
  for t = 2, 3 do
    local pts = treePoints[t] or 0
    if pts > bestPts then
      bestPts = pts
      bestTree = t
    end
  end
  if bestPts <= 0 then return "" end
  return clsMeta.specs[bestTree] or ""
end

local function buildTalentsStringFromGrid(clsMeta, treeGrid)
  if not clsMeta or not clsMeta.sizes then return "" end
  local parts = {}
  for t = 1, 3 do
    local sz = clsMeta.sizes[t] or 0
    local digits = {}
    local row = treeGrid[t] or {}
    for i = 1, sz do
      local r = row[i] or 0
      if r > 9 then r = 9 end
      digits[i] = tostring(r)
    end
    parts[t] = table.concat(digits):gsub("0+$", "")
  end
  local joined = table.concat(parts, "-")
  if joined == "--" then return "" end
  return joined
end

local function resolveActiveConfigID()
  if C_ClassTalents and C_ClassTalents.GetActiveConfigID then
    local ok, cid = pcall(C_ClassTalents.GetActiveConfigID)
    if ok and cid and cid > 0 then
      return cid
    end
  end
  if C_SpecializationInfo and C_SpecializationInfo.GetCombatConfigIDForSpecGroup then
    local activeGroup = 1
    if C_SpecializationInfo.GetActiveSpecGroup then
      local okG, g = pcall(C_SpecializationInfo.GetActiveSpecGroup)
      if okG and g and g > 0 then activeGroup = g end
    end
    local ok, cid = pcall(C_SpecializationInfo.GetCombatConfigIDForSpecGroup, activeGroup)
    if ok and cid and cid > 0 then
      return cid
    end
    if activeGroup ~= 1 then
      local ok1, cid1 = pcall(C_SpecializationInfo.GetCombatConfigIDForSpecGroup, 1)
      if ok1 and cid1 and cid1 > 0 then
        return cid1
      end
    end
  end
  return nil
end

function Export.ParseItemLink(link)
  if type(link) ~= "string" then return nil end
  local idStr, enchantStr = link:match("item:(%d+):(%d*)")
  local id = tonumber(idStr)
  if not id or id <= 0 then return nil end
  local enchant = tonumber(enchantStr)
  local entry = { id = id }
  if enchant and enchant > 0 then
    entry.enchant = enchant
  end
  return entry
end

-- Collects EVERY allocated talent (rank > 0), infers spec from the tree with the most points,
-- and builds both WoWSims Forever's talent string and detailed lookup maps (defId, spellId, list).
function Export.CollectTalents(classToken)
  if not classToken and UnitClass then
    local _, tok = UnitClass("player")
    classToken = tok
  end
  local upperClass = classToken and tostring(classToken):upper() or "WARRIOR"
  local clsMeta = TalentData and TalentData.ForClass and TalentData.ForClass(upperClass) or nil

  local treePoints = { 0, 0, 0 }
  local treeNames = clsMeta and { clsMeta.trees[1], clsMeta.trees[2], clsMeta.trees[3] } or { "Tree 1", "Tree 2", "Tree 3" }
  local treeGrid = { {}, {}, {} }
  local talentDefinitions = {}
  local talentSpells = {}
  local allocatedTalents = {}
  local seenAllocated = {}
  local totalPoints = 0
  local classicTalents = ""

  local function recordTalent(rank, defId, spellId, spellName, matched, fallbackTreeName, fallbackMax)
    if not rank or rank <= 0 then return end
    local r = math.floor(rank)
    if r <= 0 then return end

    if defId and defId > 0 then
      local k = tostring(defId)
      if not talentDefinitions[k] or r > talentDefinitions[k] then
        talentDefinitions[k] = r
      end
    end
    if spellId and spellId > 0 then
      local k = tostring(spellId)
      if not talentSpells[k] or r > talentSpells[k] then
        talentSpells[k] = r
      end
    end

    local tIdx = matched and matched.tree or nil
    local slotIdx = matched and matched.idx or 999
    local name = (matched and matched.name) or spellName or (spellId and ("Spell #" .. tostring(spellId))) or (defId and ("Talent #" .. tostring(defId))) or "Unknown Talent"
    local maxPts = (matched and matched.max) or (fallbackMax and fallbackMax > 0 and fallbackMax) or r
    if r > maxPts then r = maxPts end
    local treeName = (tIdx and treeNames[tIdx]) or fallbackTreeName or "Other"
    local canonDefId = (defId and defId > 0 and defId) or (matched and matched.defId) or 0
    local canonSpellId = (matched and matched.spellId) or (spellId and spellId > 0 and spellId) or 0

    local dedupeKey
    if matched then
      dedupeKey = string.format("m:%d:%d", matched.tree, matched.idx)
    elseif canonDefId > 0 then
      dedupeKey = "d:" .. tostring(canonDefId)
    elseif canonSpellId > 0 then
      dedupeKey = "s:" .. tostring(canonSpellId)
    else
      dedupeKey = "n:" .. treeName .. ":" .. name:lower()
    end

    local existing = seenAllocated[dedupeKey]
    if existing then
      if r > existing.points then
        local delta = r - existing.points
        existing.points = r
        totalPoints = totalPoints + delta
        if tIdx and tIdx >= 1 and tIdx <= 3 then
          treeGrid[tIdx][matched.idx] = r
          treePoints[tIdx] = treePoints[tIdx] + delta
        end
      end
      return
    end

    local rec = {
      name = name,
      tree = treeName,
      points = r,
      maxPoints = maxPts,
      spellId = canonSpellId > 0 and canonSpellId or nil,
      definitionId = canonDefId > 0 and canonDefId or nil,
      _treeOrder = tIdx or 4,
      _slotOrder = slotIdx,
    }
    seenAllocated[dedupeKey] = rec
    allocatedTalents[#allocatedTalents + 1] = rec
    totalPoints = totalPoints + r
    if tIdx and tIdx >= 1 and tIdx <= 3 then
      treeGrid[tIdx][matched.idx] = r
      treePoints[tIdx] = treePoints[tIdx] + r
    end
  end

  -- 1. WoW Forever native C_Traits API (rank-invariant definitionId matching first)
  if C_Traits and C_Traits.GetConfigInfo and C_Traits.GetTreeNodes and C_Traits.GetNodeInfo then
    local configId = resolveActiveConfigID()
    if configId then
      local okCfg, config = pcall(C_Traits.GetConfigInfo, configId)
      if okCfg and config and type(config.treeIDs) == "table" then
        -- Pre-scan subtree picker node (type == 3) so inactive subtrees don't pollute counts
        local activeSubtreeId = 0
        local allowedSubtrees = {}
        for _, treeId in ipairs(config.treeIDs) do
          local okNodes, nodeIds = pcall(C_Traits.GetTreeNodes, treeId)
          if okNodes and type(nodeIds) == "table" then
            for _, nodeId in ipairs(nodeIds) do
              local node = C_Traits.GetNodeInfo(configId, nodeId)
              if node and node.isVisible ~= false and node.maxRanks and node.maxRanks > 0 and node.type == 3 and type(node.entryIDs) == "table" then
                for _, eid in ipairs(node.entryIDs) do
                  local e = C_Traits.GetEntryInfo and C_Traits.GetEntryInfo(configId, eid)
                  if e and e.subTreeID then
                    allowedSubtrees[e.subTreeID] = true
                    if node.activeEntry and node.activeEntry.entryID == eid then
                      activeSubtreeId = e.subTreeID
                    end
                  end
                end
              end
            end
          end
        end

        for _, treeId in ipairs(config.treeIDs) do
          local okNodes, nodeIds = pcall(C_Traits.GetTreeNodes, treeId)
          if okNodes and type(nodeIds) == "table" then
            for _, nodeId in ipairs(nodeIds) do
              local node = C_Traits.GetNodeInfo(configId, nodeId)
              if node and node.type ~= 3 and node.isVisible ~= false then
                local subOk = true
                if node.subTreeID and node.subTreeID > 0 then
                  if activeSubtreeId > 0 then
                    subOk = (node.subTreeID == activeSubtreeId)
                  elseif next(allowedSubtrees) ~= nil then
                    subOk = (allowedSubtrees[node.subTreeID] == true)
                  end
                end
                if subOk then
                  local rank = (node.activeRank and node.activeRank > 0 and node.activeRank)
                    or (node.currentRank and node.currentRank > 0 and node.currentRank)
                    or node.ranksPurchased
                    or 0
                  if rank > 0 then
                    local entryID = (node.activeEntry and node.activeEntry.entryID)
                      or (node.entryIDs and node.entryIDs[1])
                    local entry = entryID and C_Traits.GetEntryInfo and C_Traits.GetEntryInfo(configId, entryID)
                    local defId = entry and entry.definitionID or nil
                    local defn = defId and C_Traits.GetDefinitionInfo and C_Traits.GetDefinitionInfo(defId)
                    local spellId = defn and defn.spellID or nil
                    local overSpellId = defn and defn.overriddenSpellID or nil
                    local spellName = getSpellDisplayName(spellId or overSpellId, defn and defn.overrideName)

                    local matched = nil
                    if clsMeta then
                      if defId and defId > 0 then matched = clsMeta.byDef[defId] end
                      if not matched and spellId and spellId > 0 then matched = clsMeta.bySpell[spellId] end
                      if not matched and overSpellId and overSpellId > 0 then matched = clsMeta.bySpell[overSpellId] end
                      if not matched and spellName then matched = clsMeta.byName[spellName:lower()] end
                    end

                    -- Also preserve canonical base spellId if matched via defId/name
                    local exportSpellId = spellId or overSpellId
                    if matched and matched.spellId and matched.spellId > 0 and (not exportSpellId or exportSpellId == 0) then
                      exportSpellId = matched.spellId
                    end
                    recordTalent(rank, defId, exportSpellId, spellName, matched, nil, node.maxRanks)
                  end
                end
              end
            end
          end
        end
      end
    end
  end

  -- 2. Classic talent tab API fallback (only if C_Traits produced zero allocated talents)
  if totalPoints == 0 and GetNumTalentTabs and GetTalentInfo then
    local okTabs, numTabs = pcall(GetNumTalentTabs)
    if okTabs and numTabs and numTabs > 0 then
      local trees = {}
      for t = 1, math.min(numTabs, 3) do
        local tabName = nil
        if GetTalentTabInfo then
          local okInfo, nm = pcall(GetTalentTabInfo, t)
          if okInfo and type(nm) == "string" and nm ~= "" then
            tabName = nm
            treeNames[t] = nm
          end
        end
        local numTalents = GetNumTalents and GetNumTalents(t) or 0
        local digits = {}
        for i = 1, numTalents do
          local name, _, _, _, rank, maxRank = GetTalentInfo(t, i)
          local r = rank or 0
          digits[i] = tostring(r)
          if r > 0 then
            local matched = nil
            if clsMeta and name then
              matched = clsMeta.byName[name:lower()]
            end
            if not matched and clsMeta then
              -- Trust tab + index order only if inside bounds
              matched = { tree = t, idx = i, name = name, max = maxRank or r, defId = 0, spellId = 0 }
            end
            recordTalent(r, nil, nil, name, matched, tabName or treeNames[t], maxRank)
          end
        end
        trees[t] = table.concat(digits):gsub("0+$", "")
      end
      local joined = table.concat(trees, "-")
      if joined ~= "--" and joined ~= "" then
        classicTalents = joined
      end
    end
  end

  table.sort(allocatedTalents, function(a, b)
    if a._treeOrder ~= b._treeOrder then return a._treeOrder < b._treeOrder end
    if a._slotOrder ~= b._slotOrder then return a._slotOrder < b._slotOrder end
    return (a.name or "") < (b.name or "")
  end)
  for i = 1, #allocatedTalents do
    allocatedTalents[i]._treeOrder = nil
    allocatedTalents[i]._slotOrder = nil
  end

  local talentsStr = buildTalentsStringFromGrid(clsMeta, treeGrid)
  if talentsStr == "" and classicTalents ~= "" then
    talentsStr = classicTalents
  end

  local detectedSpec = inferSpecFromTreePoints(clsMeta, treePoints)

  return {
    spec = detectedSpec,
    talents = talentsStr,
    treePoints = treePoints,
    treeNames = treeNames,
    totalPoints = totalPoints,
    allocatedTalents = allocatedTalents,
    talentDefinitions = talentDefinitions,
    talentSpells = talentSpells,
  }
end

function Export.DetectBuild()
  local _, classToken = UnitClass and UnitClass("player") or nil, nil
  return Export.CollectTalents(classToken)
end

function Export.BuildPayload(overrideSpec)
  local firstName, surname = UnitName("player")
  local fullName = firstName or "Player"
  if type(surname) == "string" and surname ~= "" then
    fullName = fullName .. " " .. surname
  end

  local _, classToken = UnitClass("player")
  local _, raceToken = UnitRace("player")
  local level = UnitLevel("player") or 60

  local profs = {}
  if GetProfessions and GetProfessionInfo then
    local p1, p2 = GetProfessions()
    for _, idx in ipairs({ p1, p2 }) do
      if idx then
        local name, _, rank = GetProfessionInfo(idx)
        if name then
          profs[#profs + 1] = { name = name, level = rank or 0 }
        end
      end
    end
  end

  local items = {}
  for s = 0, 16 do
    local invId = WOW_INV_SLOTS[s]
    local link = GetInventoryItemLink and GetInventoryItemLink("player", invId)
    local parsed = Export.ParseItemLink(link)
    if parsed then
      items[s + 1] = parsed
    else
      items[s + 1] = { id = 0 }
    end
  end

  local bags = {}
  local seen = {}
  for bag = 0, 4 do
    local n = getNumSlots(bag)
    for slot = 1, n do
      local link = getContainerLink(bag, slot)
      local parsed = Export.ParseItemLink(link)
      if parsed then
        local eqLoc = getItemEquipLoc(link)
        if eqLoc and eqLoc ~= "" and eqLoc ~= "INVTYPE_BAG" and eqLoc ~= "INVTYPE_NON_EQUIP" and eqLoc ~= "INVTYPE_NON_EQUIP_IGNORE" and eqLoc ~= "INVTYPE_TABARD" and eqLoc ~= "INVTYPE_BODY" then
          local key = parsed.id .. ":" .. (parsed.enchant or 0)
          if not seen[key] then
            seen[key] = true
            bags[#bags + 1] = parsed
          end
        end
      end
    end
  end

  local build = Export.CollectTalents(classToken)
  local prettyClass = classToken and (classToken:sub(1, 1):upper() .. classToken:sub(2):lower()) or "Warrior"
  local finalSpec = (overrideSpec and overrideSpec ~= "" and overrideSpec) or build.spec or ""

  local payload = {
    addon = "SimForever",
    flavor = "forever",
    version = "0.4.0-beta",
    name = fullName,
    class = prettyClass,
    spec = finalSpec,
    race = raceToken or "",
    level = level,
    professions = profs,
    gear = { items = items },
    bags = bags,
  }
  if build.talents and build.talents ~= "" then
    payload.talents = build.talents
  end
  if build.totalPoints and build.totalPoints > 0 then
    payload.treePoints = build.treePoints
  end
  if build.allocatedTalents and #build.allocatedTalents > 0 then
    payload.allocatedTalents = build.allocatedTalents
  end
  if next(build.talentDefinitions) ~= nil then
    payload.talentDefinitions = build.talentDefinitions
  end
  if next(build.talentSpells) ~= nil then
    payload.talentSpells = build.talentSpells
  end
  return payload
end

function Export.BuildJson(overrideSpec)
  return Json.Encode(Export.BuildPayload(overrideSpec))
end

ns.Export = Export
return Export
