-- Movable 5-tab SimForever window (/sim) with Gilded Obsidian UX:
--   My Gear, Find Raid Upgrades, Export, Import, Weights
-- 100% original code & textures built on native WoW Forever UI primitives.
local _, ns = ...
ns = ns or {}

local Defaults = ns.Defaults
local Export = ns.Export
local Scorer = ns.Scorer
local BagIcons = ns.BagIcons
local UI = {}

local WOW_INV_SLOTS = {
  [0]  = 1,  [1]  = 2,  [2]  = 3,  [3]  = 15, [4]  = 5,
  [5]  = 9,  [6]  = 10, [7]  = 6,  [8]  = 7,  [9]  = 8,
  [10] = 11, [11] = 12, [12] = 13, [13] = 14, [14] = 16,
  [15] = 17, [16] = 18,
}

local CLASS_HEX = {
  WARRIOR = "ffc69b6d",
  PALADIN = "fff48cba",
  HUNTER  = "ffaad372",
  ROGUE   = "fffff468",
  PRIEST  = "ffffffff",
  SHAMAN  = "ff0070dd",
  MAGE    = "ff3fc7eb",
  WARLOCK = "ff8788ee",
  DRUID   = "ffff7c0a",
}

local ENC_LABELS = {
  baseline       = "Baseline",
  wild_king      = "Wild King",
  council        = "Council",
  elder_minderel = "Minderel",
}

local CAT_LABELS = {
  raids    = "|cfff3d27aRaid|r",
  dungeons = "|cff38bdf8Dungeon|r",
  quests   = "|cff4ade80Quest|r",
  rep      = "|cffc4b5fdRep|r",
  pvp      = "|cfff87171PvP|r",
  crafted  = "|cff2dd4bfCrafted|r",
  vendor   = "|cff818cf8Vendor|r",
}

-- Gilded Obsidian palette
local C_OBS_BG      = { 0.04, 0.055, 0.085, 0.98 }
local C_OBS_PANEL   = { 0.06, 0.08, 0.125, 0.96 }
local C_OBS_INPUT   = { 0.035, 0.048, 0.075, 1.0 }
local C_GOLD_BORDER = { 0.68, 0.53, 0.24, 0.95 }
local C_GOLD_DIM    = { 0.68, 0.53, 0.24, 0.36 }
local C_GOLD_FILL   = { 0.83, 0.66, 0.29, 1.0 }
local C_GOLD_BRIGHT = { 0.95, 0.82, 0.48, 1.0 }
local C_STEEL_LINE  = { 0.16, 0.20, 0.29, 1.0 }
local C_ROW_ALT     = { 1, 1, 1, 0.028 }
local C_ROW_HOVER   = { 0.83, 0.66, 0.29, 0.10 }

local ui = {
  frame = nil,
  activeTab = "gear",
  tabs = {},
  panels = {},
  gearRows = {},
  upgradeRows = {},
  weightRows = {},
  filterMode = "raids",
  showTies = false,
}

local function setBox(f, bg, border)
  if not f or not f.SetBackdrop then return end
  f:SetBackdrop({
    bgFile = "Interface\\Buttons\\WHITE8X8",
    edgeFile = "Interface\\Buttons\\WHITE8X8",
    edgeSize = 1,
  })
  local c = bg or C_OBS_BG
  local b = border or C_GOLD_DIM
  f:SetBackdropColor(c[1], c[2], c[3], c[4] or 1)
  f:SetBackdropBorderColor(b[1], b[2], b[3], b[4] or 1)
end

local function createGoldAccentLine(parent, pointA, xA, yA, pointB, xB, yB, height, alpha)
  local line = parent:CreateTexture(nil, "OVERLAY")
  line:SetPoint(pointA, xA, yA)
  line:SetPoint(pointB, xB, yB)
  line:SetHeight(height or 1)
  line:SetColorTexture(0.90, 0.72, 0.34, alpha or 0.75)
  return line
end

local function createStyledButton(parent, width, height, text, style, onClick)
  local btn = CreateFrame("Button", nil, parent, BackdropTemplateMixin and "BackdropTemplate" or nil)
  btn:SetSize(width, height)
  btn._style = style or "dark"
  btn._active = false

  local label = btn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  label:SetPoint("CENTER", 0, 0)
  label:SetText(text or "")
  btn.label = label

  local function applyState(hovered)
    if btn._style == "gold" then
      if hovered then
        setBox(btn, { 0.94, 0.78, 0.40, 1 }, { 1, 0.90, 0.60, 1 })
      else
        setBox(btn, { 0.80, 0.62, 0.25, 1 }, { 0.95, 0.82, 0.48, 1 })
      end
      label:SetTextColor(0.05, 0.06, 0.09, 1)
    elseif btn._active then
      setBox(btn, { 0.83, 0.66, 0.29, 0.24 }, C_GOLD_BORDER)
      label:SetTextColor(0.96, 0.84, 0.50, 1)
    elseif hovered then
      setBox(btn, { 0.14, 0.17, 0.24, 1 }, C_GOLD_BORDER)
      label:SetTextColor(0.96, 0.88, 0.65, 1)
    else
      setBox(btn, { 0.09, 0.115, 0.17, 1 }, C_GOLD_DIM)
      label:SetTextColor(0.86, 0.88, 0.93, 1)
    end
  end

  btn.SetActive = function(self, active)
    self._active = active and true or false
    applyState(false)
  end
  btn.SetLabel = function(self, newText)
    label:SetText(newText or "")
  end

  applyState(false)
  btn:SetScript("OnEnter", function() applyState(true) end)
  btn:SetScript("OnLeave", function() applyState(false) end)
  if onClick then
    btn:SetScript("OnClick", onClick)
  end
  return btn
end

