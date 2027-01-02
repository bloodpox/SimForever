-- Draggable, zero-dependency minimap button for SimForever (/sim minimap).
local _, ns = ...
ns = ns or {}

local MinimapButton = {}
local DEFAULT_ANGLE = 225
local DEFAULT_RADIUS = 80
local button

function MinimapButton.CoordsForAngle(angleDeg, radius)
  local rad = math.rad(angleDeg or DEFAULT_ANGLE)
  local r = radius or DEFAULT_RADIUS
  return math.cos(rad) * r, math.sin(rad) * r
end

function MinimapButton.EnsureConfig()
  if type(SimForeverDB) ~= "table" then SimForeverDB = {} end
  if type(SimForeverDB.minimap) ~= "table" then SimForeverDB.minimap = {} end
  if type(SimForeverDB.minimap.angle) ~= "number" then
    SimForeverDB.minimap.angle = DEFAULT_ANGLE
  end
  if type(SimForeverDB.minimap.hide) ~= "boolean" then
    SimForeverDB.minimap.hide = false
  end
  return SimForeverDB.minimap
end

function MinimapButton.UpdatePosition()
  if not button or not Minimap then return end
  local cfg = MinimapButton.EnsureConfig()
  local x, y = MinimapButton.CoordsForAngle(cfg.angle, DEFAULT_RADIUS)
  button:ClearAllPoints()
  button:SetPoint("CENTER", Minimap, "CENTER", x, y)
end

function MinimapButton.SetHidden(hide)
  local cfg = MinimapButton.EnsureConfig()
  cfg.hide = hide and true or false
  if button then
    if cfg.hide then
      button:Hide()
    else
      MinimapButton.UpdatePosition()
      button:Show()
    end
  end
  return not cfg.hide
end

function MinimapButton.Toggle()
  local cfg = MinimapButton.EnsureConfig()
  return MinimapButton.SetHidden(not cfg.hide)
end

local function onDragUpdate()
  if not Minimap or not GetCursorPosition then return end
  local mx, my = GetCursorPosition()
  local scale = Minimap:GetEffectiveScale() or 1
  local cx, cy = Minimap:GetCenter()
  if not cx or not cy then return end
  local angle = math.deg(math.atan2((my / scale) - cy, (mx / scale) - cx))
  local cfg = MinimapButton.EnsureConfig()
  cfg.angle = angle
  MinimapButton.UpdatePosition()
end

local function showTooltip(self)
  if not GameTooltip then return end
  GameTooltip:SetOwner(self, "ANCHOR_LEFT")
  GameTooltip:ClearLines()
  GameTooltip:AddLine("|cfff3d27aSimForever|r |cff8c99adv0.4 Beta|r", 1, 1, 1)

  if ns.GetActiveContext then
    local ctx = ns.GetActiveContext()
    if ctx then
      local specName = (ctx.spec and ctx.spec ~= "") and (ctx.spec:sub(1, 1):upper() .. ctx.spec:sub(2)) or "Auto"
      local split = ""
      if ctx.detectedBuild and ctx.detectedBuild.treePoints and (ctx.detectedBuild.totalPoints or 0) > 0 then
        local tp = ctx.detectedBuild.treePoints
        split = string.format(" (%d/%d/%d)", tp[1] or 0, tp[2] or 0, tp[3] or 0)
      end
      GameTooltip:AddDoubleLine("Spec:", specName .. split, 0.7, 0.78, 0.88, 1, 1, 1)
      if ctx.dps and ctx.dps > 0 then
        GameTooltip:AddDoubleLine("Baseline DPS:", string.format("%.1f", ctx.dps), 0.7, 0.78, 0.88, 0.2, 0.83, 0.6)
      end
    end
  end

  if ns.BagIcons and ns.BagIcons.GetLastScan then
    local scan = ns.BagIcons.GetLastScan()
    if scan and scan.count then
      GameTooltip:AddDoubleLine("Bag Upgrades:", tostring(scan.count), 0.7, 0.78, 0.88, 0.2, 0.83, 0.6)
    end
  end

  GameTooltip:AddLine(" ")
  GameTooltip:AddLine("|cfff3d27aLeft-Click:|r Open SimForever", 0.9, 0.9, 0.9)
  GameTooltip:AddLine("|cfff3d27aRight-Click:|r Quick Export JSON", 0.9, 0.9, 0.9)
  GameTooltip:AddLine("|cfff3d27aDrag:|r Move around minimap", 0.9, 0.9, 0.9)
  GameTooltip:Show()
end

function MinimapButton.Init()
  if button or not CreateFrame or not Minimap then return end
  local cfg = MinimapButton.EnsureConfig()

  button = CreateFrame("Button", "SimForeverMinimapButton", Minimap)
  button:SetSize(31, 31)
  button:SetFrameStrata("MEDIUM")
  button:SetFrameLevel(8)
  button:SetClampedToScreen(true)
  button:RegisterForClicks("LeftButtonUp", "RightButtonUp")
  button:RegisterForDrag("LeftButton")

  local bg = button:CreateTexture(nil, "BACKGROUND")
  bg:SetTexture("Interface\\Minimap\\UI-Minimap-Background")
  bg:SetSize(20, 20)
  bg:SetPoint("CENTER", 0, 1)

  local icon = button:CreateTexture(nil, "ARTWORK")
  icon:SetTexture("Interface\\Icons\\Trade_Engineering")
  icon:SetTexCoord(0.08, 0.92, 0.08, 0.92)
  icon:SetSize(18, 18)
  icon:SetPoint("CENTER", 0, 1)

  local border = button:CreateTexture(nil, "OVERLAY")
  border:SetTexture("Interface\\Minimap\\MiniMap-TrackingBorder")
  border:SetSize(54, 54)
  border:SetPoint("TOPLEFT", 0, 0)

  button:SetHighlightTexture("Interface\\Minimap\\UI-Minimap-ZoomButton-Highlight", "ADD")

  button:SetScript("OnClick", function(_, mouseBtn)
    if not ns.UI or not ns.UI.Toggle then return end
    if mouseBtn == "RightButton" then
      ns.UI.Toggle("export")
    else
      ns.UI.Toggle(nil)
    end
  end)

  button:SetScript("OnDragStart", function(self)
    if GameTooltip then GameTooltip:Hide() end
    self:SetScript("OnUpdate", onDragUpdate)
  end)

  button:SetScript("OnDragStop", function(self)
    self:SetScript("OnUpdate", nil)
  end)

  button:SetScript("OnEnter", showTooltip)
  button:SetScript("OnLeave", function()
    if GameTooltip then GameTooltip:Hide() end
  end)

  MinimapButton.UpdatePosition()
  if cfg.hide then
    button:Hide()
  else
    button:Show()
  end
end

ns.MinimapButton = MinimapButton
return MinimapButton
