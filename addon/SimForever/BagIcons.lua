-- In-game Bag Upgrades arrow icons overlay for WoW Forever (Interface 16001).
local _, ns = ...
ns = ns or {}

local Scorer = ns.Scorer
local BagIcons = {}

local WOW_INV_SLOTS = {
  [0]  = 1,  [1]  = 2,  [2]  = 3,  [3]  = 15, [4]  = 5,
  [5]  = 9,  [6]  = 10, [7]  = 6,  [8]  = 7,  [9]  = 8,
  [10] = 11, [11] = 12, [12] = 13, [13] = 14, [14] = 16,
  [15] = 17, [16] = 18,
}

local lastScan = { byBagSlot = {}, bestByEquipSlot = {}, count = 0 }
local refreshQueued = false
local eventFrame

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

local function getItemStats(link)
  if not link then return {} end
  if C_Item and C_Item.GetItemStats then
    return C_Item.GetItemStats(link) or {}
  elseif GetItemStats then
    return GetItemStats(link) or {}
  end
  return {}
end

local function getEquipLoc(link)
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

local function getItemName(link)
  if not link then return nil end
  local bracket = link:match("%[(.-)%]")
  if bracket then return bracket end
  if C_Item and C_Item.GetItemInfo then
    return (C_Item.GetItemInfo(link))
  elseif GetItemInfo then
    return (GetItemInfo(link))
  end
  return nil
end

local function isItemUnique(itemId)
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
        link = link,
        equipLoc = getEquipLoc(link),
        stats = getItemStats(link),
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

function BagIcons.BuildBagEntries()
  local entries = {}
  for bag = 0, 4 do
    local n = getNumSlots(bag)
    for slot = 1, n do
      local link = getContainerLink(bag, slot)
      if link then
        local itemId = parseIdFromLink(link)
        local equipLoc = getEquipLoc(link)
        if itemId and equipLoc and Scorer.EQUIP_LOC_SLOTS[equipLoc] then
          entries[#entries + 1] = {
            bag = bag,
            slot = slot,
            id = itemId,
            link = link,
            name = getItemName(link) or ("Item #" .. tostring(itemId)),
            equipLoc = equipLoc,
            stats = getItemStats(link),
            unique = isItemUnique(itemId),
          }
        end
      end
    end
  end
  return entries
end

local function ensureArrow(button)
  if button._simForeverArrow then
    return button._simForeverArrow
  end
  if not button.CreateTexture then return nil end
  local tex = button:CreateTexture(nil, "OVERLAY")
  tex:SetSize(16, 16)
  tex:SetPoint("TOPLEFT", button, "TOPLEFT", 2, -2)

  local usedAtlas = false
  if C_Texture and C_Texture.GetAtlasInfo and C_Texture.GetAtlasInfo("bags-greenarrow") and tex.SetAtlas then
    tex:SetAtlas("bags-greenarrow", false)
    usedAtlas = true
  end
  if not usedAtlas then
    tex:SetTexture("Interface\\Buttons\\Arrow-Up-Up")
    tex:SetVertexColor(0.20, 0.92, 0.48, 1)
  end
  tex:Hide()
  button._simForeverArrow = tex
  return tex
end

local function applyToButton(button)
  if not button then return end
  local slotID = button.GetID and button:GetID()
  local bagID
  if button.GetBagID then
    bagID = button:GetBagID()
  elseif button.GetParent then
    local parent = button:GetParent()
    bagID = parent and parent.GetID and parent:GetID()
  end

  local isUpgrade = bagID ~= nil
    and slotID ~= nil
    and lastScan.byBagSlot[bagID] ~= nil
    and lastScan.byBagSlot[bagID][slotID] ~= nil

  if isUpgrade then
    local arrow = ensureArrow(button)
    if arrow then arrow:Show() end
  elseif button._simForeverArrow then
    button._simForeverArrow:Hide()
  end
end

function BagIcons.ApplyOverlays()
  -- 1. Modern combined bags frame (WoW Forever / Retail UI)
  if ContainerFrameCombinedBags and ContainerFrameCombinedBags.EnumerateValidItems then
    for _, button in ContainerFrameCombinedBags:EnumerateValidItems() do
      applyToButton(button)
    end
  end

  -- 2. Individual bag frames (ContainerFrame1..6)
  for i = 1, 6 do
    local frame = _G and _G["ContainerFrame" .. i]
    if frame then
      if frame.EnumerateValidItems then
        for _, button in frame:EnumerateValidItems() do
          applyToButton(button)
        end
      else
        local j = 1
        while true do
          local btn = _G["ContainerFrame" .. i .. "Item" .. j]
          if not btn then break end
          applyToButton(btn)
          j = j + 1
        end
      end
    end
  end
end

function BagIcons.GetLastScan()
  return lastScan
end

function BagIcons.Refresh()
  if not ns.GetActiveContext then return lastScan end
  local ctx = ns.GetActiveContext()
  if not ctx then return lastScan end
  ctx.equipped = readEquippedSnapshot()
  ctx.canDualWield = canPlayerDualWield()
  local entries = BagIcons.BuildBagEntries()
  lastScan = Scorer.ScanBagItems(ctx, entries)
  BagIcons.ApplyOverlays()
  return lastScan
end

local function scheduleRefresh()
  if refreshQueued then return end
  if C_Timer and C_Timer.After then
    refreshQueued = true
    C_Timer.After(0.05, function()
      refreshQueued = false
      BagIcons.Refresh()
    end)
  else
    BagIcons.Refresh()
  end
end

function BagIcons.Hook()
  if BagIcons._hooked then return end
  BagIcons._hooked = true

  if hooksecurefunc then
    if ContainerFrameCombinedBags and ContainerFrameCombinedBags.UpdateItems then
      hooksecurefunc(ContainerFrameCombinedBags, "UpdateItems", BagIcons.ApplyOverlays)
    end
    if ContainerFrameMixin and ContainerFrameMixin.UpdateItems then
      hooksecurefunc(ContainerFrameMixin, "UpdateItems", BagIcons.ApplyOverlays)
    end
    if ContainerFrame_Update then
      hooksecurefunc("ContainerFrame_Update", BagIcons.ApplyOverlays)
    end
  end

  if CreateFrame then
    eventFrame = CreateFrame("Frame")
    eventFrame:RegisterEvent("BAG_UPDATE_DELAYED")
    eventFrame:RegisterEvent("PLAYER_EQUIPMENT_CHANGED")
    eventFrame:RegisterEvent("PLAYER_ENTERING_WORLD")
    eventFrame:SetScript("OnEvent", function()
      scheduleRefresh()
    end)
  end

  scheduleRefresh()
end

ns.BagIcons = BagIcons
return BagIcons
