const $ = (id) => document.getElementById(id);
const sliderIds = ["autocontrast_cutoff", "gamma", "contrast", "sharpness"];
const settingIds = ["device", "custom_width", "custom_height", ...sliderIds, "preset", "fit"];
let presets = {};
let authRequired = false;
let previewBusyCount = 0;
let cropLandscape = false;
let cropPixels = null;
let localObjectUrl = null;
let cropDrag = null;
const CROP_MIN_PX = 32;

function setPreviewBusy(busy) {
  const overlay = $("preview_busy");
  if (!overlay) return;
  previewBusyCount = busy ? previewBusyCount + 1 : Math.max(0, previewBusyCount - 1);
  const on = previewBusyCount > 0;
  overlay.hidden = !on;
  overlay.setAttribute("aria-hidden", String(!on));
  $("generate_jpeg") && ($("generate_jpeg").disabled = on);
  $("generate_epub") && ($("generate_epub").disabled = on);
}

function status(msg, err = false) {
  $("status").textContent = msg;
  $("status").className = "status" + (err ? " error" : "");
}

function headers() {
  const h = {};
  const t = $("auth_token").value.trim();
  if (t) h["X-Auth-Token"] = t;
  return h;
}

function selectedProfileSize() {
  const sel = $("device");
  const opt = sel?.selectedOptions?.[0];
  if (opt?.dataset?.outWidth && opt?.dataset?.outHeight) {
    return { w: Number(opt.dataset.outWidth), h: Number(opt.dataset.outHeight) };
  }
  const device = sel?.value;
  const size = (window.deviceProfiles || {})[device]?.size;
  if (size && size.length >= 2) return { w: Number(size[0]), h: Number(size[1]) };
  return null;
}

function templateBaseSize() {
  const device = $("device").value;
  if (device === "custom") {
    return {
      w: Number($("custom_width").value) || 1072,
      h: Number($("custom_height").value) || 1448,
    };
  }
  const fromSelect = selectedProfileSize();
  if (fromSelect) return fromSelect;
  return { w: 758, h: 1024 };
}

function setOutputDimensionFields(w, h, editable) {
  for (const [id, val] of [
    ["custom_width", w],
    ["custom_height", h],
  ]) {
    const el = $(id);
    if (!el) continue;
    el.readOnly = false;
    el.value = String(val);
    el.defaultValue = String(val);
    el.readOnly = !editable;
  }
}

function cropAspectWH() {
  const { w, h } = templateBaseSize();
  return cropLandscape ? { w: h, h: w } : { w, h };
}

function syncTemplateDimensions() {
  const device = $("device").value;
  const custom = device === "custom";
  if (!custom) {
    const size = selectedProfileSize() || templateBaseSize();
    setOutputDimensionFields(size.w, size.h, false);
  } else {
    setOutputDimensionFields(
      Number($("custom_width").value) || 1072,
      Number($("custom_height").value) || 1448,
      true
    );
  }
  updateDeviceUI();
  if ($("crop_enabled").checked) resetCropRect();
}

function updateOutputs() {
  for (const id of sliderIds) $(id + "_out").textContent = $(id).value;
}

function updateDeviceUI() {
  const { w, h } = templateBaseSize();
  $("resolution_summary").textContent =
    w && h ? `Target output ${w} × ${h} grayscale.` : "Choose a Kindle model.";
}

function applyPreset(name) {
  if (!presets[name]) return;
  for (const [k, v] of Object.entries(presets[name])) {
    if ($(k)) $(k).value = v;
  }
  updateOutputs();
}

function cropAspectRatio() {
  const { w, h } = cropAspectWH();
  return w / h;
}

function imageDisplayMetrics(img) {
  const ir = img.getBoundingClientRect();
  const nw = img.naturalWidth;
  const nh = img.naturalHeight;
  if (!nw || !nh || !ir.width) return null;
  const scale = Math.min(ir.width / nw, ir.height / nh);
  const dw = nw * scale;
  const dh = nh * scale;
  const stage = $("crop_stage");
  const sr = stage.getBoundingClientRect();
  const ox = ir.left - sr.left + (ir.width - dw) / 2;
  const oy = ir.top - sr.top + (ir.height - dh) / 2;
  return { scale, ox, oy, dw, dh, nw, nh };
}

