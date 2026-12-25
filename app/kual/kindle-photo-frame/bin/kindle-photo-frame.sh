#!/bin/sh
# Kindle Photo Frame launcher, run by KUAL.
#
# Stops Amazon's UI, runs the program, and ALWAYS restarts Amazon's UI on the
# way out (normal exit, crash or signal). Modelled on KOReader's
# --framework_stop path (platform/kindle/koreader.sh).

EXT_DIR="/mnt/us/extensions/kindle-photo-frame"
APP_DIR="/mnt/us/kindle-photo-frame"
BIN_SRC="$EXT_DIR/bin/kindle-photo-frame"
BIN_RUN="/var/tmp/kindle-photo-frame.bin"

mkdir -p "$APP_DIR" 2>/dev/null
log() { echo "$(date '+%Y-%m-%d %H:%M:%S') launcher: $*" >> "$APP_DIR/launcher.log" 2>/dev/null; }

# The framework stop sends SIGTERM to the process group when launched from
# KUAL; ignore it so this script survives to restart the UI.
trap '' TERM

if [ ! -f "$BIN_SRC" ]; then
    log "missing $BIN_SRC"
    exit 1
fi
cp -f "$BIN_SRC" "$BIN_RUN" || { log "cannot copy $BIN_SRC to $BIN_RUN"; exit 1; }
chmod 755 "$BIN_RUN" || { log "cannot make $BIN_RUN executable"; exit 1; }

# Current Kindle firmware uses upstart (the job is lab126_gui); very old
# firmware uses the SysV init script.
if [ -x /sbin/stop ] && [ -x /sbin/start ]; then
    INIT_MODE=upstart
else
    INIT_MODE=sysv
fi

net_diag() {
    # Log what Wi-Fi looks like before/after stopping Amazon's UI.
    if command -v ifconfig >/dev/null 2>&1; then
        log "net $1: $(ifconfig wlan0 2>&1 | tr '\n' ' ' | cut -c1-220)"
    fi
    log "route $1: $(tr '\t' ' ' < /proc/net/route 2>/dev/null | tail -n +2 | head -3 | tr '\n' ';')"
}

stop_ui() {
    net_diag before
    log "stopping Amazon's UI ($INIT_MODE)"
    if [ "$INIT_MODE" = "upstart" ]; then
        /sbin/stop lab126_gui
    else
        /etc/init.d/framework stop
    fi
    # Let the framework teardown finish before drawing (KOReader waits ~1.25 s).
    sleep 2
    net_diag after-stop
}

start_ui() {
    log "restarting Amazon's UI ($INIT_MODE)"
    if [ "$INIT_MODE" = "upstart" ]; then
        /sbin/start lab126_gui
    else
        /etc/init.d/framework start
    fi
}

stop_ui

log "starting app: $*"
"$BIN_RUN" --home "$APP_DIR" "$@"
rc=$?
log "app exited with $rc"

# Whatever happened, bring the Kindle back.
lipc-set-prop com.lab126.powerd preventScreenSaver 0 >/dev/null 2>&1
# Remove the inbound rule the app added for the settings page (harmless if absent).
for IPT in /sbin/iptables /usr/sbin/iptables /usr/bin/iptables; do
    if [ -x "$IPT" ]; then
        "$IPT" -D INPUT -p tcp --dport 8080 -j ACCEPT >/dev/null 2>&1
        break
    fi
done
rm -f "$BIN_RUN"
start_ui
log "done"
exit $rc
