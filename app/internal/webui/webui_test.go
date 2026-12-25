package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kindle-photo-frame/internal/settings"
)

type fakeController struct {
	status       Status
	saveErr      error
	saved        *settings.Settings
	downloadErr  error
	downloadMsg  string
	downloads    int
	startErr     error
	starts       int
	reshuffles   int
	reshuffleErr error
}

func (f *fakeController) Status() Status { return f.status }
func (f *fakeController) SaveSettings(s settings.Settings) (Status, error) {
	if f.saveErr != nil {
		return Status{}, f.saveErr
	}
	f.saved = &s
	f.status.Settings = s
	return f.status, nil
}
func (f *fakeController) DownloadNow() (string, error) {
	f.downloads++
	if f.downloadErr != nil {
		return "", f.downloadErr
	}
	return f.downloadMsg, nil
}
func (f *fakeController) Start() error {
	f.starts++
	return f.startErr
}
func (f *fakeController) Reshuffle() error {
	f.reshuffles++
	return f.reshuffleErr
}

func newTest(f *fakeController) *httptest.Server {
	if f.status.MaxLight == 0 {
		f.status.MaxLight = 24
	}
	if f.status.Settings.Folder == "" {
		f.status.Settings = settings.Defaults()
	}
	return httptest.NewServer(Handler(f))
}

func do(t *testing.T, method, url, body string) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	json.NewDecoder(res.Body).Decode(&m)
	return res, m
}

func TestStatusJSON(t *testing.T) {
	f := &fakeController{status: Status{
		PhotoCount:   14,
		Warnings:     nil,
		LastDownload: "beach-kindle.jpg",
		LastPhoto:    "/mnt/us/pics/beach-kindle.jpg",
		TimeZone:     "Asia/Kolkata",
		IP:           "192.168.1.50",
		Address:      "http://192.168.1.50:8080",
		Summary:      "Photos will be shuffled every 15 min, counting from when the screensaver starts.",
	}}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()

	res, body := do(t, "GET", srv.URL+"/api/status", "")
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if body["photo_count"].(float64) != 14 || body["address"] != "http://192.168.1.50:8080" {
		t.Fatalf("body = %v", body)
	}
	if body["summary"] != "Photos will be shuffled every 15 min, counting from when the screensaver starts." {
		t.Fatalf("summary missing from status: %v", body["summary"])
	}
	ws, ok := body["warnings"].([]any)
	if !ok || len(ws) != 0 {
		t.Fatalf("warnings should be an empty array, got %v", body["warnings"])
	}
	if !strings.Contains(res.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("content type %q", res.Header.Get("Content-Type"))
	}
}

func TestIndexPage(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("status %d type %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	buf := new(strings.Builder)
	b, _ := readAll(res)
	buf.Write(b)
	html := buf.String()
	for _, want := range []string{
		"Kindle Photo Frame", "Start screensaver and sleep", "Reshuffle photos", "Download now",
		"1 h = 60 min", "3 h = 180", "6 h = 360", "12 h = 720", "18 h = 1080", "24 h = 1440",
		"/api/settings", "/api/start", "/api/reshuffle", "/api/download", "/api/status",
		"st-summary", ">Schedule<", "s.summary",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("page missing %q", want)
		}
	}
}

func readAll(res *http.Response) ([]byte, error) {
	b := make([]byte, 0, 4096)
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		b = append(b, buf[:n]...)
		if err != nil {
			return b, nil
		}
	}
}

func TestSaveSettings(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	body := `{"url":"http://192.168.1.20:8765/image/current","folder":"/mnt/us/pics","interval_minutes":60,"start_time_enabled":true,"start_time":"08:15","light_level":10,"web_port":8080}`
	res, m := do(t, "POST", srv.URL+"/api/settings", body)
	if res.StatusCode != 200 {
		t.Fatalf("status %d: %v", res.StatusCode, m)
	}
	if f.saved == nil || f.saved.IntervalMinutes != 60 || f.saved.StartTime != "08:15" || !f.saved.StartTimeEnabled || f.saved.LightLevel != 10 {
		t.Fatalf("saved = %+v", f.saved)
	}
	if m["settings"] == nil {
		t.Fatalf("response has no settings: %v", m)
	}
}

func TestSaveSettingsValidationError(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}, saveErr: errors.New("Photo folder must be inside /mnt/us")}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	res, m := do(t, "POST", srv.URL+"/api/settings", `{"folder":"/etc"}`)
	if res.StatusCode != 400 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if m["error"] != "Photo folder must be inside /mnt/us" {
		t.Fatalf("body = %v", m)
	}
}

func TestSaveSettingsBadJSON(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	res, m := do(t, "POST", srv.URL+"/api/settings", `{oops`)
	if res.StatusCode != 400 || m["error"] == nil {
		t.Fatalf("status %d body %v", res.StatusCode, m)
	}
	if f.saved != nil {
		t.Fatal("settings saved despite bad JSON")
	}
}

func TestDownloadAction(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}, downloadMsg: "Downloaded: beach-kindle.jpg"}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	res, m := do(t, "POST", srv.URL+"/api/download", "")
	if res.StatusCode != 200 || f.downloads != 1 || m["message"] != "Downloaded: beach-kindle.jpg" {
		t.Fatalf("status %d downloads %d body %v", res.StatusCode, f.downloads, m)
	}
	f.downloadErr = errors.New("download failed: no route to host")
	res, m = do(t, "POST", srv.URL+"/api/download", "")
	if res.StatusCode != 502 || !strings.Contains(m["error"].(string), "no route") {
		t.Fatalf("status %d body %v", res.StatusCode, m)
	}
}

func TestStartAndReshuffleActions(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	res, _ := do(t, "POST", srv.URL+"/api/start", "")
	if res.StatusCode != 200 || f.starts != 1 {
		t.Fatalf("start: status %d starts %d", res.StatusCode, f.starts)
	}
	res, m := do(t, "POST", srv.URL+"/api/reshuffle", "")
	if res.StatusCode != 200 || f.reshuffles != 1 {
		t.Fatalf("reshuffle: status %d reshuffles %d body %v", res.StatusCode, f.reshuffles, m)
	}
	f.startErr = errors.New("No photos in /mnt/us/pics")
	res, m = do(t, "POST", srv.URL+"/api/start", "")
	if res.StatusCode != 409 || m["error"] != "No photos in /mnt/us/pics" {
		t.Fatalf("start error: status %d body %v", res.StatusCode, m)
	}
}

func TestMethodsEnforced(t *testing.T) {
	f := &fakeController{status: Status{MaxLight: 24}}
	f.status.Settings = settings.Defaults()
	srv := newTest(f)
	defer srv.Close()
	for _, p := range []string{"/api/settings", "/api/download", "/api/start", "/api/reshuffle"} {
		res, _ := do(t, "GET", srv.URL+p, "")
		if res.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("GET %s = %d, want 405", p, res.StatusCode)
		}
	}
	res, _ := do(t, "POST", srv.URL+"/api/status", "")
	if res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/status = %d, want 405", res.StatusCode)
	}
}
