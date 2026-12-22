#!/bin/sh
# Tests the patched moonlight/script/launch.sh with stand-in commands:
#   1. start_moonlight: the LD_PRELOAD list and the layers environment
#   2. main: the on-screen menus (bin/moonlight-ui) run first; "stream" starts
#      Moonlight; a failing or missing UI, or config/classic_ui, brings back
#      the old terminal menus
# SPDX-License-Identifier: GPL-3.0-or-later
set -u
here=$(cd "$(dirname "$0")" && pwd)
launch=${1:-$here/../../../moonlight/script/launch.sh}
work=$(mktemp -d) || exit 1
trap 'rm -rf "$work"' EXIT
fail=0
check() { # name, condition result (0 = ok)
    if [ "$2" -eq 0 ]; then echo "ok   $1"; else echo "FAIL $1"; fail=$((fail + 1)); fi
}

app=$work/moonlight
mkdir -p "$app/bin" "$app/lib" "$app/config" "$app/script" "$work/stubs" "$work/tmp"
# stand-ins for everything the script runs that is not shell
for c in rapid-splash killall cpuclock sleep tail pgrep; do
    printf '#!/bin/sh\nexit 0\n' > "$work/stubs/$c"
    chmod +x "$work/stubs/$c"
done
cat > "$work/stubs/script" <<'EOS'
#!/bin/sh
# script -c "<command>" <file>: record the command and the environment
printf '%s\n' "$2" >> "$RECORD.cmd"
printf '%s\n' "${MLAYERS_CONFIG-unset}" > "$RECORD.cfg"
printf '%s\n' "${MLAYERS_LOG-unset}" > "$RECORD.log"
EOS
chmod +x "$work/stubs/script"

# the script with the device paths pointed at the temp folder (the SD card
# folder and /tmp both; /tmp first, as the temp folder itself lives under /tmp),
# and without the final call to main
sed -e "s#/tmp/#$work/tmp/#g" -e "s#/mnt/SDCARD/App/moonlight#$app#g" -e '$d' "$launch" > "$work/launch_under_test.sh"
tail -n 1 "$launch" | grep -q '^main' || { echo "FAIL launch.sh no longer ends with 'main'"; exit 1; }

run() { # record-name
    RECORD=$work/$1 PATH="$work/stubs:$PATH" sh -c ". '$work/launch_under_test.sh'; monitor_output() { :; }; start_moonlight" >/dev/null 2>&1
}
export RECORD

# ---- 1. start_moonlight ------------------------------------------------------------
touch "$app/lib/libuuid.so"
run without
grep -q "LD_PRELOAD=$app/lib/libuuid.so moonlight -config ../config/moonlight.conf stream" "$work/without.cmd"
check "without libmlayers.so: command is the stock one" $?
[ "$(cat "$work/without.cfg")" = unset ]
check "without libmlayers.so: MLAYERS_CONFIG not set" $?

touch "$app/lib/libmlayers.so"
run with
grep -q "LD_PRELOAD=$app/lib/libuuid.so:$app/lib/libmlayers.so moonlight -config ../config/moonlight.conf stream" "$work/with.cmd"
check "with libmlayers.so: both libraries preloaded, libuuid first" $?
[ "$(cat "$work/with.cfg")" = "$app/config/layers.cfg" ]
check "with libmlayers.so: MLAYERS_CONFIG points at config/layers.cfg" $?
[ "$(cat "$work/with.log")" = "$app/config/mlayers.log" ]
check "with libmlayers.so: MLAYERS_LOG goes to the SD card (config/mlayers.log)" $?
[ "$(cat "$work/without.log")" = unset ]
check "without libmlayers.so: MLAYERS_LOG not set" $?

# ---- 2. main: the on-screen menus ----------------------------------------------------
# util.sh is replaced by stand-ins that record what the old flow would have done
cat > "$app/script/util.sh" <<'EOS'
save_fb_properties() { :; }
is_process_running() { return 1; }
is_file_exist() { return 1; }          # do_cleanup must not delete anything real
get_user_app() { echo classic-menu >> "$RECORD.calls"; [ -n "${STUB_PICK-}" ] && touch "$STUB_PICK"; }
EOS
cat > "$app/bin/pressMenu2Term" <<'EOS'
#!/bin/sh
exit 0
EOS
cat > "$app/bin/neo-st" <<'EOS'
#!/bin/sh
echo classic-pair >> "$RECORD.calls"
EOS
chmod +x "$app/bin/pressMenu2Term" "$app/bin/neo-st"

