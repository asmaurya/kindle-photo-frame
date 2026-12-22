--[[--
Image Downloader plugin for KOReader

Adds an "Image Downloader" menu (Tools) and a Dispatcher action that
downloads the image at a configured URL into a chosen folder using curl, so
it can be picked up by the sleep screen wallpaper feature
(Screen -> Sleep screen -> Wallpaper -> Custom images) or by the Photo frame
photo-rotation plugin.

Settings are stored in G_reader_settings (keys kept as photoframe_* for
compatibility with existing installs):
  photoframe_url       - image URL
  photoframe_folder    - destination folder (default /mnt/us/pics)
  photoframe_filename  - optional fixed filename (blank = server/URL name)

@module koplugin.imagedownloader
--]]--

local Dispatcher = require("dispatcher")
local InfoMessage = require("ui/widget/infomessage")
local InputDialog = require("ui/widget/inputdialog")
local UIManager = require("ui/uimanager")
local WidgetContainer = require("ui/widget/container/widgetcontainer")
local filemanagerutil = require("apps/filemanager/filemanagerutil")
local ffiUtil = require("ffi/util")
local _ = require("gettext")
local T = ffiUtil.template

local DEFAULT_FOLDER = "/mnt/us/pics"

-- Quote a string for safe use as a single shell argument.
local function shQuote(s)
    return "'" .. tostring(s):gsub("'", "'\\''") .. "'"
end

local function trim(s)
    return (tostring(s or ""):gsub("^%s+", ""):gsub("%s+$", ""))
end

local function readSetting(key, default)
    local value = G_reader_settings:readSetting(key)
    if value == nil or value == "" then
        return default
    end
    return value
end

local PhotoFrame = WidgetContainer:extend{
    name = "imagedownloader",
    is_doc_only = false,
}

function PhotoFrame:init()
    self:onDispatcherRegisterActions()
    self.ui.menu:registerToMainMenu(self)
end

function PhotoFrame:onDispatcherRegisterActions()
    Dispatcher:registerAction("photoframe_download", {
        category = "none",
        event = "PhotoFrameDownload",
        title = _("Image Downloader: download image"),
        general = true,
    })
end

function PhotoFrame:onPhotoFrameDownload()
    self:downloadImage()
end

function PhotoFrame:downloadImage()
    local url = trim(G_reader_settings:readSetting("photoframe_url"))
    if url == "" then
        UIManager:show(InfoMessage:new{
            text = _("No image URL set.\nUse Tools -> Image Downloader -> Set image URL."),
            timeout = 4,
        })
        return
    end
    local folder = trim(readSetting("photoframe_folder", DEFAULT_FOLDER))
    local filename = trim(G_reader_settings:readSetting("photoframe_filename"))

    os.execute("mkdir -p " .. shQuote(folder))

    local cmd
    if filename ~= "" then
        cmd = string.format(
            "cd %s && curl -fsSL --connect-timeout 10 --max-time 60 -o %s -w '%%{filename_effective}' %s",
            shQuote(folder), shQuote(filename), shQuote(url))
    else
        cmd = string.format(
            "cd %s && curl -fsSL -OJ --connect-timeout 10 --max-time 60 -w '%%{filename_effective}' %s",
            shQuote(folder), shQuote(url))
    end

    local out = ""
    local status
    local ok, f = pcall(io.popen, cmd .. " 2>&1")
    if ok and f then
        out = f:read("*a") or ""
        status = f:close()
    end
    local success = (status == 0) or (status == true)
    out = trim(out)

    if success and out ~= "" then
        UIManager:show(InfoMessage:new{
            text = T(_("Downloaded: %1"), out),
            timeout = 3,
        })
        return true
    elseif success then
        UIManager:show(InfoMessage:new{
            text = T(_("Downloaded image into %1"), folder),
            timeout = 3,
        })
        return true
    end

    local err = out ~= "" and out:match("[^\r\n]*") or _("unknown error")
    UIManager:show(InfoMessage:new{
        text = T(_("Download failed: %1"), err),
        timeout = 5,
    })
    return false
end

function PhotoFrame:setUrl()
    local input_dialog
    input_dialog = InputDialog:new{
        title = _("Image URL"),
        input = readSetting("photoframe_url", ""),
        allow_newline = false,
        buttons = {{
            {
                text = _("Cancel"),
                id = "close",
                callback = function()
                    UIManager:close(input_dialog)
                end,
            },
            {
                text = _("Set URL"),
                callback = function()
                    local url = trim(input_dialog:getInputText())
                    G_reader_settings:saveSetting("photoframe_url", url)
                    G_reader_settings:flush()
                    UIManager:close(input_dialog)
                    UIManager:show(InfoMessage:new{
                        text = url ~= "" and T(_("URL set: %1"), url) or _("URL cleared."),
                        timeout = 3,
                    })
                end,
            },
        }},
    }
    UIManager:show(input_dialog)
    input_dialog:onShowKeyboard()
end

function PhotoFrame:setFolder()
    filemanagerutil.showChooseDialog(
        _("Current image download folder:"),
        function(path)
            if path and path ~= "" then
                G_reader_settings:saveSetting("photoframe_folder", path)
                G_reader_settings:flush()
            end
        end,
        readSetting("photoframe_folder", DEFAULT_FOLDER)
    )
end

function PhotoFrame:setFilename()
    local input_dialog
    input_dialog = InputDialog:new{
        title = _("Save image as (blank = server name)"),
        input = readSetting("photoframe_filename", ""),
        allow_newline = false,
        buttons = {{
            {
                text = _("Cancel"),
                id = "close",
                callback = function()
                    UIManager:close(input_dialog)
                end,
            },
            {
                text = _("Set filename"),
                callback = function()
                    local name = trim(input_dialog:getInputText())
                    G_reader_settings:saveSetting("photoframe_filename", name)
                    G_reader_settings:flush()
                    UIManager:close(input_dialog)
                end,
            },
        }},
    }
    UIManager:show(input_dialog)
    input_dialog:onShowKeyboard()
end

function PhotoFrame:addToMainMenu(menu_items)
    menu_items.image_downloader = {
        text = _("Image Downloader"),
        sorting_hint = "tools",
        sub_item_table = {
            {
                text = _("Download image now"),
                callback = function()
                    self:downloadImage()
                end,
            },
            {
                text_func = function()
                    local url = trim(readSetting("photoframe_url", ""))
                    if url == "" then
                        return _("Set image URL (not set)")
                    end
                    if #url > 40 then
                        url = "..." .. url:sub(-39)
                    end
                    return T(_("Set image URL: %1"), url)
                end,
                keep_menu_open = true,
                callback = function()
                    self:setUrl()
                end,
            },
            {
                text_func = function()
                    return T(_("Choose save folder: %1"), readSetting("photoframe_folder", DEFAULT_FOLDER))
                end,
                keep_menu_open = true,
                callback = function()
                    self:setFolder()
                end,
            },
            {
                text_func = function()
                    local name = trim(G_reader_settings:readSetting("photoframe_filename"))
                    if name == "" then
                        return _("Set filename (auto from server)")
                    end
                    return T(_("Set filename: %1"), name)
                end,
                keep_menu_open = true,
                callback = function()
                    self:setFilename()
                end,
            },
        },
    }
end

return PhotoFrame
