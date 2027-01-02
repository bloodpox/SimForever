-- SimForever Addon entrypoint: SavedVariables, active context, and /sim slash commands.
local ADDON_NAME, ns = ...
ns = ns or {}

local SPX1 = ns.SPX1
local Defaults = ns.Defaults
local Export = ns.Export
local Tooltip = ns.Tooltip
local BagIcons = ns.BagIcons
local UI = ns.UI
local MinimapButton = ns.MinimapButton

local function printMsg(msg)
  DEFAULT_CHAT_FRAME:AddMessage("|cff38bdf8SimForever:|r " .. tostring(msg))
end

local function ensureDB()
  if type(SimForeverDB) ~= "table" then SimForeverDB = {} end
  if type(SimForeverCharDB) ~= "table" then SimForeverCharDB = {} end
  if type(SimForeverCharDB.imports) ~= "table" then SimForeverCharDB.imports = {} end
  if type(SimForeverCharDB.customWeights) ~= "table" then SimForeverCharDB.customWeights = {} end
end

local function playerClassToken()
  if UnitClass then
    local _, tok = UnitClass("player")
    if tok then return tok:upper() end
  end
  return "WARRIOR"
end

function ns.GetActiveContext()
  ensureDB()
  local cls = playerClassToken()
  local detected = (Export and Export.DetectBuild) and Export.DetectBuild() or nil
  local detectedSpec = (detected and detected.spec and detected.spec ~= "") and detected.spec or nil

  -- Priority: explicit manual override (/sim spec <name>) -> live talent-tree detection -> saved activeSpec -> class default
  local spec = nil
  if SimForeverCharDB.manualSpec and SimForeverCharDB.manualSpec ~= "" then
    spec = SimForeverCharDB.manualSpec
  elseif detectedSpec then
    spec = detectedSpec
  elseif SimForeverCharDB.activeSpec and SimForeverCharDB.activeSpec ~= "" then
    spec = SimForeverCharDB.activeSpec
  end

  local importedRaw = spec and SimForeverCharDB.imports[spec]
  local decoded = nil
  if importedRaw then
    decoded = SPX1.Decode(importedRaw)
  elseif not spec then
    for k, raw in pairs(SimForeverCharDB.imports) do
      local d = SPX1.Decode(raw)
      if d then
        spec = k
        decoded = d
        SimForeverCharDB.activeSpec = k
        break
      end
    end
  end

  local base = decoded or Defaults.GetForClass(cls)
  local activeSpec = spec or base.spec or ""
  local weights = {}
  for k, v in pairs(base.w or {}) do
    weights[k] = v
  end
  local source = decoded and "sim" or "default"

  local custom = activeSpec and SimForeverCharDB.customWeights[activeSpec]
  if type(custom) == "table" and next(custom) ~= nil then
    for k, v in pairs(custom) do
      weights[k] = v
    end
    source = "custom"
  end

  return {
    cls = cls,
    spec = activeSpec,
    detectedSpec = detectedSpec,
    detectedBuild = detected,
    enc = (decoded and decoded.enc) or nil,
    dps = base.dps or 0,
    ts = base.ts or 0,
    caps = base.caps,
    weights = weights,
    spx1 = decoded,
    source = source,
  }
end

function ns.ImportSPX1String(raw)
  ensureDB()
  local decoded, err = SPX1.Decode(raw)
  if not decoded then
    return false, "Import failed: " .. tostring(err)
  end
  local cls = playerClassToken()
  if decoded.cls ~= cls then
    return false, string.format("Class mismatch: string is for %s, you are %s.", decoded.cls, cls)
  end
  local spec = (decoded.spec and decoded.spec ~= "") and decoded.spec or "default"
  SimForeverCharDB.imports[spec] = raw:gsub("^%s+", ""):gsub("%s+$", "")
  SimForeverCharDB.customWeights[spec] = nil
  SimForeverCharDB.activeSpec = spec
  local upCount = decoded.up and #decoded.up or 0
  local msg = string.format("Imported %s (%s): %.1f DPS, %d upgrade verdicts.", decoded.cls, spec, decoded.dps or 0, upCount)
  printMsg(msg)
  return true, msg
end

function ns.SaveCustomWeights(customTable)
  ensureDB()
  local ctx = ns.GetActiveContext()
  if not ctx or not ctx.spec then return end
  SimForeverCharDB.customWeights[ctx.spec] = customTable
