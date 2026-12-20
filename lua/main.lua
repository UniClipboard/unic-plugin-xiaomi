-- UniClipboard Starter Lua Plugin
-- Capabilities: processor (auto-tag by keywords) + action (trim / upper).
-- Sandbox note: os, io, require, print, and network APIs are unavailable.

local MAX_SCAN_BYTES = 65536

local state = {
  enabled = true,
  tag = "starter:todo",
  keywords = { "TODO", "FIXME" },
  notify = false,
}

local ALLOWED_KEYS = {
  enabled = true,
  tag = true,
  keywords = true,
  notify = true,
}

local function trim_whitespace(s)
  return (s:gsub("^%s+", ""):gsub("%s+$", ""))
end

local function matches_keyword(text, keywords)
  if text == nil or text == "" or #keywords == 0 then
    return false
  end
  local sample = text
  if #sample > MAX_SCAN_BYTES then
    sample = sample:sub(1, MAX_SCAN_BYTES)
  end
  local lower = sample:lower()
  for i = 1, #keywords do
    local kw = trim_whitespace(keywords[i])
    if kw ~= "" and lower:find(kw:lower(), 1, true) ~= nil then
      return true
    end
  end
  return false
end

return {
  id = "example.starter-lua",
  version = "0.1.0",
  api_version = 1,
  capabilities = { "processor", "action" },
  actions = {
    {
      id = "trim",
      title = "去除首尾空白 / Trim whitespace",
      accepts = { "text" },
      placements = { "history.item_menu", "history.toolbar" },
      post_actions = { "copy", "notify" },
    },
    {
      id = "upper",
      title = "转为大写 / Uppercase",
      accepts = { "text" },
      placements = { "history.item_menu", "history.toolbar" },
      post_actions = { "copy", "notify" },
    },
  },

  init = function(_host, config)
    state = {
      enabled = true,
      tag = "starter:todo",
      keywords = { "TODO", "FIXME" },
      notify = false,
    }
    if config == nil then
      return
    end
    for k, _ in pairs(config) do
      if not ALLOWED_KEYS[k] then
        error("invalid_config")
      end
    end
    if config.enabled ~= nil then
      if type(config.enabled) ~= "boolean" then
        error("invalid_config")
      end
      state.enabled = config.enabled
    end
    if config.tag ~= nil then
      if type(config.tag) ~= "string" then
        error("invalid_config")
      end
      local t = trim_whitespace(config.tag)
      if t == "" or #t > 64 then
        error("invalid_config")
      end
      state.tag = t
    end
    if config.keywords ~= nil then
      if type(config.keywords) ~= "table" then
        error("invalid_config")
      end
      local list = {}
      for i = 1, #config.keywords do
        if type(config.keywords[i]) ~= "string" then
          error("invalid_config")
        end
        list[#list + 1] = config.keywords[i]
      end
      if #list > 32 then
        error("invalid_config")
      end
      state.keywords = list
    end
    if config.notify ~= nil then
      if type(config.notify) ~= "boolean" then
        error("invalid_config")
      end
      state.notify = config.notify
    end
  end,

  start = function() end,

  process = function(ctx)
    if not state.enabled then
      return
    end
    if ctx.item.type ~= "text" or ctx.item.text == nil or ctx.item.text == "" then
      return
    end
    if matches_keyword(ctx.item.text, state.keywords) then
      ctx:add_tag(state.tag)
      if state.notify then
        -- Privacy rule: never include clipboard text in notifications.
        ctx:notify("Tagged clipboard item as " .. state.tag)
      end
    end
  end,

  run_action = function(ctx)
    if ctx.item.type ~= "text" then
      error("invalid_argument")
    end
    local text = ctx.item.text or ""
    if ctx.action == "trim" then
      ctx:set_text(trim_whitespace(text))
      return
    end
    if ctx.action == "upper" then
      ctx:set_text(text:upper())
      return
    end
    error("invalid_argument")
  end,

  close = function() end,
}