function cropModeOn() {
  return $("crop_enabled").checked;
}

function updateCropChrome() {
  const on = cropModeOn();
  $("crop_sidebar_hint").hidden = !on;
  $("crop_hint").hidden = !on;
  $("crop_stage")?.classList.toggle("crop-active", on);
  if (!on) {
    $("crop_box").hidden = true;
    $("crop_tools").hidden = true;
    return;
  }
  const img = $("source_preview");
  if (!img?.naturalWidth) {
    status("Choose a photo first, then adjust the yellow crop frame.", true);
    $("crop_box").hidden = true;
    $("crop_tools").hidden = true;
    return;
  }
  if (!cropPixels) resetCropRect(false);
  else layoutCropOverlay();
}

function layoutCropOverlay() {
  const box = $("crop_box");
  const tools = $("crop_tools");
  const img = $("source_preview");
  if (!box || !img || !cropPixels || !cropModeOn()) {
    if (box) box.hidden = true;
    if (tools) tools.hidden = true;
    return;
  }
  const m = imageDisplayMetrics(img);
  if (!m) return;
  const cx = cropPixels.x * m.scale;
  const cy = cropPixels.y * m.scale;
  const cw = cropPixels.w * m.scale;
  const ch = cropPixels.h * m.scale;
  box.style.left = `${m.ox + cx}px`;
  box.style.top = `${m.oy + cy}px`;
  box.style.width = `${cw}px`;
  box.style.height = `${ch}px`;
  box.hidden = false;
  if (tools) {
    tools.hidden = false;
    const placeTools = () => {
      const stageW = $("crop_stage").clientWidth;
      let tx = m.ox + cx;
      const ty = m.oy + cy + ch + 4;
      const tw = tools.offsetWidth || 72;
      if (tx + tw > stageW - 2) tx = Math.max(2, stageW - tw - 2);
      tools.style.left = `${tx}px`;
      tools.style.top = `${ty}px`;
    };
    placeTools();
    requestAnimationFrame(placeTools);
  }
}

function layoutCropBox() {
  layoutCropOverlay();
}

function largestCropInside(nw, nh, aspect) {
  let cw;
  let ch;
  if (nw / nh > aspect) {
    ch = nh;
    cw = ch * aspect;
  } else {
    cw = nw;
    ch = cw / aspect;
  }
  return { w: cw, h: ch };
}

function resetCropRect(showStatus = true) {
  const img = $("source_preview");
  if (!img.naturalWidth) return;
  const aspect = cropAspectRatio();
  const nw = img.naturalWidth;
  const nh = img.naturalHeight;
  const { w: cw, h: ch } = largestCropInside(nw, nh, aspect);
  cropPixels = {
    x: (nw - cw) / 2,
    y: (nh - ch) / 2,
    w: cw,
    h: ch,
  };
  layoutCropOverlay();
  if (showStatus) {
    status("Crop frame reset. Click Preview when the yellow box is right.");
  }
}

function fitCropSize(w, h, aspect, maxW, maxH) {
  let newW = w;
  let newH = newW / aspect;
  if (newH > maxH) {
    newH = maxH;
    newW = newH * aspect;
  }
  if (newW > maxW) {
    newW = maxW;
    newH = newW / aspect;
  }
  newW = Math.max(CROP_MIN_PX, newW);
  newH = Math.max(CROP_MIN_PX, newH);
  return { w: newW, h: newH };
}