local function createKpiCard(parent, width, titleText)
  local card = CreateFrame("Frame", nil, parent, BackdropTemplateMixin and "BackdropTemplate" or nil)
  card:SetSize(width, 46)
  setBox(card, C_OBS_PANEL, C_GOLD_DIM)
  createGoldAccentLine(card, "TOPLEFT", 10, -1, "TOPRIGHT", -10, -1, 1, 0.55)

  card.title = card:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  card.title:SetPoint("TOPLEFT", 10, -6)
  card.title:SetText(titleText)

  card.value = card:CreateFontString(nil, "OVERLAY", "GameFontHighlight")
  card.value:SetPoint("TOPLEFT", 10, -21)
  card.value:SetPoint("TOPRIGHT", -8, -21)
  card.value:SetJustifyH("LEFT")
  card.value:SetWordWrap(false)
  card.value:SetText("—")
  return card
end

local function attachRowDecor(row, idx)
  local bg = row:CreateTexture(nil, "BACKGROUND")
  bg:SetAllPoints()
  if idx % 2 == 0 then
    bg:SetColorTexture(C_ROW_ALT[1], C_ROW_ALT[2], C_ROW_ALT[3], C_ROW_ALT[4])
  else
    bg:SetColorTexture(0, 0, 0, 0)
  end
  row._baseAlt = (idx % 2 == 0)
  row._bg = bg
  row:EnableMouse(true)
  row:SetScript("OnEnter", function(self)
    self._bg:SetColorTexture(C_ROW_HOVER[1], C_ROW_HOVER[2], C_ROW_HOVER[3], C_ROW_HOVER[4])
  end)
  row:SetScript("OnLeave", function(self)
    if self._baseAlt then
      self._bg:SetColorTexture(C_ROW_ALT[1], C_ROW_ALT[2], C_ROW_ALT[3], C_ROW_ALT[4])
    else
      self._bg:SetColorTexture(0, 0, 0, 0)
    end
  end)
end

local function createIconSlot(parent, size)
  local wrap = CreateFrame("Frame", nil, parent, BackdropTemplateMixin and "BackdropTemplate" or nil)
  wrap:SetSize(size, size)
  setBox(wrap, C_OBS_INPUT, C_GOLD_DIM)
  local tex = wrap:CreateTexture(nil, "ARTWORK")
  tex:SetPoint("TOPLEFT", 1, -1)
  tex:SetPoint("BOTTOMRIGHT", -1, 1)
  tex:SetTexCoord(0.08, 0.92, 0.08, 0.92)
  wrap.tex = tex
  wrap:Hide()
  return wrap
end

local function getItemIcon(itemId, invSlot)
  if invSlot and GetInventoryItemTexture then
    local tex = GetInventoryItemTexture("player", invSlot)
    if tex then return tex end
  end
  if itemId and itemId > 0 then
    if C_Item and C_Item.GetItemIconByID then
      local tex = C_Item.GetItemIconByID(itemId)
      if tex then return tex end
    end
    if GetItemIcon then
      local tex = GetItemIcon(itemId)
      if tex then return tex end
    end
  end
  return "Interface\\Icons\\INV_Misc_QuestionMark"
end

local function createScrollEditBox(parent, width, height)
  local bg = CreateFrame("Frame", nil, parent, BackdropTemplateMixin and "BackdropTemplate" or nil)
  bg:SetSize(width, height)
  setBox(bg, C_OBS_INPUT, C_GOLD_DIM)

  local scroll = CreateFrame("ScrollFrame", nil, bg, "UIPanelScrollFrameTemplate")
  scroll:SetPoint("TOPLEFT", 8, -8)
  scroll:SetPoint("BOTTOMRIGHT", -28, 8)

  local edit = CreateFrame("EditBox", nil, scroll)
  edit:SetMultiLine(true)
  edit:SetAutoFocus(false)
  edit:SetFontObject(ChatFontNormal)
  edit:SetWidth(width - 44)
  edit:SetScript("OnEscapePressed", function(self) self:ClearFocus() end)
  scroll:SetScrollChild(edit)

  return bg, edit
end

local function parseIdFromLink(link)
  if type(link) ~= "string" then return nil end
  return tonumber(link:match("item:(%d+)"))
end

local function readEquipped()
  local eq = {}
  if not GetInventoryItemLink then return eq end
  for s = 0, 16 do
    local link = GetInventoryItemLink("player", WOW_INV_SLOTS[s])
    if link then
      eq[s] = { id = parseIdFromLink(link), link = link }
    end
  end
  return eq
end

local function resolveItemDisplay(itemId, fallbackName, isUnique)
  local link
  if C_Item and C_Item.GetItemInfo then
    local _, l = C_Item.GetItemInfo(itemId)
    link = l
  elseif GetItemInfo then
    local _, l = GetItemInfo(itemId)
    link = l
  end
  if not link and C_Item and C_Item.RequestLoadItemDataByID then
    C_Item.RequestLoadItemDataByID(itemId)
  end
  local label = link or fallbackName or ("Item #" .. tostring(itemId))
  if isUnique then
    label = label .. " |cffd8b4fe(U)|r"
  end
  return label, link
end

local function formatSpecTitle(spec)
  if not spec or spec == "" then return "Auto" end
  return spec:sub(1, 1):upper() .. spec:sub(2)
end

local function formatHitShort(caps)
  if not caps then return "|cff8c99ad—|r" end
  if (caps.hitNeeded or 0) <= 0.05 then
    return string.format("|cff34d399%.1f%% Capped|r", caps.curHit or 0)
  end
  return string.format("|cfffbbf24%.1f%% (+%.1f%%)|r", caps.curHit or 0, caps.hitNeeded or 0)
end

