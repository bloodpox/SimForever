-- Minimal, strict pure Lua 5.1 JSON encoder and decoder.
local _, ns = ...
ns = ns or {}

local Json = {}

local ESCAPE_MAP = {
  ['"']  = '\\"',
  ['\\'] = '\\\\',
  ['\b'] = '\\b',
  ['\f'] = '\\f',
  ['\n'] = '\\n',
  ['\r'] = '\\r',
  ['\t'] = '\\t',
}

local function encodeString(s)
  return '"' .. s:gsub('[%z\1-\31\\"]', function(c)
    return ESCAPE_MAP[c] or string.format("\\u%04x", string.byte(c))
  end) .. '"'
end

local function isArray(t)
  local maxIdx = 0
  local count = 0
  for k, _ in pairs(t) do
    if type(k) ~= "number" or k < 1 or math.floor(k) ~= k then
      return false
    end
    if k > maxIdx then maxIdx = k end
    count = count + 1
  end
  return maxIdx == count
end

local function encodeValue(val)
  local t = type(val)
  if val == nil then
    return "null"
  elseif t == "boolean" then
    return val and "true" or "false"
  elseif t == "number" then
    if val ~= val or val == math.huge or val == -math.huge then
      return "null"
    end
    return tostring(val)
  elseif t == "string" then
    return encodeString(val)
  elseif t == "table" then
    if isArray(val) then
      local items = {}
      for i = 1, #val do
        items[i] = encodeValue(val[i])
      end
      return "[" .. table.concat(items, ",") .. "]"
    else
      local keys = {}
      for k in pairs(val) do
        if type(k) == "string" or type(k) == "number" then
          keys[#keys + 1] = k
        end
      end
      table.sort(keys, function(a, b) return tostring(a) < tostring(b) end)
      local items = {}
      for i = 1, #keys do
        local k = keys[i]
        items[i] = encodeString(tostring(k)) .. ":" .. encodeValue(val[k])
      end
      return "{" .. table.concat(items, ",") .. "}"
    end
  end
  return "null"
end

function Json.Encode(val)
  return encodeValue(val)
end

-- Decoder
local UNESCAPE = {
  ['"']  = '"',
  ['\\'] = '\\',
  ['/']  = '/',
  ['b']  = '\b',
  ['f']  = '\f',
  ['n']  = '\n',
  ['r']  = '\r',
  ['t']  = '\t',
}

local function utf8FromCodepoint(cp)
  if cp <= 0x7F then
    return string.char(cp)
  elseif cp <= 0x7FF then
    return string.char(
      192 + math.floor(cp / 64),
      128 + (cp % 64)
    )
  elseif cp <= 0xFFFF then
    return string.char(
      224 + math.floor(cp / 4096),
      128 + (math.floor(cp / 64) % 64),
      128 + (cp % 64)
    )
  end
  return "?"
end

function Json.Decode(str)
  if type(str) ~= "string" then
    return nil, "Json.Decode expects string"
  end
  local pos = 1
  local len = #str

  local function skipWS()
    while pos <= len do
      local c = string.byte(str, pos)
      if c == 32 or c == 9 or c == 10 or c == 13 then
        pos = pos + 1
      else
        break
      end
    end
  end

  local parseValue

  local function parseString()
    pos = pos + 1 -- skip opening "
    local buf = {}
    local n = 0
    while pos <= len do
      local c = string.sub(str, pos, pos)
      if c == '"' then
        pos = pos + 1
        return table.concat(buf)
      elseif c == '\\' then
        pos = pos + 1
        local esc = string.sub(str, pos, pos)
        if esc == 'u' then
          local hex = string.sub(str, pos + 1, pos + 4)
          local cp = tonumber(hex, 16)
          if not cp then return nil, "Invalid unicode escape at pos " .. pos end
          n = n + 1
          buf[n] = utf8FromCodepoint(cp)
          pos = pos + 5
        elseif UNESCAPE[esc] then
          n = n + 1
          buf[n] = UNESCAPE[esc]
          pos = pos + 1
        else
          return nil, "Invalid escape '\\" .. esc .. "' at pos " .. pos
        end
      else
        n = n + 1
        buf[n] = c
        pos = pos + 1
      end
    end
    return nil, "Unterminated string"
  end

  local function parseNumber()
    local start = pos
    local s, e = str:find("^-?%d+%.?%d*[eE]?[+-]?%d*", start)
    if not s or s ~= start then
      return nil, "Invalid number at pos " .. pos
    end
    local numStr = str:sub(s, e)
    local num = tonumber(numStr)
    if not num then
      return nil, "Invalid number '" .. numStr .. "' at pos " .. pos
    end
    pos = e + 1
    return num
  end

  local function parseArray()
    pos = pos + 1 -- skip [
    local arr = {}
    skipWS()
    if string.sub(str, pos, pos) == ']' then
      pos = pos + 1
      return arr
    end
    local i = 0
    while true do
      skipWS()
      local val, err = parseValue()
      if err then return nil, err end
      i = i + 1
      arr[i] = val
      skipWS()
      local ch = string.sub(str, pos, pos)
      if ch == ']' then
        pos = pos + 1
        return arr
      elseif ch == ',' then
        pos = pos + 1
      else
        return nil, "Expected ',' or ']' at pos " .. pos
      end
    end
  end

  local function parseObject()
    pos = pos + 1 -- skip {
    local obj = {}
    skipWS()
    if string.sub(str, pos, pos) == '}' then
      pos = pos + 1
      return obj
    end
    while true do
      skipWS()
      if string.sub(str, pos, pos) ~= '"' then
        return nil, "Expected string key at pos " .. pos
      end
      local key, kerr = parseString()
      if kerr then return nil, kerr end
      skipWS()
      if string.sub(str, pos, pos) ~= ':' then
        return nil, "Expected ':' at pos " .. pos
      end
      pos = pos + 1
      skipWS()
      local val, verr = parseValue()
      if verr then return nil, verr end
      obj[key] = val
      skipWS()
      local ch = string.sub(str, pos, pos)
      if ch == '}' then
        pos = pos + 1
        return obj
      elseif ch == ',' then
        pos = pos + 1
      else
        return nil, "Expected ',' or '}' at pos " .. pos
      end
    end
  end

  parseValue = function()
    skipWS()
    if pos > len then
      return nil, "Unexpected end of JSON"
    end
    local ch = string.sub(str, pos, pos)
    if ch == '{' then
      return parseObject()
    elseif ch == '[' then
      return parseArray()
    elseif ch == '"' then
      return parseString()
    elseif ch == 't' and str:sub(pos, pos + 3) == 'true' then
      pos = pos + 4
      return true
    elseif ch == 'f' and str:sub(pos, pos + 4) == 'false' then
      pos = pos + 5
      return false
    elseif ch == 'n' and str:sub(pos, pos + 3) == 'null' then
      pos = pos + 4
      return nil
    elseif ch == '-' or (ch >= '0' and ch <= '9') then
      return parseNumber()
    end
    return nil, "Unexpected char '" .. ch .. "' at pos " .. pos
  end

  local val, err = parseValue()
  if err then return nil, err end
  skipWS()
  if pos <= len then
    return nil, "Trailing data at pos " .. pos
  end
  return val
end

ns.Json = Json
return Json
