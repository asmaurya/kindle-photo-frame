const $ = (id) => document.getElementById(id);
const sliderIds = ["autocontrast_cutoff", "gamma", "contrast", "sharpness"];
const settingIds = ["device", "custom_width", "custom_height", ...sliderIds, "preset", "fit"];
let presets = {};
let sliderDefaults = {};
let authRequired = false;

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

function values() {
  const data = {};
  for (const id of settingIds) data[id] = $(id).value;
  if (data.preset === "custom") data.preset = "none";
  return data;
}

function updateOutputs() {
  for (const id of sliderIds) $(id + "_out").textContent = $(id).value;
}

function updateDeviceUI() {
  const device = $("device").value;
  const profiles = window.deviceProfiles || {};
  const profile = profiles[device];
  const custom = device === "custom";
  $("custom_size").hidden = !custom;
  const w = custom ? Number($("custom_width").value) : profile?.size[0];
  const h = custom ? Number($("custom_height").value) : profile?.size[1];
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

function syncSliderDefaultsFromPreset(name = "medium") {
  sliderDefaults = {};
  const recipe = presets[name];
  if (!recipe) return;
  for (const id of sliderIds) {
    if (recipe[id] != null) sliderDefaults[id] = String(recipe[id]);
  }
}

function resetSlider(id) {
  const def = sliderDefaults[id];
  const input = $(id);
  if (def === undefined || !input) return;
  input.value = def;
  $("preset").value = "custom";
  updateOutputs();
  const label = document.querySelector(`.slider-name[data-for="${id}"]`);
  const name = label ? label.textContent : id;
  status(`Reset ${name} to Medium default (${def}).`);
}

for (const el of document.querySelectorAll(".slider-name")) {
  el.addEventListener("dblclick", (e) => {
    e.preventDefault();
    resetSlider(el.dataset.for);
  });
}

async function apiPreview() {
  const file = $("file").files[0];
  if (!file) return status("Choose a photo first.", true);
  status("Rendering preview…");
  const form = new FormData();
  form.append("file", file);
  form.append("settings", JSON.stringify(values()));
  const res = await fetch("/api/preview", { method: "POST", body: form, headers: headers() });
  const body = await res.json();
  if (!res.ok) return status(body.detail || "Preview failed", true);
  $("source_preview").src = body.source_image;
  $("processed_preview").src = body.image;
  $("stats").textContent = `Mean ${body.mean} · σ ${body.standard_deviation} · ${body.width}×${body.height}`;
  status("Preview ready.");
}

async function apiDownload(path) {
  const file = $("file").files[0];
  if (!file) return status("Choose a photo first.", true);
  status("Processing…");
  const form = new FormData();
  form.append("file", file);
  form.append("settings", JSON.stringify(values()));
  if (path.includes("epub")) {
    form.append("title", $("epub_title").value || file.name.replace(/\.\w+$/, "") || "Kindle Cover");
  }
  const res = await fetch(path, { method: "POST", body: form, headers: headers() });
  if (!res.ok) {
    let detail = "Request failed";
    try {
      detail = (await res.json()).detail || detail;
    } catch (_) {}
    return status(detail, true);
  }
  const blob = await res.blob();
  const disp = res.headers.get("Content-Disposition") || "";
  const match = /filename="([^"]+)"/.exec(disp);
  const name = match ? match[1] : "kindle-export";
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
  status("Download started.");
}

$("preview").onclick = apiPreview;
$("download_image").onclick = () => apiDownload("/api/process");
$("download_epub").onclick = () => apiDownload("/api/process/epub");
$("preset").onchange = (e) => applyPreset(e.target.value);
for (const id of sliderIds) {
  $(id).addEventListener("input", () => {
    $("preset").value = "custom";
    updateOutputs();
  });
}
$("device").addEventListener("change", updateDeviceUI);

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
    $("token_box").hidden = false;
    const hint =
      res.status === 401
        ? "Enter API token above, then click Reload settings."
        : d.detail || "Could not load device list.";
    return status(hint, true);
  }
  presets = d.presets || {};
  syncSliderDefaultsFromPreset("medium");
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
    ...entries.map(([k, p]) => new Option(p.label, k)),
    new Option("Custom resolution", "custom")
  );
  sel.value = profiles.pw1_2 ? "pw1_2" : profiles.pw3 ? "pw3" : entries[0][0];
  updateDeviceUI();
  status(authRequired ? "Enter your API token before Preview or Download." : "Ready.");
}

$("reload_defaults")?.addEventListener("click", () => loadDefaults());

loadDefaults();