function applyCropDrag(mode, dxImg, dyImg, start) {
  const img = $("source_preview");
  const nw = img.naturalWidth;
  const nh = img.naturalHeight;
  const aspect = cropAspectRatio();
  if (mode === "move") {
    let x = start.x + dxImg;
    let y = start.y + dyImg;
    x = Math.max(0, Math.min(x, nw - start.w));
    y = Math.max(0, Math.min(y, nh - start.h));
    cropPixels = { x, y, w: start.w, h: start.h };
    return;
  }
  let x = start.x;
  let y = start.y;
  let newW = start.w;
  let newH = start.h;
  if (mode === "resize-se") {
    const rawW = start.w + dxImg;
    const sized = fitCropSize(rawW, rawW / aspect, aspect, nw - start.x, nh - start.y);
    newW = sized.w;
    newH = sized.h;
  } else if (mode === "resize-nw") {
    const rawW = start.w - dxImg;
    const sized = fitCropSize(rawW, rawW / aspect, aspect, start.x + start.w, start.y + start.h);
    newW = sized.w;
    newH = sized.h;
    x = start.x + start.w - newW;
    y = start.y + start.h - newH;
  } else if (mode === "resize-sw") {
    const rawW = start.w - dxImg;
    const sized = fitCropSize(rawW, rawW / aspect, aspect, start.x + start.w, nh - start.y);
    newW = sized.w;
    newH = sized.h;
    x = start.x + start.w - newW;
    y = start.y;
  } else if (mode === "resize-ne") {
    const rawW = start.w + dxImg;
    const sized = fitCropSize(rawW, rawW / aspect, aspect, nw - start.x, start.y + start.h);
    newW = sized.w;
    newH = sized.h;
    x = start.x;
    y = start.y + start.h - newH;
  }
  x = Math.max(0, Math.min(x, nw - newW));
  y = Math.max(0, Math.min(y, nh - newH));
  cropPixels = { x, y, w: newW, h: newH };
}

function cropPayload() {
  if (!cropModeOn() || !cropPixels) return null;
  return {
    x: Math.round(cropPixels.x),
    y: Math.round(cropPixels.y),
    w: Math.round(cropPixels.w),
    h: Math.round(cropPixels.h),
  };
}

function values() {
  const data = {};
  for (const id of settingIds) data[id] = $(id).value;
  if (data.preset === "custom") data.preset = "none";
  data.crop_enabled = cropModeOn();
  data.crop_landscape = cropLandscape;
  const crop = cropPayload();
  if (crop) data.crop = crop;
  return data;
}

function loadLocalFile(file) {
  if (localObjectUrl) URL.revokeObjectURL(localObjectUrl);
  localObjectUrl = URL.createObjectURL(file);
  const img = $("source_preview");
  img.onload = () => {
    if (cropModeOn()) resetCropRect(false);
    else updateCropChrome();
  };
  img.src = localObjectUrl;
}

function clampCropRect(x, y, w, h, nw, nh) {
  w = Math.max(CROP_MIN_PX, Math.min(w, nw));
  h = Math.max(CROP_MIN_PX, Math.min(h, nh));
  if (w > nw || h > nh) {
    const scale = Math.min(nw / w, nh / h);
    w *= scale;
    h *= scale;
  }
  x = Math.max(0, Math.min(x, nw - w));
  y = Math.max(0, Math.min(y, nh - h));
  return { x, y, w, h };
}

function setCropLandscape(landscape) {
  if (cropLandscape === landscape) return;
  cropLandscape = landscape;
  for (const btn of document.querySelectorAll(".crop-orient")) {
    btn.classList.toggle("active", btn.dataset.landscape === (landscape ? "1" : "0"));
  }
  if (!cropModeOn() || !cropPixels) return;
  const img = $("source_preview");
  const nw = img.naturalWidth;
  const nh = img.naturalHeight;
  const cx = cropPixels.x + cropPixels.w / 2;
  const cy = cropPixels.y + cropPixels.h / 2;
  let newW = cropPixels.h;
  let newH = cropPixels.w;
  let x = cx - newW / 2;
  let y = cy - newH / 2;
  cropPixels = clampCropRect(x, y, newW, newH, nw, nh);
  layoutCropOverlay();
}

function startCropPointer(clientX, clientY, mode) {
  if (!cropPixels || !cropModeOn()) return;
  cropDrag = {
    mode,
    startX: clientX,
    startY: clientY,
    rect: { ...cropPixels },
  };
}

