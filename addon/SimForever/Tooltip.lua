-- Item tooltip verdicts powered by WoWSims Forever SF1 data.
local _, ns = ...
ns = ns or {}

local Scorer = ns.Scorer
local Tooltip = {}

local WOW_INV_SLOTS = {
  [0]  = 1,  [1]  = 2,  [2]  = 3,  [3]  = 15, [4]  = 5,
  [5]  = 9,  [6]  = 10, [7]  = 6,  [8]  = 7,  [9]  = 8,
  [10] = 11, [11] = 12, [12] = 13, [13] = 14, [14] = 16,
  [15] = 17, [16] = 18,
}

local function safeGetItemStats(link)
  if not link then return {} end
  if C_Item and C_Item.GetItemStats then
    return C_Item.GetItemStats(link) or {}
  elseif GetItemStats then
    return GetItemStats(link) or {}
  end
  return {}
end

local function safeGetEquipLoc(link)
  if not link then return nil end
  if C_Item and C_Item.GetItemInfoInstant then
    local _, _, _, equipLoc = C_Item.GetItemInfoInstant(link)
    return equipLoc
  elseif GetItemInfoInstant then
    local _, _, _, equipLoc = GetItemInfoInstant(link)
    return equipLoc
  end
  return nil
end

local function safeIsUnique(itemId)
  if not itemId then return false end
  local fn = (C_Item and C_Item.GetItemUniquenessByID) or GetItemUniquenessByID
  if fn then
    local ok, _, maxEquipped = pcall(fn, itemId)
    if ok and maxEquipped == 1 then
      return true
    end
  end
  return false
end

local function parseIdFromLink(link)
  if type(link) ~= "string" then return nil end
  return tonumber(link:match("item:(%d+)"))
end

local function readEquippedSnapshot()
  local snap = {}
  if not GetInventoryItemLink then return snap end
  for s = 0, 16 do
    local link = GetInventoryItemLink("player", WOW_INV_SLOTS[s])
    if link then
      snap[s] = {
        id = parseIdFromLink(link),
        equipLoc = safeGetEquipLoc(link),
        stats = safeGetItemStats(link),
      }
    end
  end
  return snap
end

local function canPlayerDualWield()
  if not UnitClass then return false end
  local _, cls = UnitClass("player")
  return cls == "WARRIOR" or cls == "ROGUE" or cls == "HUNTER" or cls == "SHAMAN"
end

local function formatSpecLabel(spec)
  if not spec or spec == "" then return "Spec" end
  return spec:sub(1, 1):upper() .. spec:sub(2)
end

local function onTooltipItem(tooltip)
  if not tooltip or tooltip._simForeverAdded then return end
  if not ns.GetActiveContext then return end

  local _, link = nil, nil
  if tooltip.GetItem then
    _, link = tooltip:GetItem()
  end
  if not link then return end

  local itemId = parseIdFromLink(link)
  if not itemId then return end

  local equipLoc = safeGetEquipLoc(link)
  local ctx = ns.GetActiveContext()
  if not ctx then return end

  local hasSim = ctx.spx1 and ctx.spx1._byItem and ctx.spx1._byItem[itemId]
  if not hasSim and (not equipLoc or not Scorer.EQUIP_LOC_SLOTS[equipLoc]) then
    return
  end

  ctx.equipped = readEquippedSnapshot()
  ctx.canDualWield = canPlayerDualWield()

  local verdict = Scorer.EvaluateItem(ctx, {
    id = itemId,
    equipLoc = equipLoc,
    stats = safeGetItemStats(link),
    unique = safeIsUnique(itemId),
  })
  if not verdict then return end

  tooltip._simForeverAdded = true
  local specName = formatSpecLabel(verdict.spec)
  local tag = verdict.source == "sim" and "[Simmed]" or (ctx.source == "default" and "[Default EP]" or "[EP]")
  local prefix = string.format("|cfff3d27aSimForever|r (%s, %s):", specName, verdict.slotLabel or "Slot")

  if verdict.uniqueBlocked then
    tooltip:AddDoubleLine(
      prefix,
      "Unique (already equipped)",
      0.75, 0.82, 0.90,
      0.62, 0.68, 0.76
    )
  elseif verdict.isTie then
    local extra = verdict.source == "sim" and string.format(" (±%.2f%%)", verdict.err or 0) or ""
    tooltip:AddDoubleLine(
      prefix,
      string.format("~%.2f%% tie%s %s", verdict.pct or 0, extra, tag),
      0.75, 0.82, 0.90,
      0.98, 0.75, 0.14
    )
  elseif verdict.isUpgrade then
    local extra = verdict.source == "sim" and string.format(" (±%.2f%%)", verdict.err or 0) or ""
    tooltip:AddDoubleLine(
      prefix,
      string.format("+%.2f%% upgrade%s %s", verdict.pct or 0, extra, tag),
      0.75, 0.82, 0.90,
      0.20, 0.83, 0.60
    )
  else
    tooltip:AddDoubleLine(
      prefix,
      string.format("%.2f%% %s", verdict.pct or 0, tag),
      0.75, 0.82, 0.90,
      0.62, 0.68, 0.76
    )
  end

  if verdict.hitOverCap then
    tooltip:AddLine("  Note: excess Hit above raid cap discounted", 0.98, 0.75, 0.14)
  elseif ctx.caps and (ctx.caps.hitNeeded or 0) > 0.05 and verdict.source == "sim" then
    tooltip:AddLine(string.format("  Hit cap: need +%.1f%% more Hit", ctx.caps.hitNeeded), 0.56, 0.63, 0.71)
  end
end

function Tooltip.Hook()
  if Tooltip._hooked then return end
  Tooltip._hooked = true

  if GameTooltip and GameTooltip.HookScript then
    GameTooltip:HookScript("OnTooltipCleared", function(self) self._simForeverAdded = false end)
    GameTooltip:HookScript("OnHide", function(self) self._simForeverAdded = false end)
  end
  if ItemRefTooltip and ItemRefTooltip.HookScript then
    ItemRefTooltip:HookScript("OnTooltipCleared", function(self) self._simForeverAdded = false end)
    ItemRefTooltip:HookScript("OnHide", function(self) self._simForeverAdded = false end)
  end

  if TooltipDataProcessor and TooltipDataProcessor.AddTooltipPostCall and Enum and Enum.TooltipDataType and Enum.TooltipDataType.Item then
    TooltipDataProcessor.AddTooltipPostCall(Enum.TooltipDataType.Item, onTooltipItem)
  else
    if GameTooltip and GameTooltip.HookScript then
      GameTooltip:HookScript("OnTooltipSetItem", onTooltipItem)
    end
    if ItemRefTooltip and ItemRefTooltip.HookScript then
      ItemRefTooltip:HookScript("OnTooltipSetItem", onTooltipItem)
    end
  end
end

ns.Tooltip = Tooltip
return Tooltip
