// Kindle Photo Frame: a small standalone photo-frame app for a jailbroken
// Kindle Paperwhite 3.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata" // the zone database must work without files on the Kindle

	"kindle-photo-frame/internal/app"
	"kindle-photo-frame/internal/device"
	"kindle-photo-frame/internal/display"
	"kindle-photo-frame/internal/input"
	"kindle-photo-frame/internal/power"
	"kindle-photo-frame/internal/webui"
)

func main() {
	home := flag.String("home", "/mnt/us/kindle-photo-frame", "data folder on the Kindle")
	fbPath := flag.String("fb", "/dev/fb0", "framebuffer device")
	selftest := flag.Bool("selftest", false, "run the first-contact self-test and exit")
	flag.Parse()

	if err := os.MkdirAll(*home, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "cannot create data folder:", err)
		os.Exit(1)
	}
	log := app.NewLog(filepath.Join(*home, "kindle-photo-frame.log"))
	log.Printf("--- kindle-photo-frame starting (selftest=%v) ---", *selftest)

	dev, err := display.Open(*fbPath)
	if err != nil {
		log.Printf("cannot open display: %v", err)
		fmt.Fprintln(os.Stderr, "cannot open display:", err)
		os.Exit(1)
	}
	defer dev.Close()

	sys := device.New()
	pw := power.New()
	powerW, perr := input.OpenPower()
	if perr != nil {
		log.Printf("power button device: %v", perr)
	}
	touchW, terr := input.OpenTouch()
	if terr != nil {
		log.Printf("touchscreen device: %v", terr)
	}

	if *selftest {
		failed := app.RunSelfTest(app.SelfTestDeps{
			Log: log, Dev: dev, Sys: sys, Power: pw, PowerW: powerW, TouchW: touchW, Home: *home,
		})
		if failed > 0 {
			os.Exit(1)
		}
		return
	}

	screen := app.NewDeviceScreen(dev)
	a, err := app.New(app.Options{
		Home: *home, Screen: screen, Sys: sys, Power: pw, PowerW: powerW, TouchW: touchW, Log: log,
	})
	if err != nil {
		log.Printf("init: %v", err)
		fmt.Fprintln(os.Stderr, "init:", err)
		os.Exit(1)
	}

	// Settings page (menu mode only: the Kindle is asleep during the screensaver).
	port := a.Status().Settings.WebPort
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Printf("web page: cannot listen on port %d: %v (continuing without it)", port, err)
	} else {
		handler := webui.Handler(a)
		logged := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Log page loads and actions; the status poll every few seconds is too noisy.
			if r.Method == http.MethodGet && r.URL.Path == "/api/status" {
				handler.ServeHTTP(w, r)
				return
			}
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			handler.ServeHTTP(rec, r)
			log.Printf("web: %s %s -> %d", r.Method, r.URL.Path, rec.status)
		})
		srv := &http.Server{Handler: logged, ReadHeaderTimeout: 10 * time.Second}
		go func() {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("web page stopped: %v", err)
			}
		}()
		log.Printf("settings page: http://%s:%d", a.Status().IP, port)
		defer srv.Close()
	}

	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		log.Printf("signal received, exiting")
		a.RequestExit()
	}()

	if err := a.Run(); err != nil {
		log.Printf("run: %v", err)
		os.Exit(1)
	}
}

// statusRecorder remembers the HTTP status code for request logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