local function updateHeaderMeta(ctx)
  if not ui.headerMeta or not ctx then return end
  local firstName = UnitName and UnitName("player") or "Player"
  local clsHex = CLASS_HEX[ctx.cls or "WARRIOR"] or "fff3d27a"
  local split = ""
  if ctx.detectedBuild and ctx.detectedBuild.treePoints and (ctx.detectedBuild.totalPoints or 0) > 0 then
    local tp = ctx.detectedBuild.treePoints
    split = string.format(" (%d/%d/%d)", tp[1] or 0, tp[2] or 0, tp[3] or 0)
  end
  local encTag = ""
  if ctx.enc and ENC_LABELS[ctx.enc] then
    encTag = "  |cff64748b·|r  |cfff3d27a" .. ENC_LABELS[ctx.enc] .. "|r"
  end
  ui.headerMeta:SetText(string.format(
    "|c%s%s|r  |cff64748b·|r  |cffffffff%s%s|r%s",
    clsHex, firstName, formatSpecTitle(ctx.spec), split, encTag
  ))
end

local function selectTab(key)
  ui.activeTab = key
  for k, btn in pairs(ui.tabs) do
    if k == key then
      btn.underline:Show()
      btn.label:SetTextColor(C_GOLD_BRIGHT[1], C_GOLD_BRIGHT[2], C_GOLD_BRIGHT[3], 1)
      btn.bg:SetColorTexture(0.83, 0.66, 0.29, 0.14)
      ui.panels[k]:Show()
    else
      btn.underline:Hide()
      btn.label:SetTextColor(0.64, 0.70, 0.79, 1)
      btn.bg:SetColorTexture(0, 0, 0, 0)
      ui.panels[k]:Hide()
    end
  end
  if key == "gear" then
    UI.RefreshMyGear()
  elseif key == "upgrades" then
    UI.RefreshUpgrades()
  elseif key == "export" then
    UI.RefreshExport()
  elseif key == "import" then
    UI.RefreshImportMeta()
  elseif key == "weights" then
    UI.RefreshWeights()
  end
end