cat > "$work/ui_ok" <<'EOS'
#!/bin/sh
printf '%s\n' "$*" > "$RECORD.uiargs"
echo "ui diagnostics" >&2
[ -n "${UI_STREAM-}" ] && printf 'stream\n' > "$UI_CMD"
exit "${UI_STATUS-0}"
EOS
chmod +x "$work/ui_ok"
install_ui() { cp "$work/ui_ok" "$app/bin/moonlight-ui"; chmod +x "$app/bin/moonlight-ui"; }

# a main run: prints nothing, leaves RECORD.calls (what ran) behind
UI_CMD=$work/tmp/mlui_cmd
export UI_CMD
mainrun() { # record-name
    rm -f "$work/$1.calls" "$work/$1.cmd"
    RECORD=$work/$1 PATH="$work/stubs:$PATH" sh -c ". '$work/launch_under_test.sh'; monitor_output() { :; }; main" >/dev/null 2>&1
}
calls() { cat "$work/$1.calls" 2>/dev/null | tr '\n' ' '; }
streamed() { [ -s "$work/$1.cmd" ]; }

install_ui
rm -f "$app/config/pairdone" "$app/config/classic_ui"

UI_STREAM=1 mainrun gui_stream
streamed gui_stream
check "UI says stream: Moonlight is started" $?
[ -z "$(calls gui_stream)" ]
check "UI says stream: the old terminal menus are not used" $?
[ "$(cat "$work/gui_stream.uiargs")" = "-dir $app -rotate 180 -cmdfile $work/tmp/mlui_cmd" ]
check "UI gets the app folder, rotation 180 and the command file ($(cat "$work/gui_stream.uiargs"))" $?
grep -q "ui diagnostics" "$app/config/mlui.log"
check "UI's error output is kept in config/mlui.log" $?
[ ! -e "$UI_CMD" ]
check "the command file is removed once read" $?

mainrun gui_exit
! streamed gui_exit && [ -z "$(calls gui_exit)" ]
check "UI exits without streaming: nothing else runs" $?

echo stream > "$UI_CMD"   # left over from a crashed earlier run
mainrun gui_stale
! streamed gui_stale
check "a stale command file does not start a stream" $?

echo 0 > "$app/config/ui_rotate"
mainrun rot0
grep -q -- '-rotate 0 ' "$work/rot0.uiargs"
check "config/ui_rotate = 0 gives -rotate 0" $?
printf 'banana\n' > "$app/config/ui_rotate"
mainrun rotjunk
grep -q -- '-rotate 180 ' "$work/rotjunk.uiargs"
check "junk in config/ui_rotate falls back to 180" $?
rm -f "$app/config/ui_rotate"

# ---- 3. when the UI is not used or does not work ----------------------------------------
touch "$app/config/pairdone"
UI_STATUS=1 mainrun fail_paired
[ "$(calls fail_paired)" = "classic-menu " ]
check "UI fails, paired: the old app menu runs" $?
! streamed fail_paired
check "UI fails, paired, nothing picked: no stream" $?

UI_STATUS=1 STUB_PICK=$work/tmp/launch mainrun fail_pick
streamed fail_pick
check "UI fails, old menu picks an app: the old flow still streams" $?
rm -f "$work/tmp/launch"

rm -f "$app/config/pairdone"
UI_STATUS=1 mainrun fail_unpaired
[ "$(calls fail_unpaired)" = "classic-pair " ]
check "UI fails, not paired: the old pairing terminal runs" $?

touch "$app/config/classic_ui"
UI_STREAM=1 mainrun classic_file
[ ! -e "$work/classic_file.uiargs" ] && [ "$(calls classic_file)" = "classic-pair " ]
check "config/classic_ui: the UI is not started, the old menus run" $?
rm -f "$app/config/classic_ui"

rm "$app/bin/moonlight-ui"
mainrun no_ui
[ "$(calls no_ui)" = "classic-pair " ]
check "no bin/moonlight-ui (the old install): the old menus run" $?
install_ui
chmod -x "$app/bin/moonlight-ui"
mainrun no_exec
[ "$(calls no_exec)" = "classic-pair " ]
check "bin/moonlight-ui not executable: the old menus run" $?

# the script is still plain sh
sh -n "$launch"
check "launch.sh parses with sh" $?

[ "$fail" -eq 0 ] && echo "all launch checks passed" || { echo "$fail launch check(s) failed"; exit 1; }
