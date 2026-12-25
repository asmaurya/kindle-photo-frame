package download

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 8, 8))
	for i := range img.Pix {
		img.Pix[i] = 100
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.NRGBA{1, 2, 3, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func listNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestFetchUsesContentDispositionName(t *testing.T) {
	jpg := testJPEG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="beach-kindle.jpg"`)
		w.Write(jpg)
	}))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "new", "folder")
	res, err := Fetch(context.Background(), srv.URL+"/image/current", dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Filename != "beach-kindle.jpg" || res.Path != filepath.Join(dir, "beach-kindle.jpg") || res.Bytes != int64(len(jpg)) {
		t.Fatalf("unexpected result: %+v", res)
	}
	data, err := os.ReadFile(res.Path)
	if err != nil || !bytes.Equal(data, jpg) {
		t.Fatalf("saved bytes differ: %v", err)
	}
}

func TestFetchUsesURLName(t *testing.T) {
	pngData := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(pngData)
	}))
	defer srv.Close()
	dir := t.TempDir()
	res, err := Fetch(context.Background(), srv.URL+"/photos/sunset.PNG", dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Filename != "sunset.PNG" {
		t.Fatalf("filename = %q", res.Filename)
	}
}

func TestFetchSanitizesBadNames(t *testing.T) {
	jpg := testJPEG(t)
	cases := []struct {
		disp string
		path string
	}{
		{`attachment; filename="../../etc/passwd"`, "/image/current"},
		{`attachment; filename="evil.sh"`, "/image/current"},
		{`attachment; filename=""`, "/image/current"},
		{``, "/image/current"},
		{``, "/image/..%2f..%2fetc"},
		{`attachment; filename="a\\b.jpg"`, "/x"},
		{`attachment; filename="x..y.jpg"`, "/x"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.disp != "" {
				w.Header().Set("Content-Disposition", c.disp)
			}
			w.Write(jpg)
		}))
		dir := t.TempDir()
		res, err := Fetch(context.Background(), srv.URL+c.path, dir)
		srv.Close()
		if err != nil {
			t.Fatalf("case %q %q: %v", c.disp, c.path, err)
		}
		if !strings.HasPrefix(res.Filename, "photo-") || !strings.HasSuffix(res.Filename, ".jpg") {
			t.Fatalf("case %q %q: name %q not replaced by fallback", c.disp, c.path, res.Filename)
		}
		if strings.Contains(res.Filename, "/") || strings.Contains(res.Filename, "..") {
			t.Fatalf("unsafe name %q", res.Filename)
		}
		names := listNames(t, dir)
		if len(names) != 1 || names[0] != res.Filename {
			t.Fatalf("folder has %v, want only %s", names, res.Filename)
		}
	}
}

func TestFetchRejectsNonImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="x.jpg"`)
		w.Write([]byte("<html>not an image</html>"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	_, err := Fetch(context.Background(), srv.URL+"/image/current", dir)
	if err == nil || !strings.Contains(err.Error(), "not a JPEG or PNG") {
		t.Fatalf("err = %v", err)
	}
	if names := listNames(t, dir); len(names) != 0 {
		t.Fatalf("files left behind: %v", names)
	}
}

func TestFetchRejectsOversize(t *testing.T) {
	jpg := testJPEG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := bytes.Repeat([]byte{0}, 1<<20)
		for n := 0; n < MaxBytes/(1<<20)+2; n++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
		_ = jpg
	}))
	defer srv.Close()
	dir := t.TempDir()
	_, err := Fetch(context.Background(), srv.URL+"/big.jpg", dir)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("err = %v", err)
	}
	if names := listNames(t, dir); len(names) != 0 {
		t.Fatalf("files left behind: %v", names)
	}
}

func TestFetchRejectsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	dir := t.TempDir()
	_, err := Fetch(context.Background(), srv.URL+"/image/current", dir)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v", err)
	}
}

func TestFetchRejectsBadURLs(t *testing.T) {
	for _, u := range []string{"", "ftp://example.com/a.jpg", "file:///etc/passwd", "not a url", "http://"} {
		if _, err := Fetch(context.Background(), u, t.TempDir()); err == nil {
			t.Errorf("accepted URL %q", u)
		}
	}
}

func TestFetchSameNameReplaces(t *testing.T) {
	first := testJPEG(t)
	second := testPNG(t)
	which := &first
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="same.jpg"`)
		w.Write(*which)
	}))
	defer srv.Close()
	dir := t.TempDir()
	if _, err := Fetch(context.Background(), srv.URL+"/image/current", dir); err != nil {
		t.Fatal(err)
	}
	which = &second
	res, err := Fetch(context.Background(), srv.URL+"/image/current", dir)
	if err != nil {
		t.Fatal(err)
	}
	names := listNames(t, dir)
	if len(names) != 1 || names[0] != "same.jpg" {
		t.Fatalf("names = %v", names)
	}
	data, _ := os.ReadFile(res.Path)
	if !bytes.Equal(data, second) {
		t.Fatal("file was not replaced")
	}
}

func TestFetchDifferentNamesAccumulate(t *testing.T) {
	jpg := testJPEG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := map[string]string{"/a": "a-kindle.jpg", "/b": "b-kindle.jpg"}[r.URL.Path]
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Write(jpg)
	}))
	defer srv.Close()
	dir := t.TempDir()
	for _, p := range []string{"/a", "/b"} {
		if _, err := Fetch(context.Background(), srv.URL+p, dir); err != nil {
			t.Fatal(err)
		}
	}
	names := listNames(t, dir)
	if len(names) != 2 {
		t.Fatalf("names = %v", names)
	}
}

func TestFetchTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Fetch(ctx, srv.URL+"/slow.jpg", t.TempDir())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("timeout not honoured: %v", time.Since(start))
	}
}

func TestChooseNameFromRFC2231Disposition(t *testing.T) {
	u, _ := url.Parse("http://host/image/current")
	now := time.Date(2026, 12, 25, 9, 8, 7, 0, time.UTC)
	name := chooseName(`attachment; filename*=UTF-8''caf%C3%A9.jpg`, u, now)
	if name != "café.jpg" {
		t.Fatalf("name = %q", name)
	}
	// No usable name -> fallback with timestamp.
	if got := chooseName("", u, now); got != "photo-20261225-090807.jpg" {
		t.Fatalf("fallback = %q", got)
	}
}
