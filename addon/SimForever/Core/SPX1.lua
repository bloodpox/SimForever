-- SF1 (and legacy SPX1) string encoder/decoder and fast upgrade-index builder.
local _, ns = ...
ns = ns or {}

local Base64 = ns.Base64
local Json = ns.Json

local SPX1 = {}
SPX1.PREFIX = "SF1:"
SPX1.LEGACY_PREFIX = "SPX1:"
SPX1.VERSION = 1

function SPX1.IndexUpgrades(payload)
  local byItem = {}
  local allByItem = {}
  local bySlot = {}
  local up = payload and payload.up
  if type(up) == "table" then
    for i = 1, #up do
      local row = up[i]
      if type(row) == "table" and row.id then
        local id = row.id
        if not allByItem[id] then
          allByItem[id] = {}
        end
        allByItem[id][#allByItem[id] + 1] = row
        local prev = byItem[id]
        if not prev or (row.pct or -9999) > (prev.pct or -9999) then
          byItem[id] = row
        end
        if row.slot ~= nil then
          if not bySlot[row.slot] then
            bySlot[row.slot] = {}
          end
          bySlot[row.slot][#bySlot[row.slot] + 1] = row
        end
      end
    end
  end
  return byItem, allByItem, bySlot
end

function SPX1.Decode(raw)
  if type(raw) ~= "string" then
    return nil, "SF1 input must be a string"
  end
  local trimmed = raw:gsub("^%s+", ""):gsub("%s+$", "")
  local b64
  if trimmed:sub(1, #SPX1.PREFIX) == SPX1.PREFIX then
    b64 = trimmed:sub(#SPX1.PREFIX + 1)
  elseif trimmed:sub(1, #SPX1.LEGACY_PREFIX) == SPX1.LEGACY_PREFIX then
    b64 = trimmed:sub(#SPX1.LEGACY_PREFIX + 1)
  else
    return nil, "Invalid prefix (expected SF1: or legacy SPX1:)"
  end
  local jsonStr, bErr = Base64.Decode(b64)
  if bErr then
    return nil, "Base64 decode failed: " .. tostring(bErr)
  end
  local payload, jErr = Json.Decode(jsonStr)
  if jErr or type(payload) ~= "table" then
    return nil, "JSON decode failed: " .. tostring(jErr)
  end
  if payload.v ~= SPX1.VERSION then
    return nil, "Unsupported SF1 version: " .. tostring(payload.v)
  end
  if type(payload.cls) ~= "string" or payload.cls == "" then
    return nil, "SF1 payload missing class"
  end
  if type(payload.w) ~= "table" then
    payload.w = {}
  end

  local byItem, allByItem, bySlot = SPX1.IndexUpgrades(payload)
  payload._byItem = byItem
  payload._allByItem = allByItem
  payload._bySlot = bySlot
  return payload
end

function SPX1.Encode(payload)
  local clean = {
    v = payload.v or SPX1.VERSION,
    ts = payload.ts or 0,
    eng = payload.eng or "simforever",
    cls = payload.cls,
    spec = payload.spec or "",
    dps = payload.dps or 0,
    ref = payload.ref or "ap",
    caps = payload.caps or { meleeHit = 8, spellHit = 17, curHit = 0, hitNeeded = 8 },
    w = payload.w or {},
  }
  if payload.up and #payload.up > 0 then
    clean.up = payload.up
  end
  local jsonStr = Json.Encode(clean)
  local b64, err = Base64.Encode(jsonStr)
  if err then return nil, err end
  return SPX1.PREFIX .. b64
end

ns.SPX1 = SPX1
return SPX1