end

function ns.ResetCustomWeights()
  ensureDB()
  local ctx = ns.GetActiveContext()
  if not ctx or not ctx.spec then return end
  SimForeverCharDB.customWeights[ctx.spec] = nil
end

local eventFrame = CreateFrame("Frame")
eventFrame:RegisterEvent("ADDON_LOADED")
eventFrame:RegisterEvent("PLAYER_ENTERING_WORLD")
eventFrame:RegisterEvent("TRAIT_CONFIG_UPDATED")
eventFrame:RegisterEvent("PLAYER_TALENT_UPDATE")
eventFrame:RegisterEvent("ACTIVE_TALENT_GROUP_CHANGED")
eventFrame:SetScript("OnEvent", function(_, event, arg1)
  if event == "ADDON_LOADED" and arg1 == ADDON_NAME then
    ensureDB()
    Tooltip.Hook()
    if BagIcons then BagIcons.Hook() end
    if MinimapButton then MinimapButton.Init() end
    printMsg("Loaded v0.4 (Beta) — type |cffffffff/sim|r to open.")
  elseif event == "PLAYER_ENTERING_WORLD" or event == "TRAIT_CONFIG_UPDATED" or event == "PLAYER_TALENT_UPDATE" or event == "ACTIVE_TALENT_GROUP_CHANGED" then
    ensureDB()
    if BagIcons then BagIcons.Refresh() end
    if UI and UI.RefreshVisible then UI.RefreshVisible() end
  end
end)

SLASH_SIMFOREVER1 = "/sim"
SLASH_SIMFOREVER2 = "/simforever"
SlashCmdList["SIMFOREVER"] = function(msg)
  ensureDB()
  local cmd, rest = (msg or ""):match("^%s*(%S*)%s*(.-)%s*$")
  cmd = (cmd or ""):lower()

  if cmd == "" then
    UI.Toggle(nil)
  elseif cmd == "gear" then
    UI.Toggle("gear")
  elseif cmd == "upgrades" or cmd == "raid" then
    UI.Toggle("upgrades")
  elseif cmd == "export" then
    UI.Toggle("export")
  elseif cmd == "import" then
    UI.Toggle("import")
  elseif cmd == "weights" then
    UI.Toggle("weights")
  elseif cmd == "minimap" then
    if MinimapButton then
      local visible = MinimapButton.Toggle()
      printMsg(visible and "Minimap button shown." or "Minimap button hidden (use '/sim minimap' to show again).")
    end
  elseif cmd == "spec" and rest ~= "" then
    local desired = rest:lower()
    if desired == "auto" then
      SimForeverCharDB.manualSpec = nil
      local ctx = ns.GetActiveContext()
      if BagIcons then BagIcons.Refresh() end
      if UI and UI.RefreshVisible then UI.RefreshVisible() end
      printMsg("Spec detection set to auto (detected: " .. (ctx.detectedSpec or ctx.spec or "default") .. ").")
    else
      SimForeverCharDB.manualSpec = desired
      SimForeverCharDB.activeSpec = desired
      if BagIcons then BagIcons.Refresh() end
      if UI and UI.RefreshVisible then UI.RefreshVisible() end
      printMsg("Manual spec override set to: " .. desired .. " (use '/sim spec auto' to restore auto-detection)")
    end
  elseif cmd == "status" then
    local ctx = ns.GetActiveContext()
    local upCount = (ctx.spx1 and ctx.spx1.up) and #ctx.spx1.up or 0
    local bagCount = (BagIcons and BagIcons.GetLastScan() and BagIcons.GetLastScan().count) or 0
    local treeStr = ""
    if ctx.detectedBuild and ctx.detectedBuild.treePoints and ctx.detectedBuild.totalPoints > 0 then
      local tp = ctx.detectedBuild.treePoints
      treeStr = string.format(" (%d/%d/%d)", tp[1] or 0, tp[2] or 0, tp[3] or 0)
    end
    printMsg(string.format(
      "Spec=%s%s | Source=%s | DPS=%.1f | Simmed upgrades=%d | Bag upgrades=%d",
      ctx.spec, treeStr, ctx.source, ctx.dps, upCount, bagCount
    ))
  else
    printMsg("Commands: /sim, /sim gear, /sim upgrades, /sim export, /sim import, /sim weights, /sim minimap, /sim spec <name|auto>, /sim status")
  end
end
