// Package webui serves the settings page and its small JSON API.
package webui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"kindle-photo-frame/internal/settings"
)

// Status is everything the settings page shows.
type Status struct {
	Settings     settings.Settings `json:"settings"`
	Warnings     []string          `json:"warnings"`
	MaxLight     int               `json:"max_light"`
	PhotoCount   int               `json:"photo_count"`
	Running      bool              `json:"running"`
	LastDownload string            `json:"last_download"`
	LastPhoto    string            `json:"last_photo"`
	TimeZone     string            `json:"time_zone"`
	IP           string            `json:"ip"`
	Wifi         string            `json:"wifi"`
	Address      string            `json:"address"`
	Message      string            `json:"message"`
	Summary      string            `json:"summary"`
}

// Controller is what the web page acts on. The app implements it.
type Controller interface {
	Status() Status
	SaveSettings(s settings.Settings) (Status, error)
	DownloadNow() (string, error)
	Start() error
	Reshuffle() error
}

// Handler returns the HTTP handler for the settings page and API.
func Handler(c Controller) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, pageHTML)
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		st := c.Status()
		if st.Warnings == nil {
			st.Warnings = []string{}
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var s settings.Settings
		dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
		if err := dec.Decode(&s); err != nil {
			writeError(w, http.StatusBadRequest, "could not read settings: "+err.Error())
			return
		}
		st, err := c.SaveSettings(s)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if st.Warnings == nil {
			st.Warnings = []string{}
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("POST /api/download", func(w http.ResponseWriter, r *http.Request) {
		msg, err := c.DownloadNow()
		if err != nil {
			writeError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
	})
	mux.HandleFunc("POST /api/start", func(w http.ResponseWriter, r *http.Request) {
		if err := c.Start(); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "screensaver started"})
	})
	mux.HandleFunc("POST /api/reshuffle", func(w http.ResponseWriter, r *http.Request) {
		if err := c.Reshuffle(); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "photos reshuffled"})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	if msg == "" {
		msg = errors.New("unknown error").Error()
	}
	writeJSON(w, code, map[string]string{"error": msg})
}

const pageHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Kindle Photo Frame — settings</title>
<style>
  :root { color-scheme: light; }
  body { font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif; max-width: 720px; margin: 0 auto; padding: 16px 20px 48px; color: #111; background: #fafafa; }
  h1 { font-size: 1.5rem; margin: 0 0 4px; }
  .sub { color: #555; margin: 0 0 20px; font-size: .9rem; }
  .card { background: #fff; border: 1px solid #ddd; border-radius: 10px; padding: 16px 18px; margin-bottom: 16px; }
  h2 { font-size: 1.05rem; margin: 0 0 12px; }
  label { display: block; font-weight: 600; margin: 12px 0 4px; font-size: .92rem; }
  input[type=text], input[type=number], input[type=time] { width: 100%; box-sizing: border-box; padding: 9px 10px; font-size: 1rem; border: 1px solid #aaa; border-radius: 7px; }
  .cue { color: #555; font-size: .85rem; margin: 6px 0 0; line-height: 1.45; }
  .row { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  .row > * { flex: 0 0 auto; }
  .grow { flex: 1 1 200px; }
  .inline { display: inline-flex; align-items: center; gap: 8px; font-weight: 600; margin: 12px 0 4px; }
  .buttons { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 16px; }
  button { font-size: 1rem; padding: 11px 16px; border-radius: 8px; border: 1px solid #222; background: #fff; color: #111; cursor: pointer; font-weight: 600; }
  button.primary { background: #111; color: #fff; }
  button:disabled { opacity: .5; cursor: default; }
  #status { white-space: pre-wrap; font-size: .92rem; line-height: 1.5; }
  .warn { color: #8a4b00; }
  #toast { min-height: 1.4rem; font-size: .92rem; margin-top: 8px; }
  #toast.err { color: #a00; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 14px; margin: 0; font-size: .92rem; }
  dt { color: #555; }
  dd { margin: 0; word-break: break-word; }
</style>
</head>
<body>
<h1>Kindle Photo Frame</h1>
<p class="sub">Settings for the photo frame on your Kindle. Changes are shared with the Kindle's own menu.</p>

<div class="card">
  <h2>Status</h2>
  <dl>
    <dt>Photos in folder</dt><dd id="st-count">–</dd>
    <dt>Address</dt><dd id="st-address">–</dd>
    <dt>Wi-Fi</dt><dd id="st-wifi">–</dd>
    <dt>Schedule</dt><dd id="st-summary">–</dd>
    <dt>Time zone</dt><dd id="st-tz">–</dd>
    <dt>Screensaver</dt><dd id="st-running">–</dd>
    <dt>Last photo</dt><dd id="st-photo">–</dd>
    <dt>Last download</dt><dd id="st-dl">–</dd>
  </dl>
  <div id="st-warn" class="warn"></div>
</div>

<div class="card">
  <h2>Settings</h2>
  <label for="url">Image URL</label>
  <input id="url" type="text" placeholder="http://192.168.1.20:8765/image/current" autocomplete="off" spellcheck="false">

  <label for="folder">Photo folder</label>
  <input id="folder" type="text" placeholder="/mnt/us/pics" autocomplete="off" spellcheck="false">
  <p class="cue">Must be inside <code>/mnt/us</code>. Downloaded images and the screensaver use this folder.</p>

  <label for="interval">Change photo every (minutes)</label>
  <input id="interval" type="number" min="5" max="1440" step="1">
  <p class="cue">1 h = 60 min · 3 h = 180 · 6 h = 360 · 12 h = 720 · 18 h = 1080 · 24 h = 1440</p>

  <label class="inline" for="start-enabled"><input id="start-enabled" type="checkbox"> Use a start time</label>
  <div class="row"><input id="start-time" type="time" value="08:00" step="60"></div>
  <p class="cue">When set, photos change at this time and every interval after it. When off, counting starts when the screensaver starts.</p>

  <label for="light">Front light level when awake</label>
  <div class="row">
    <input id="light" type="number" min="0" max="24" step="1">
    <span class="cue" id="light-max"></span>
  </div>
  <p class="cue">0 is off. The light is always off while the screensaver runs.</p>

  <label for="port">Settings page port (used next time the app starts)</label>
  <input id="port" type="number" min="1" max="65535">

  <div class="buttons">
    <button id="save" class="primary" onclick="save()">Save</button>
    <button onclick="act('/api/download')">Download now</button>
    <button onclick="startNow()">Start screensaver and sleep</button>
    <button onclick="act('/api/reshuffle')">Reshuffle photos</button>
  </div>
  <div id="toast"></div>
</div>

<script>
let maxLight = 24;
let loaded = false;
const $ = id => document.getElementById(id);
const fmt = v => (v === undefined || v === null || v === '') ? '–' : String(v);

async function api(path, opts) {
  const res = await fetch(path, opts);
  let body = {};
  try { body = await res.json(); } catch (e) {}
  if (!res.ok) throw new Error(body.error || ('request failed (' + res.status + ')'));
  return body;
}

function render(s, fillForm) {
  maxLight = s.max_light || 24;
  $('st-count').textContent = s.photo_count + ' in ' + s.settings.folder;
  $('st-address').textContent = s.address || 'Wi-Fi is not connected';
  $('st-wifi').textContent = fmt(s.wifi);
  $('st-summary').textContent = fmt(s.summary);
  $('st-tz').textContent = s.time_zone || 'unknown';
  $('st-running').textContent = s.running ? 'running' : 'not running (Kindle awake)';
  $('st-photo').textContent = fmt(s.last_photo);
  $('st-dl').textContent = fmt(s.last_download);
  $('st-warn').textContent = (s.warnings || []).join('\n');
  $('light-max').textContent = 'levels 0 to ' + maxLight + ' on this Kindle';
  $('light').max = maxLight;
  if (fillForm) {
    $('url').value = s.settings.url || '';
    $('folder').value = s.settings.folder || '';
    $('interval').value = s.settings.interval_minutes;
    $('start-enabled').checked = !!s.settings.start_time_enabled;
    $('start-time').value = s.settings.start_time || '08:00';
    $('light').value = s.settings.light_level >= 0 ? s.settings.light_level : 0;
    $('port').value = s.settings.web_port;
    loaded = true;
  }
}

function toast(msg, isErr) {
  $('toast').textContent = msg || '';
  $('toast').className = isErr ? 'err' : '';
}

async function load() {
  try {
    const s = await api('/api/status');
    render(s, !loaded);
  } catch (e) { toast('Cannot reach the Kindle: ' + e.message, true); }
}

async function save() {
  const body = {
    url: $('url').value.trim(),
    folder: $('folder').value.trim(),
    interval_minutes: parseInt($('interval').value, 10),
    start_time_enabled: $('start-enabled').checked,
    start_time: $('start-time').value || '08:00',
    light_level: parseInt($('light').value, 10),
    web_port: parseInt($('port').value, 10)
  };
  try {
    const s = await api('/api/settings', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    render(s, true);
    toast('Settings saved.');
  } catch (e) { toast(e.message, true); }
}

async function act(path) {
  toast('Working…');
  try {
    const r = await api(path, { method: 'POST' });
    toast(r.message || 'Done.');
    await load();
  } catch (e) { toast(e.message, true); }
}

async function startNow() {
  try {
    await save();
  } catch (e) {}
  await act('/api/start');
}

load();
setInterval(load, 3000);
</script>
</body>
</html>
`