function UI.RefreshImportMeta()
  if not ui.importMeta then return end
  local ctx = ns.GetActiveContext()
  if not ctx or not ctx.spx1 then
    ui.importMeta:SetText("|cff8c99adNo SF1 string imported yet for this spec. Run a sim on the SimForever website and paste it above.|r")
    return
  end
  local tsText = (ctx.ts and ctx.ts > 0 and date) and date("%Y-%m-%d %H:%M", ctx.ts) or "—"
  local encLabel = (ctx.enc and ENC_LABELS[ctx.enc]) or "Baseline"
  local upCount = (ctx.spx1.up and #ctx.spx1.up) or 0
  ui.importMeta:SetText(string.format(
    "Loaded: |cfff3d27a%s|r  |  Fight: |cffffffff%s|r  |  DPS: |cff34d399%.1f|r  |  Upgrades: |cffffffff%d|r  |  %s",
    formatSpecTitle(ctx.spec), encLabel, ctx.dps or 0, upCount, tsText
  ))
end

function UI.RefreshMyGear()
  if not ui.gearKpiDps then return end
  local ctx = ns.GetActiveContext()
  if not ctx then return end
  updateHeaderMeta(ctx)

  local scan = BagIcons and BagIcons.GetLastScan() or { bestByEquipSlot = {}, count = 0 }
  local equipped = readEquipped()
  local upList = (ctx.spx1 and ctx.spx1.up) or {}
  local assignedBySlot, blockedBySlot = Scorer.AssignUniqueUpgrades(upList, equipped)

  local encTag = (ctx.enc and ENC_LABELS[ctx.enc]) or "Baseline"
  ui.gearKpiDps.value:SetText(string.format("|cfff3d27a%.1f|r |cff8c99ad%s|r", ctx.dps or 0, encTag))
  ui.gearKpiHit.value:SetText(formatHitShort(ctx.caps))
  ui.gearKpiUp.value:SetText(string.format("|cff34d399%d|r |cff8c99adbag|r  ·  |cffffffff%d|r |cff8c99adsim|r", scan.count or 0, #upList))

  local child = ui.panels.gear.scrollChild
  for s = 0, 16 do
    local row = ui.gearRows[s]
    if not row then
      row = CreateFrame("Frame", nil, child)
      row:SetSize(654, 24)
      row:SetPoint("TOPLEFT", 2, -s * 25)
      attachRowDecor(row, s)

      row.slotText = row:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
      row.slotText:SetPoint("LEFT", 6, 0)
      row.slotText:SetWidth(74)
      row.slotText:SetJustifyH("LEFT")

      row.wornIcon = createIconSlot(row, 18)
      row.wornIcon:SetPoint("LEFT", 82, 0)

      row.wornBtn = CreateFrame("Button", nil, row)
      row.wornBtn:SetSize(228, 22)
      row.wornBtn:SetPoint("LEFT", 104, 0)
      row.wornBtn.text = row.wornBtn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
      row.wornBtn.text:SetAllPoints()
      row.wornBtn.text:SetJustifyH("LEFT")
      row.wornBtn.text:SetWordWrap(false)
      row.wornBtn:SetScript("OnEnter", function(self)
        row:GetScript("OnEnter")(row)
        if self.invId and GameTooltip then
          GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
          GameTooltip:SetInventoryItem("player", self.invId)
          GameTooltip:Show()
        end
      end)
      row.wornBtn:SetScript("OnLeave", function()
        row:GetScript("OnLeave")(row)
        if GameTooltip then GameTooltip:Hide() end
      end)
      row.wornBtn:SetScript("OnClick", function(self)
        if self.link and HandleModifiedItemClick then HandleModifiedItemClick(self.link) end
      end)

      row.upIcon = createIconSlot(row, 18)
      row.upIcon:SetPoint("LEFT", 340, 0)

      row.upBtn = CreateFrame("Button", nil, row)
      row.upBtn:SetSize(284, 22)
      row.upBtn:SetPoint("LEFT", 362, 0)
      row.upBtn.text = row.upBtn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
      row.upBtn.text:SetAllPoints()
      row.upBtn.text:SetJustifyH("LEFT")
      row.upBtn.text:SetWordWrap(false)
      row.upBtn:SetScript("OnEnter", function(self)
        row:GetScript("OnEnter")(row)
        if not GameTooltip then return end
        if self.bag ~= nil and self.bagSlot ~= nil then
          GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
          GameTooltip:SetBagItem(self.bag, self.bagSlot)
          GameTooltip:Show()
        elseif self.itemId then
          GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
          GameTooltip:SetHyperlink("item:" .. tostring(self.itemId))
          GameTooltip:Show()
        end
      end)
      row.upBtn:SetScript("OnLeave", function()
        row:GetScript("OnLeave")(row)
        if GameTooltip then GameTooltip:Hide() end
      end)
      row.upBtn:SetScript("OnClick", function(self)
        if self.link and HandleModifiedItemClick then HandleModifiedItemClick(self.link) end
      end)

      ui.gearRows[s] = row
    end

    row.slotText:SetText(Scorer.SLOT_NAMES[s] or ("Slot " .. s))

    local eq = equipped[s]
    if eq and eq.link then
      row.wornBtn.invId = WOW_INV_SLOTS[s]
      row.wornBtn.link = eq.link
      row.wornBtn.text:SetText(eq.link)
      row.wornIcon.tex:SetTexture(getItemIcon(eq.id, WOW_INV_SLOTS[s]))
      row.wornIcon:Show()
    else
      row.wornBtn.invId = nil
      row.wornBtn.link = nil
      row.wornBtn.text:SetText("|cff64748bEmpty|r")
      row.wornIcon:Hide()
    end

    local bagBest = scan.bestByEquipSlot and scan.bestByEquipSlot[s]
    local simBest = assignedBySlot[s]
    local blocked = blockedBySlot[s]
    row.upBtn.bag, row.upBtn.bagSlot, row.upBtn.itemId, row.upBtn.link = nil, nil, nil, nil

    if bagBest then
      row.upBtn.bag = bagBest.bag
      row.upBtn.bagSlot = bagBest.slot
      row.upBtn.link = bagBest.link
      row.upIcon.tex:SetTexture(getItemIcon(bagBest.id, nil))
      row.upIcon:Show()
      row.upBtn.text:SetText(string.format(
        "|cff34d399[Bag]|r %s |cff34d399+%.2f%%|r",
        bagBest.link or bagBest.name or ("Item #" .. tostring(bagBest.id)),
        bagBest.verdict and bagBest.verdict.pct or 0
      ))
    elseif simBest then
      local label, link = resolveItemDisplay(simBest.id, simBest.n, simBest.u)
      row.upBtn.itemId = simBest.id
      row.upBtn.link = link
      row.upIcon.tex:SetTexture(getItemIcon(simBest.id, nil))
      row.upIcon:Show()
      row.upBtn.text:SetText(string.format("%s |cff34d399+%.2f%%|r", label, simBest.pct or 0))
    elseif blocked then
      row.upIcon:Hide()
      local usedLabel = blocked.usedInSlot ~= nil and (Scorer.SLOT_NAMES[blocked.usedInSlot] or "another slot") or "equipped"
      row.upBtn.text:SetText(string.format("|cff64748bUnique used (%s)|r", usedLabel))
    else
      row.upIcon:Hide()
      row.upBtn.text:SetText("|cff64748b—|r")
    end
  end
  child:SetHeight(17 * 25 + 8)
end

function UI.RefreshUpgrades()
  if not ui.upHeader then return end
  local ctx = ns.GetActiveContext()
  updateHeaderMeta(ctx)
  local allUp = (ctx and ctx.spx1 and ctx.spx1.up) or {}

  if #allUp == 0 then
    ui.upHeader:SetText("|cfff3d27aNo SF1 upgrade verdicts imported yet.|r Paste an SF1: string in the Import tab.")
    ui.upEmptyBtn:Show()
    for i = 1, #ui.upgradeRows do ui.upgradeRows[i]:Hide() end
    ui.panels.upgrades.scrollChild:SetHeight(80)
    return
  end
  ui.upEmptyBtn:Hide()

  local raidCount = 0
  for i = 1, #allUp do
    if allUp[i].cat == "raids" then raidCount = raidCount + 1 end
  end
  if ui.filterMode == "raids" and raidCount == 0 then
    ui.filterMode = "all"
  end

  ui.filterRaidsBtn:SetActive(ui.filterMode == "raids")
  ui.filterAllBtn:SetActive(ui.filterMode == "all")
  ui.showTiesBtn:SetActive(ui.showTies)
  ui.showTiesBtn:SetLabel(ui.showTies and "Hide Ties" or "Show Ties")

  local filtered = {}
  for i = 1, #allUp do
    local u = allUp[i]
    local catOk = (ui.filterMode == "all") or (u.cat == "raids")
    local threshold = math.max(u.err or 0, 0.05)
    local isPos = (u.pct or 0) > threshold
    if catOk and (ui.showTies or isPos) then
      filtered[#filtered + 1] = u
    end
  end

  ui.upHeader:SetText(string.format(
    "Showing |cfff3d27a%d|r of %d imported upgrades (%s)  ·  Hover for tooltip, Shift-click to link",
    #filtered, #allUp, ui.filterMode == "raids" and "Raids Only" or "All Sources"
  ))

  local child = ui.panels.upgrades.scrollChild
  for idx, u in ipairs(filtered) do
    local row = ui.upgradeRows[idx]
    if not row then
      row = CreateFrame("Frame", nil, child)
      row:SetSize(654, 24)
      row:SetPoint("TOPLEFT", 2, -(idx - 1) * 25)
      attachRowDecor(row, idx)

      row.icon = createIconSlot(row, 18)
      row.icon:SetPoint("LEFT", 4, 0)

      row.itemBtn = CreateFrame("Button", nil, row)
      row.itemBtn:SetSize(222, 22)
      row.itemBtn:SetPoint("LEFT", 26, 0)
      row.itemBtn.text = row.itemBtn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
      row.itemBtn.text:SetAllPoints()
      row.itemBtn.text:SetJustifyH("LEFT")
      row.itemBtn.text:SetWordWrap(false)
      row.itemBtn:SetScript("OnEnter", function(self)
        row:GetScript("OnEnter")(row)
        if self.itemId and GameTooltip then
          GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
          GameTooltip:SetHyperlink("item:" .. tostring(self.itemId))
          GameTooltip:Show()
        end
      end)
      row.itemBtn:SetScript("OnLeave", function()
        row:GetScript("OnLeave")(row)
        if GameTooltip then GameTooltip:Hide() end
      end)
      row.itemBtn:SetScript("OnClick", function(self)
        if self.link and HandleModifiedItemClick then HandleModifiedItemClick(self.link) end
      end)

      row.slotText = row:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
      row.slotText:SetPoint("LEFT", 252, 0)
      row.slotText:SetWidth(72)
      row.slotText:SetJustifyH("LEFT")

      row.srcText = row:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
      row.srcText:SetPoint("LEFT", 328, 0)
      row.srcText:SetWidth(210)
      row.srcText:SetJustifyH("LEFT")
      row.srcText:SetWordWrap(false)

      row.pctText = row:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
      row.pctText:SetPoint("LEFT", 542, 0)
      row.pctText:SetWidth(104)
      row.pctText:SetJustifyH("RIGHT")

      ui.upgradeRows[idx] = row
    end

    local label, link = resolveItemDisplay(u.id, u.n, u.u)
    row.icon.tex:SetTexture(getItemIcon(u.id, nil))
    row.icon:Show()
    row.itemBtn.itemId = u.id
    row.itemBtn.link = link
    row.itemBtn.text:SetText(label)
    row.slotText:SetText(Scorer.SLOT_NAMES[u.slot] or ("Slot " .. tostring(u.slot)))

    local catTag = u.cat and CAT_LABELS[u.cat]
    local src = u.src or ""
    if catTag and src ~= "" then
      row.srcText:SetText(catTag .. " · " .. src)
    elseif src ~= "" then
      row.srcText:SetText(src)
    else
      row.srcText:SetText(catTag or "—")
    end

    local pct = u.pct or 0
    local err = u.err or 0
    local isTie = math.abs(pct) <= math.max(err, 0.05)
    if isTie then
      row.pctText:SetText(string.format("|cfffbbf24~%+.2f%%|r", pct))
    elseif pct > 0 then
      row.pctText:SetText(string.format("|cff34d399%+.2f%%|r |cff64748b±%.2f|r", pct, err))
    else
      row.pctText:SetText(string.format("|cff94a3b8%+.2f%%|r", pct))
    end
    row:Show()
  end

  for i = #filtered + 1, #ui.upgradeRows do
    ui.upgradeRows[i]:Hide()
  end
  child:SetHeight(math.max(120, #filtered * 25 + 8))
end

function UI.RefreshExport()
  if not ui.exportBox then return end
  local manual = (SimForeverCharDB and SimForeverCharDB.manualSpec) or ""
  local payload = Export.BuildPayload(manual)
  local ctx = ns.GetActiveContext()
  updateHeaderMeta(ctx)

  if ui.exportBuildText then
    local tp = payload.treePoints or { 0, 0, 0 }
    local allocN = payload.allocatedTalents and #payload.allocatedTalents or 0
    local specName = formatSpecTitle(payload.spec)
    if allocN > 0 then
      ui.exportBuildText:SetText(string.format(
        "Detected build: |cfff3d27a%s|r (%d/%d/%d)  ·  |cff34d399%d|r allocated talents exported",
        specName, tp[1] or 0, tp[2] or 0, tp[3] or 0, allocN
      ))
    else
      ui.exportBuildText:SetText("|cfffbbf24No allocated talents detected — open your talent window once, then click Refresh.|r")
    end
  end

  local text = ns.Json.Encode(payload)
  ui.exportBox:SetText(text)
  ui.exportBox:HighlightText()
  ui.exportBox:SetFocus()
  ui.statusText:SetText("Export ready — press Ctrl+C and paste into the SimForever Web Calculator.")
end

function UI.RefreshWeights()
  if not ui.weightsHeader then return end
  local ctx = ns.GetActiveContext()
  if not ctx then return end
  updateHeaderMeta(ctx)

  local srcLabel = "Default WoWSims weights"
  if ctx.source == "sim" and ctx.ts and ctx.ts > 0 and date then
    srcLabel = "Simmed " .. date("%Y-%m-%d %H:%M", ctx.ts)
  elseif ctx.source == "custom" then
    srcLabel = "Custom edited weights"
  end

  ui.weightsHeader:SetText(string.format(
    "Baseline: |cfff3d27a%.1f DPS|r  |  %s  |  %s",
    ctx.dps or 0, srcLabel, formatHitShort(ctx.caps)
  ))

  local maxAbs = 0.01
  for _, statKey in ipairs(Defaults.STAT_ORDER) do
    local val = ctx.weights and ctx.weights[statKey]
    if val ~= nil and math.abs(val) > maxAbs then maxAbs = math.abs(val) end
  end

  local rowIdx = 0
  for _, statKey in ipairs(Defaults.STAT_ORDER) do
    local val = ctx.weights and ctx.weights[statKey]
    if val ~= nil then
      rowIdx = rowIdx + 1
      local row = ui.weightRows[rowIdx]
      if not row then
        row = CreateFrame("Frame", nil, ui.panels.weights.scrollChild)
        row:SetSize(646, 24)
        row:SetPoint("TOPLEFT", 2, -(rowIdx - 1) * 26)
        attachRowDecor(row, rowIdx)

        row.label = row:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
        row.label:SetPoint("LEFT", 8, 0)
        row.label:SetWidth(230)
        row.label:SetJustifyH("LEFT")

        row.input = CreateFrame("EditBox", nil, row, BackdropTemplateMixin and "BackdropTemplate" or nil)
        row.input:SetSize(78, 19)
        row.input:SetPoint("LEFT", 244, 0)
        row.input:SetFontObject(GameFontHighlightSmall)
        row.input:SetJustifyH("RIGHT")
        row.input:SetTextInsets(4, 6, 0, 0)
        row.input:SetAutoFocus(false)
        setBox(row.input, C_OBS_INPUT, C_GOLD_DIM)
        row.input:SetScript("OnEscapePressed", function(self) self:ClearFocus() end)

        row.barBg = CreateFrame("Frame", nil, row, BackdropTemplateMixin and "BackdropTemplate" or nil)
        row.barBg:SetSize(296, 10)
        row.barBg:SetPoint("LEFT", 336, 0)
        setBox(row.barBg, C_OBS_INPUT, C_STEEL_LINE)

        row.barFill = row.barBg:CreateTexture(nil, "ARTWORK")
        row.barFill:SetPoint("TOPLEFT", 1, -1)
        row.barFill:SetPoint("BOTTOMLEFT", 1, 1)
        row.barFill:SetWidth(10)
        row.barFill:SetColorTexture(0.84, 0.66, 0.29, 0.92)

        ui.weightRows[rowIdx] = row
      end
      row.statKey = statKey
      row.label:SetText(string.format("%s |cff64748b(%s)|r", Defaults.STAT_LABELS[statKey] or statKey, statKey))
      row.input:SetText(string.format("%.3f", val))
      local ratio = math.min(1, math.max(0.02, math.abs(val) / maxAbs))
      row.barFill:SetWidth(math.floor(294 * ratio))
      row:Show()
    end
  end
  for i = rowIdx + 1, #ui.weightRows do
    ui.weightRows[i]:Hide()
    ui.weightRows[i].statKey = nil
  end
  ui.panels.weights.scrollChild:SetHeight(math.max(120, rowIdx * 26 + 12))
end

function UI.RefreshVisible()
  if not ui.frame or not ui.frame:IsShown() then return end
  selectTab(ui.activeTab)
end

local function buildFrame()
  if ui.frame then return end
  local frame = CreateFrame("Frame", "SimForeverMainFrame", UIParent, BackdropTemplateMixin and "BackdropTemplate" or nil)
  ui.frame = frame
  frame:SetSize(720, 520)
  frame:SetPoint("CENTER")
  frame:SetMovable(true)
  frame:EnableMouse(true)
  frame:RegisterForDrag("LeftButton")
  frame:SetScript("OnDragStart", frame.StartMoving)
  frame:SetScript("OnDragStop", frame.StopMovingOrSizing)
  frame:SetClampedToScreen(true)
  setBox(frame, C_OBS_BG, C_GOLD_BORDER)
  frame:Hide()

  if UISpecialFrames then
    table.insert(UISpecialFrames, "SimForeverMainFrame")
  end

  -- Ornamental top gilded line
  createGoldAccentLine(frame, "TOPLEFT", 1, -1, "TOPRIGHT", -1, -1, 2, 0.95)

  -- Gilded Obsidian header bar
  local headerBar = CreateFrame("Frame", nil, frame, BackdropTemplateMixin and "BackdropTemplate" or nil)
  headerBar:SetPoint("TOPLEFT", 1, -3)
  headerBar:SetPoint("TOPRIGHT", -1, -3)
  headerBar:SetHeight(50)
  setBox(headerBar, { 0.07, 0.095, 0.145, 1 }, C_GOLD_DIM)

  local crest = CreateFrame("Frame", nil, headerBar, BackdropTemplateMixin and "BackdropTemplate" or nil)
  crest:SetSize(30, 30)
  crest:SetPoint("LEFT", 14, 0)
  setBox(crest, C_OBS_INPUT, C_GOLD_BORDER)
  local crestTex = crest:CreateTexture(nil, "ARTWORK")
  crestTex:SetPoint("TOPLEFT", 2, -2)
  crestTex:SetPoint("BOTTOMRIGHT", -2, 2)
  crestTex:SetTexture("Interface\\Icons\\Trade_Engineering")
  crestTex:SetTexCoord(0.08, 0.92, 0.08, 0.92)

  local title = headerBar:CreateFontString(nil, "OVERLAY", "GameFontHighlightLarge")
  title:SetPoint("LEFT", crest, "RIGHT", 10, 6)
  title:SetText("|cfff3d27aSimForever|r")

  local sub = headerBar:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  sub:SetPoint("LEFT", crest, "RIGHT", 10, -8)
  sub:SetText("WoW Forever · v0.4 (Beta)")

  ui.headerMeta = headerBar:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  ui.headerMeta:SetPoint("RIGHT", -42, 0)
  ui.headerMeta:SetJustifyH("RIGHT")

  local closeBtn = createStyledButton(headerBar, 24, 24, "×", "dark", function() frame:Hide() end)
  closeBtn:SetPoint("RIGHT", -10, 0)

  -- Gilded tab strip
  local tabStrip = CreateFrame("Frame", nil, frame)
  tabStrip:SetPoint("TOPLEFT", 14, -56)
  tabStrip:SetPoint("TOPRIGHT", -14, -56)
  tabStrip:SetHeight(30)
  createGoldAccentLine(tabStrip, "BOTTOMLEFT", 0, 0, "BOTTOMRIGHT", 0, 0, 1, 0.35)

  local tabDefs = {
    { key = "gear",     label = "My Gear",            width = 96 },
    { key = "upgrades", label = "Find Raid Upgrades", width = 152 },
    { key = "export",   label = "Export",             width = 92 },
    { key = "import",   label = "Import",             width = 92 },
    { key = "weights",  label = "Weights",            width = 96 },
  }
  local x = 0
  for _, def in ipairs(tabDefs) do
    local btn = CreateFrame("Button", nil, tabStrip)
    btn:SetSize(def.width, 30)
    btn:SetPoint("TOPLEFT", x, 0)
    btn.bg = btn:CreateTexture(nil, "BACKGROUND")
    btn.bg:SetAllPoints()
    btn.bg:SetColorTexture(0, 0, 0, 0)
    btn.label = btn:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
    btn.label:SetPoint("CENTER", 0, 1)
    btn.label:SetText(def.label)
    btn.underline = btn:CreateTexture(nil, "OVERLAY")
    btn.underline:SetPoint("BOTTOMLEFT", 0, 0)
    btn.underline:SetPoint("BOTTOMRIGHT", 0, 0)
    btn.underline:SetHeight(2)
    btn.underline:SetColorTexture(C_GOLD_FILL[1], C_GOLD_FILL[2], C_GOLD_FILL[3], 1)
    btn.underline:Hide()
    btn:SetScript("OnClick", function() selectTab(def.key) end)
    btn:SetScript("OnEnter", function()
      if ui.activeTab ~= def.key then
        btn.bg:SetColorTexture(0.83, 0.66, 0.29, 0.06)
      end
    end)
    btn:SetScript("OnLeave", function()
      if ui.activeTab ~= def.key then
        btn.bg:SetColorTexture(0, 0, 0, 0)
      end
    end)
    ui.tabs[def.key] = btn
    x = x + def.width + 4

    local panel = CreateFrame("Frame", nil, frame)
    panel:SetPoint("TOPLEFT", 16, -96)
    panel:SetPoint("BOTTOMRIGHT", -16, 36)
    panel:Hide()
    ui.panels[def.key] = panel
  end

  -- My Gear panel
  ui.gearKpiDps = createKpiCard(ui.panels.gear, 224, "BASELINE DPS")
  ui.gearKpiDps:SetPoint("TOPLEFT", 0, 0)
  ui.gearKpiHit = createKpiCard(ui.panels.gear, 214, "RAID HIT CAP")
  ui.gearKpiHit:SetPoint("LEFT", ui.gearKpiDps, "RIGHT", 10, 0)
  ui.gearKpiUp = createKpiCard(ui.panels.gear, 228, "UPGRADES FOUND")
  ui.gearKpiUp:SetPoint("LEFT", ui.gearKpiHit, "RIGHT", 10, 0)

  local gColSlot = ui.panels.gear:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  gColSlot:SetPoint("TOPLEFT", 6, -54)
  gColSlot:SetText("|cfff3d27aSLOT|r")
  local gColWorn = ui.panels.gear:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  gColWorn:SetPoint("TOPLEFT", 86, -54)
  gColWorn:SetText("|cfff3d27aEQUIPPED|r")
  local gColUp = ui.panels.gear:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  gColUp:SetPoint("TOPLEFT", 344, -54)
  gColUp:SetText("|cfff3d27aBEST UPGRADE (BAG / SIM)|r")

  local gScroll = CreateFrame("ScrollFrame", nil, ui.panels.gear, "UIPanelScrollFrameTemplate")
  gScroll:SetPoint("TOPLEFT", 0, -70)
  gScroll:SetPoint("BOTTOMRIGHT", -24, 34)
  local gChild = CreateFrame("Frame", nil, gScroll)
  gChild:SetSize(658, 430)
  gScroll:SetScrollChild(gChild)
  ui.panels.gear.scrollChild = gChild

  local gRefresh = createStyledButton(ui.panels.gear, 126, 24, "Refresh Bags", "dark", function()
    if BagIcons then BagIcons.Refresh() end
    UI.RefreshMyGear()
    ui.statusText:SetText("Refreshed equipped gear and bag upgrade arrows.")
  end)
  gRefresh:SetPoint("BOTTOMLEFT", 0, 0)

  -- Find Raid Upgrades panel
  ui.upHeader = ui.panels.upgrades:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  ui.upHeader:SetPoint("TOPLEFT", 2, -2)
  ui.upHeader:SetPoint("TOPRIGHT", -2, -2)
  ui.upHeader:SetJustifyH("LEFT")

  ui.filterRaidsBtn = createStyledButton(ui.panels.upgrades, 102, 22, "Raids Only", "dark", function()
    ui.filterMode = "raids"
    UI.RefreshUpgrades()
  end)
  ui.filterRaidsBtn:SetPoint("TOPLEFT", 0, -22)

  ui.filterAllBtn = createStyledButton(ui.panels.upgrades, 102, 22, "All Sources", "dark", function()
    ui.filterMode = "all"
    UI.RefreshUpgrades()
  end)
  ui.filterAllBtn:SetPoint("LEFT", ui.filterRaidsBtn, "RIGHT", 6, 0)

  ui.showTiesBtn = createStyledButton(ui.panels.upgrades, 102, 22, "Show Ties", "dark", function()
    ui.showTies = not ui.showTies
    UI.RefreshUpgrades()
  end)
  ui.showTiesBtn:SetPoint("LEFT", ui.filterAllBtn, "RIGHT", 6, 0)

  local uScroll = CreateFrame("ScrollFrame", nil, ui.panels.upgrades, "UIPanelScrollFrameTemplate")
  uScroll:SetPoint("TOPLEFT", 0, -52)
  uScroll:SetPoint("BOTTOMRIGHT", -24, 34)
  local uChild = CreateFrame("Frame", nil, uScroll)
  uChild:SetSize(658, 320)
  uScroll:SetScrollChild(uChild)
  ui.panels.upgrades.scrollChild = uChild

  ui.upEmptyBtn = createStyledButton(ui.panels.upgrades, 152, 26, "Go to Import Tab", "gold", function()
    selectTab("import")
  end)
  ui.upEmptyBtn:SetPoint("TOPLEFT", 0, -58)
  ui.upEmptyBtn:Hide()

  -- Export panel
  local expBanner = CreateFrame("Frame", nil, ui.panels.export, BackdropTemplateMixin and "BackdropTemplate" or nil)
  expBanner:SetSize(686, 28)
  expBanner:SetPoint("TOPLEFT", 0, 0)
  setBox(expBanner, C_OBS_PANEL, C_GOLD_DIM)
  ui.exportBuildText = expBanner:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  ui.exportBuildText:SetPoint("LEFT", 10, 0)
  ui.exportBuildText:SetPoint("RIGHT", -10, 0)
  ui.exportBuildText:SetJustifyH("LEFT")

  local expHint = ui.panels.export:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  expHint:SetPoint("TOPLEFT", 2, -34)
  expHint:SetText("Copy this JSON export (Ctrl+C) and paste it into the SimForever Web Calculator:")

  local expWrap, expEdit = createScrollEditBox(ui.panels.export, 686, 294)
  expWrap:SetPoint("TOPLEFT", 0, -52)
  ui.exportBox = expEdit

  local refreshBtn = createStyledButton(ui.panels.export, 112, 24, "Refresh", "dark", UI.RefreshExport)
  refreshBtn:SetPoint("BOTTOMLEFT", 0, 0)
  local selectAllBtn = createStyledButton(ui.panels.export, 112, 24, "Select All", "gold", function()
    ui.exportBox:HighlightText()
    ui.exportBox:SetFocus()
  end)
  selectAllBtn:SetPoint("LEFT", refreshBtn, "RIGHT", 8, 0)

  -- Import panel
  local impHint = ui.panels.import:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  impHint:SetPoint("TOPLEFT", 2, -2)
  impHint:SetText("Paste your |cfff3d27aSF1:...|r string (or legacy SPX1:...) from the SimForever Web Calculator:")

  local impWrap, impEdit = createScrollEditBox(ui.panels.import, 686, 288)
  impWrap:SetPoint("TOPLEFT", 0, -24)
  ui.importBox = impEdit

  local impBanner = CreateFrame("Frame", nil, ui.panels.import, BackdropTemplateMixin and "BackdropTemplate" or nil)
  impBanner:SetSize(686, 28)
  impBanner:SetPoint("TOPLEFT", 0, -318)
  setBox(impBanner, C_OBS_PANEL, C_GOLD_DIM)
  ui.importMeta = impBanner:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  ui.importMeta:SetPoint("LEFT", 10, 0)
  ui.importMeta:SetPoint("RIGHT", -10, 0)
  ui.importMeta:SetJustifyH("LEFT")

  local impBtn = createStyledButton(ui.panels.import, 136, 24, "Import SF1", "gold", function()
    local raw = ui.importBox:GetText()
    local ok, msg = ns.ImportSPX1String(raw)
    ui.statusText:SetText(msg or (ok and "Imported!" or "Import failed"))
    if ok then
      ui.importBox:SetText("")
      if BagIcons then BagIcons.Refresh() end
      selectTab("upgrades")
    else
      UI.RefreshImportMeta()
    end
  end)
  impBtn:SetPoint("BOTTOMLEFT", 0, 0)

  -- Weights panel
  ui.weightsHeader = ui.panels.weights:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
  ui.weightsHeader:SetPoint("TOPLEFT", 2, -2)
  ui.weightsHeader:SetPoint("TOPRIGHT", -2, -2)
  ui.weightsHeader:SetJustifyH("LEFT")

  local wScroll = CreateFrame("ScrollFrame", nil, ui.panels.weights, "UIPanelScrollFrameTemplate")
  wScroll:SetPoint("TOPLEFT", 0, -26)
  wScroll:SetPoint("BOTTOMRIGHT", -24, 34)
  local wChild = CreateFrame("Frame", nil, wScroll)
  wChild:SetSize(658, 280)
  wScroll:SetScrollChild(wChild)
  ui.panels.weights.scrollChild = wChild

  local saveBtn = createStyledButton(ui.panels.weights, 114, 24, "Save Edits", "gold", function()
    local custom = {}
    for _, row in ipairs(ui.weightRows) do
      if row.statKey and row:IsShown() then
        local num = tonumber(row.input:GetText())
        if num then custom[row.statKey] = num end
      end
    end
    ns.SaveCustomWeights(custom)
    if BagIcons then BagIcons.Refresh() end
    ui.statusText:SetText("Saved custom weight edits and updated bag arrows.")
    UI.RefreshWeights()
  end)
  saveBtn:SetPoint("BOTTOMLEFT", 0, 0)

  local resetBtn = createStyledButton(ui.panels.weights, 142, 24, "Reset to Imported", "dark", function()
    ns.ResetCustomWeights()
    if BagIcons then BagIcons.Refresh() end
    ui.statusText:SetText("Cleared custom edits and updated bag arrows.")
    UI.RefreshWeights()
  end)
  resetBtn:SetPoint("LEFT", saveBtn, "RIGHT", 8, 0)

  -- Footer status strip
  createGoldAccentLine(frame, "BOTTOMLEFT", 1, 28, "BOTTOMRIGHT", -1, 28, 1, 0.30)
  ui.statusText = frame:CreateFontString(nil, "OVERLAY", "GameFontDisableSmall")
  ui.statusText:SetPoint("BOTTOMLEFT", 16, 9)
  ui.statusText:SetPoint("BOTTOMRIGHT", -16, 9)
  ui.statusText:SetJustifyH("LEFT")
  ui.statusText:SetText("Ready · /sim minimap toggles button · /sim spec auto restores live talent detection.")
end

function UI.Toggle(tabKey)
  buildFrame()
  if ui.frame:IsShown() and not tabKey then
    ui.frame:Hide()
    return
  end
  if BagIcons then BagIcons.Refresh() end
  ui.frame:Show()
  local ctx = ns.GetActiveContext and ns.GetActiveContext()
  updateHeaderMeta(ctx)
  local defaultTab = (ctx and ctx.spx1) and "gear" or "export"
  selectTab(tabKey or defaultTab)
end

ns.UI = UI
return UI