function moveCropPointer(clientX, clientY) {
  if (!cropDrag) return;
  const img = $("source_preview");
  const m = imageDisplayMetrics(img);
  if (!m) return;
  const dxImg = (clientX - cropDrag.startX) / m.scale;
  const dyImg = (clientY - cropDrag.startY) / m.scale;
  applyCropDrag(cropDrag.mode, dxImg, dyImg, cropDrag.rect);
  layoutCropBox();
}

function endCropPointer() {
  cropDrag = null;
}

function cropPointerTarget(el) {
  if (!el) return null;
  const mode = el.dataset?.cropMode;
  if (mode) return mode;
  return el.closest?.("[data-crop-mode]")?.dataset?.cropMode || null;
}

const cropBox = $("crop_box");
if (cropBox) {
  cropBox.addEventListener("mousedown", (e) => {
    if (!cropModeOn()) return;
    const mode = cropPointerTarget(e.target);
    if (!mode) return;
    e.preventDefault();
    e.stopPropagation();
    startCropPointer(e.clientX, e.clientY, mode);
  });
  cropBox.addEventListener(
    "touchstart",
    (e) => {
      if (!cropModeOn() || !e.touches.length) return;
      const mode = cropPointerTarget(e.target);
      if (!mode) return;
      startCropPointer(e.touches[0].clientX, e.touches[0].clientY, mode);
    },
    { passive: true }
  );
}
window.addEventListener("mousemove", (e) => {
  if (cropDrag) {
    e.preventDefault();
    moveCropPointer(e.clientX, e.clientY);
  }
});
window.addEventListener("mouseup", endCropPointer);
window.addEventListener(
  "touchmove",
  (e) => {
    if (cropDrag && e.touches.length) {
      moveCropPointer(e.touches[0].clientX, e.touches[0].clientY);
    }
  },
  { passive: true }
);
window.addEventListener("touchend", endCropPointer);
window.addEventListener("resize", () => layoutCropBox());

$("file")?.addEventListener("change", (e) => {
  const file = e.target.files[0];
  if (file) loadLocalFile(file);
});

$("crop_enabled")?.addEventListener("change", updateCropChrome);
$("crop_reset")?.addEventListener("click", (e) => {
  e.preventDefault();
  e.stopPropagation();
  resetCropRect();
});
$("crop_tools")?.addEventListener("mousedown", (e) => e.stopPropagation());
$("crop_orient_portrait")?.addEventListener("click", (e) => {
  e.stopPropagation();
  setCropLandscape(false);
});
$("crop_orient_landscape")?.addEventListener("click", (e) => {
  e.stopPropagation();
  setCropLandscape(true);
});
$("custom_width")?.addEventListener("change", () => {
  if ($("device").value === "custom" && $("crop_enabled").checked) resetCropRect();
  updateDeviceUI();
});
$("custom_height")?.addEventListener("change", () => {
  if ($("device").value === "custom" && $("crop_enabled").checked) resetCropRect();
  updateDeviceUI();
});

function applyPreviewResponse(body) {
  if (!localObjectUrl) $("source_preview").src = body.source_image;
  $("processed_preview").src = body.image;
  $("stats").textContent = `Mean ${body.mean} · σ ${body.standard_deviation} · ${body.width}×${body.height}`;
  layoutCropBox();
}

async function refreshHostedLinks() {
  const panel = $("hosted_outputs");
  if (!panel) return;
  try {
    const res = await fetch("/api/outputs/current", { cache: "no-store" });
    const d = await res.json();
    let any = false;
    for (const [key, pathAttr, rowId, linkId] of [
      ["jpeg", "/image/current", "hosted_jpeg_row", "hosted_jpeg_url"],
      ["epub", "/epub/current", "hosted_epub_row", "hosted_epub_url"],
    ]) {
      const slot = d[key];
      const row = $(rowId);
      const link = $(linkId);
      if (!row || !link || !slot?.available) {
        if (row) row.hidden = true;
        continue;
      }
      const url = `${window.location.origin}${slot.path}`;
      link.href = slot.path;
      link.textContent = url;
      row.hidden = false;
      any = true;
    }
    panel.hidden = !any;
    const kindleNote = $("hosted_kindle_short");
    if (kindleNote) kindleNote.hidden = !any;
  } catch (_) {
    panel.hidden = true;
  }
}

