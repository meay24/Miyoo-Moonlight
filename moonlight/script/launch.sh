#!/bin/sh
export moonlightdir=/mnt/SDCARD/App/moonlight
export moonlightconf=$moonlightdir/config/moonlight.conf
export sysdir=/mnt/SDCARD/.tmp_update
export miyoodir=/mnt/SDCARD/miyoo
cd $moonlightdir/bin
export PATH=$PATH:$PWD
export HOME=$(dirname "$PWD")
rm -rf /tmp/st_exit

do_cleanup() {
    is_process_running "rapid-splash" && killall -9 "rapid-splash"
    is_process_running "tail" && killall -9 "tail"
    is_process_running "neo-st" && touch /tmp/st_exit
    is_process_running "moonlight" && killall -15 "moonlight"
    is_process_running "pressMenu2Term" && killall -15 "pressMenu2Term"
    is_file_exist "/tmp/output" && rm -rf "/tmp/output"
    is_file_exist "/tmp/launch" && rm "/tmp/launch"
    is_file_exist "/tmp/framebuffer_vinfo.bin" && rm "/tmp/framebuffer_vinfo.bin"
    is_file_exist "$moonlightdir/config/framebuffer_vinfo.bin" && rm "$moonlightdir/config/framebuffer_vinfo.bin"
    sync
}

monitor_output() { # manages the splash screen based on the output of moonlight from sunshine
  tail -f /tmp/output | while read -r line; do
    
    if echo "$line" | grep -q -E "Starting RTSP handshake...Audio port: 48000|Starting video stream"; then
      echo "Matched Input stream"
      killall -9 rapid-splash
      echo "Killing splash"
      break
    fi
    
    if echo "$line" | grep -q -E "RTSP ANNOUNCE request failed: 503|Can't find app|Starting RTSP handshake...RTSP OPTIONS request failed: 552"; then
      echo "Failure detected. Closing everything."
      do_cleanup
      sleep 2
    fi

  done
}

start_moonlight() {
    export LD_LIBRARY_PATH=../lib:/lib:/config/lib:/mnt/SDCARD/miyoo/lib:/mnt/SDCARD/.tmp_update/lib:/mnt/SDCARD/.tmp_update/lib/parasyte:/sbin:/usr/sbin:/bin:/usr/bin
    (rapid-splash $moonlightdir/splash 0 0 0 50 & sleep 10; killall -9 rapid-splash) &
    export SDL_VIDEODRIVER=mmiyoo
    export SDL_AUDIODRIVER=mmiyoo
    export EGL_VIDEODRIVER=mmiyoo
    
   
    if [ -f /mnt/SDCARD/.tmp_update/script/stop_audioserver.sh ]; then
        /mnt/SDCARD/.tmp_update/script/stop_audioserver.sh
    else
        killall audioserver
        killall audioserver.mod
    fi
      
    cpuclock 1700
    monitor_output &

    # Moonlight Controls: button layers. lib/libmlayers.so sits between
    # Moonlight and SDL; config/layers.cfg says what the buttons do. Delete
    # either file (or put "enabled 0" in layers.cfg) to get the stock buttons.
    preload="$moonlightdir/lib/libuuid.so"
    if [ -f "$moonlightdir/lib/libmlayers.so" ]; then
        preload="$preload:$moonlightdir/lib/libmlayers.so"
        export MLAYERS_CONFIG="$moonlightdir/config/layers.cfg"
        export MLAYERS_LOG="$moonlightdir/config/mlayers.log"   # what it did; read it on a PC
    fi
    script -c "LD_PRELOAD=$preload moonlight -config ../config/moonlight.conf stream" /tmp/output
}

# The on-screen menus (bin/moonlight-ui): pairing, choosing the app, video
# settings, button layers. "Start streaming" makes it write "stream" to
# $uicmd and exit; this script then starts Moonlight, as the old menus did.
#   - Create config/classic_ui (an empty file) to use the old terminal menus.
#   - If bin/moonlight-ui cannot start (exit status other than 0), the old
#     terminal menus run instead. Its error output is in config/mlui.log.
#   - config/ui_rotate holds 0 if the picture is upside down (default 180).
uicmd=/tmp/mlui_cmd

gui_wanted() {
    [ -x "$moonlightdir/bin/moonlight-ui" ] && [ ! -f "$moonlightdir/config/classic_ui" ]
}

run_gui() {
    rm -f "$uicmd"
    rotate=180
    if [ -f "$moonlightdir/config/ui_rotate" ]; then
        rotate=$(head -n 1 "$moonlightdir/config/ui_rotate" | tr -dc '0-9')
    fi
    case "$rotate" in
        0|180) ;;
        *) rotate=180 ;;
    esac
    "$moonlightdir/bin/moonlight-ui" -dir "$moonlightdir" -rotate "$rotate" -cmdfile "$uicmd" 2> "$moonlightdir/config/mlui.log"
    [ $? -eq 0 ] || return 1
    if [ -f "$uicmd" ] && grep -q '^stream' "$uicmd"; then
        rm -f "$uicmd"
        start_moonlight
    fi
    return 0
}

main() {
    . $moonlightdir/script/util.sh
    save_fb_properties # to restore framebuffer properties on the way out, stops black screens leaving back to mainui
    touch /tmp/output 

    if gui_wanted && run_gui; then
        : # the on-screen menus did it all (and streamed, if asked to)
    elif [ -f $moonlightdir/config/pairdone ]; then
        get_user_app
        if [ -f /tmp/launch ]; then
            start_moonlight
            do_cleanup
        else
            do_cleanup
        fi
    else
        $moonlightdir/bin/pressMenu2Term neo-st &
        $moonlightdir/bin/neo-st -e $moonlightdir/script/pair.sh
        if [ -d "$moonlightdir/.cache" ] && [ -f "$moonlightdir/config/pairdone" ]; then # second catch for this file
            get_user_app
            start_moonlight
            do_cleanup
        fi
    fi

    if pgrep "rapid-splash" > /dev/null; then
      sleep 5 && killall -9 rapid-splash
    else
      echo "rapid-splash is not running."
    fi
    do_cleanup
}

main