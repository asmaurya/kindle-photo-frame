// Package download fetches an image from a URL into the photo folder.
package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// MaxBytes is the largest download accepted.
	MaxBytes = 20 << 20
	// Timeout bounds the whole download.
	Timeout = 60 * time.Second
)

// Result describes a successful download.
type Result struct {
	Filename string // final base name in the folder
	Path     string // full path of the saved file
	Bytes    int64
}

// Fetch downloads the image at rawURL and saves it into folder.
// The file name comes from the server (Content-Disposition), else from the URL;
// it is sanitised and restricted to .jpg/.jpeg/.png, falling back to
// photo-<timestamp>.jpg. The bytes must decode as a JPEG or PNG. The file is
// written to a temporary name and renamed into place.
func Fetch(ctx context.Context, rawURL, folder string) (Result, error) {
	var res Result
	if strings.TrimSpace(rawURL) == "" {
		return res, errors.New("no image URL is set")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return res, errors.New("the image URL must start with http:// or https://")
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return res, fmt.Errorf("bad URL: %w", err)
	}
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return res, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("download failed: server answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return res, fmt.Errorf("download failed: %w", err)
	}
	if len(data) > MaxBytes {
		return res, fmt.Errorf("download failed: image is larger than %d MB", MaxBytes>>20)
	}
	if len(data) == 0 {
		return res, errors.New("download failed: server sent nothing")
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || (format != "jpeg" && format != "png") {
		return res, errors.New("download failed: the file is not a JPEG or PNG image")
	}

	name := chooseName(resp.Header.Get("Content-Disposition"), u, time.Now())
	final := filepath.Join(folder, name)

	if err := os.MkdirAll(folder, 0o755); err != nil {
		return res, fmt.Errorf("cannot create folder: %w", err)
	}
	tmp, err := os.CreateTemp(folder, ".download-*.tmp")
	if err != nil {
		return res, fmt.Errorf("cannot write to folder: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return res, fmt.Errorf("cannot write to folder: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return res, fmt.Errorf("cannot write to folder: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return res, fmt.Errorf("cannot write to folder: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		os.Remove(tmpName)
		return res, fmt.Errorf("cannot write to folder: %w", err)
	}
	if err := os.Rename(tmpName, final); err != nil {
		os.Remove(tmpName)
		return res, fmt.Errorf("cannot save file: %w", err)
	}
	return Result{Filename: name, Path: final, Bytes: int64(len(data))}, nil
}

// chooseName picks the saved file name: the server's name, else the URL's last
// path segment, sanitised, restricted to image extensions, else the fallback.
func chooseName(contentDisposition string, u *url.URL, now time.Time) string {
	candidates := []string{}
	if name := nameFromDisposition(contentDisposition); name != "" {
		candidates = append(candidates, name)
	}
	if u != nil && u.Path != "" {
		if seg := path.Base(u.Path); seg != "" && seg != "." && seg != "/" {
			if unescaped, err := url.PathUnescape(seg); err == nil {
				candidates = append(candidates, unescaped)
			}
		}
	}
	for _, c := range candidates {
		if n, ok := sanitize(c); ok {
			return n
		}
	}
	return fallbackName(now)
}

func nameFromDisposition(v string) string {
	if v == "" {
		return ""
	}
	_, params, err := mime.ParseMediaType(v)
	if err != nil {
		return ""
	}
	return params["filename"]
}

// sanitize validates a proposed name. It rejects anything with a path or a
// non-image extension; it never rewrites a name into something else.
func sanitize(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "", false
	}
	if strings.ContainsAny(name, "/\\\x00") || strings.Contains(name, "..") {
		return "", false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png":
		return name, true
	}
	return "", false
}

func fallbackName(now time.Time) string {
	return "photo-" + now.Format("20060102-150405") + ".jpg"
}
