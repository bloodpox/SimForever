-- Pure Lua 5.1 Base64URL (RFC 4648, unpadded) encoder/decoder.
-- Zero dependency on bit/bit32 libraries so it works identically in WoW Lua 5.1 and CLI lua5.1.
local _, ns = ...
ns = ns or {}

local ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
local DEC = {}
for i = 1, #ALPHABET do
  DEC[string.byte(ALPHABET, i)] = i - 1
end

local Base64 = {}

function Base64.Encode(data)
  if type(data) ~= "string" then
    return nil, "Base64.Encode expects string"
  end
  local out = {}
  local len = #data
  local idx = 1
  local n = 0

  while idx <= len do
    local b1 = string.byte(data, idx) or 0
    local b2 = string.byte(data, idx + 1)
    local b3 = string.byte(data, idx + 2)
    local v = b1 * 65536 + (b2 or 0) * 256 + (b3 or 0)

    local c1 = math.floor(v / 262144) % 64
    local c2 = math.floor(v / 4096) % 64
    local c3 = math.floor(v / 64) % 64
    local c4 = v % 64

    n = n + 1
    out[n] = string.sub(ALPHABET, c1 + 1, c1 + 1)
    n = n + 1
    out[n] = string.sub(ALPHABET, c2 + 1, c2 + 1)
    if b2 ~= nil then
      n = n + 1
      out[n] = string.sub(ALPHABET, c3 + 1, c3 + 1)
    end
    if b3 ~= nil then
      n = n + 1
      out[n] = string.sub(ALPHABET, c4 + 1, c4 + 1)
    end
    idx = idx + 3
  end

  return table.concat(out)
end

function Base64.Decode(str)
  if type(str) ~= "string" then
    return nil, "Base64.Decode expects string"
  end
  -- Accept standard '+'/'/' aliases and strip whitespace or trailing '=' padding gracefully.
  local cleaned = str:gsub("%s+", ""):gsub("=+$", ""):gsub("+", "-"):gsub("/", "_")
  local len = #cleaned
  if len % 4 == 1 then
    return nil, "Invalid Base64URL length"
  end

  local out = {}
  local n = 0
  local i = 1
  while i <= len do
    local a = DEC[string.byte(cleaned, i)]
    local b = DEC[string.byte(cleaned, i + 1)]
    local c = (i + 2 <= len) and DEC[string.byte(cleaned, i + 2)] or nil
    local d = (i + 3 <= len) and DEC[string.byte(cleaned, i + 3)] or nil

    if a == nil or b == nil then
      return nil, "Invalid Base64URL character"
    end
    if (i + 2 <= len and c == nil) or (i + 3 <= len and d == nil) then
      return nil, "Invalid Base64URL character"
    end

    local v = a * 262144 + b * 4096 + (c or 0) * 64 + (d or 0)
    local b1 = math.floor(v / 65536) % 256
    n = n + 1
    out[n] = string.char(b1)

    if c ~= nil then
      local b2 = math.floor(v / 256) % 256
      n = n + 1
      out[n] = string.char(b2)
    end
    if d ~= nil then
      local b3 = v % 256
      n = n + 1
      out[n] = string.char(b3)
    end

    i = i + 4
  end

  return table.concat(out)
end

ns.Base64 = Base64
return Base64