function appendOutputNaming(form) {
  const customOn = $("custom_name_enabled")?.checked;
  form.append("custom_name_enabled", customOn ? "1" : "0");
  if (customOn) {
    form.append("output_name", $("epub_title").value.trim());
  }
}

async function apiGenerateJpeg() {
  const file = $("file").files[0];
  if (!file) return status("Choose a photo first.", true);
  status("Generating JPEG…");
  setPreviewBusy(true);
  try {
    const form = new FormData();
    form.append("file", file);
    form.append("settings", JSON.stringify(values()));
    appendOutputNaming(form);
    const res = await fetch("/api/generate/jpeg", { method: "POST", body: form, headers: headers() });
    const body = await res.json();
    if (!res.ok) {
      status(body.detail || "Generate failed", true);
      return;
    }
    applyPreviewResponse(body);
    await refreshHostedLinks();
    status("JPEG ready — use the link below or open on Kindle browser.");
  } finally {
    setPreviewBusy(false);
  }
}

async function apiGenerateEpub() {
  const file = $("file").files[0];
  if (!file) return status("Choose a photo first.", true);
  status("Generating cover EPUB…");
  setPreviewBusy(true);
  try {
    const form = new FormData();
    form.append("file", file);
    form.append("settings", JSON.stringify(values()));
    appendOutputNaming(form);
    const res = await fetch("/api/generate/epub", { method: "POST", body: form, headers: headers() });
    const body = await res.json();
    if (!res.ok) {
      status(body.detail || "Generate failed", true);
      return;
    }
    if (body.image) applyPreviewResponse(body);
    await refreshHostedLinks();
    status("EPUB ready — preview updated; JPEG and EPUB links below.");
  } finally {
    setPreviewBusy(false);
  }
}

$("generate_jpeg").onclick = apiGenerateJpeg;
$("generate_epub").onclick = apiGenerateEpub;
$("preset").onchange = (e) => applyPreset(e.target.value);
for (const id of sliderIds) $(id).addEventListener("input", updateOutputs);

function deviceOption(key, profile) {
  const opt = new Option(profile.label, key);
  if (profile.size?.length >= 2) {
    opt.dataset.outWidth = String(profile.size[0]);
    opt.dataset.outHeight = String(profile.size[1]);
  }
  return opt;
}

async function loadDefaults() {
  updateOutputs();
  const res = await fetch("/api/defaults", { headers: headers(), cache: "no-store" });
  let d;
  try {
    d = await res.json();
  } catch (_) {
    return status("Could not load device list (bad response).", true);
  }
  if (!res.ok) {
    if (res.status === 401) {
      $("token_box").hidden = false;
      return status("Server requires an API token. Enter it above, then Reload settings.", true);
    }
    $("token_box").hidden = true;
    const detail = typeof d?.detail === "string" ? d.detail : "";
    return status(
      detail || `Could not load device list (HTTP ${res.status}). Is the container running?`,
      true
    );
  }
  presets = d.presets || {};
  window.deviceProfiles = d.device_profiles || {};
  authRequired = Boolean(d.auth_required);
  $("token_box").hidden = !authRequired;
  applyPreset("medium");
  const sel = $("device");
  const profiles = d.device_profiles || {};
  const entries = Object.entries(profiles);
  if (!entries.length) {
    sel.replaceChildren(new Option("No devices — check server logs", ""));
    return status("Device list is empty on the server.", true);
  }
  sel.replaceChildren(
    ...entries.map(([k, p]) => deviceOption(k, p)),
    new Option("Custom resolution", "custom")
  );
  sel.value = profiles.pw1_2 ? "pw1_2" : profiles.pw3 ? "pw3" : entries[0][0];
  sel.onchange = syncTemplateDimensions;
  syncTemplateDimensions();
  status(authRequired ? "Enter your API token before Preview or Download." : "Ready.");
  await refreshHostedLinks();
}

$("reload_defaults")?.addEventListener("click", () => loadDefaults());

loadDefaults();