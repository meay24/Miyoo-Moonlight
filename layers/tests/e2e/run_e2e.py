#!/usr/bin/env python3
"""End-to-end test of libmlayers.so.

The real shim is LD_PRELOADed into a fake moonlight process that links a fake
libSDL2 and a fake libmoonlight-common.  Physical buttons are written into a
FIFO as struct input_event records; everything the "host" would receive is read
back from the fake LiSend* log.  Everything the *application* receives from SDL
is read from the process' stdout.

SPDX-License-Identifier: GPL-3.0-or-later
"""
import os, re, struct, subprocess, sys, tempfile, time, shutil

BUILD = os.path.abspath(sys.argv[1])
ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

# evdev codes of the Miyoo Mini Plus buttons (see ml_config.c)
CODE = dict(UP=103, DOWN=108, LEFT=105, RIGHT=106, A=57, B=29, X=42, Y=56,
            L1=18, R1=20, L2=15, R2=14, SELECT=97, START=28, MENU=1)
REC = "ll" + "HHi"          # struct input_event on this machine
checks = fails = 0


def check(cond, what, detail=""):
    global checks, fails
    checks += 1
    if not cond:
        fails += 1
        print("  FAIL:", what, detail)


CONTROLLER = r'''
mlayers 1
active "Controller"
profile "Controller"
  mouse_speed 500
  mouse_accel 0
  wheel_rate 8
  modifiers MENU
  layer "Base"
    base
    bind A pad A
    bind B pad B
    bind X pad X
    bind Y pad Y
    bind UP pad UP
    bind DOWN pad DOWN
    bind LEFT pad LEFT
    bind RIGHT pad RIGHT
    bind L1 pad LB
    bind R1 pad RB
    bind L2 pad LT
    bind R2 pad RT
    bind START pad START
    bind SELECT pad BACK
    bind MENU pad GUIDE
    bind MENU+X layer toggle "Camera"
    bind MENU+UP layer toggle "Move"
    bind MENU+R1 layer toggle "Mouse"
  layer "Camera"
    group face
    bind X stick R up
    bind B stick R down
    bind A stick R right
    bind Y stick R left
  layer "Move"
    group dpad
    bind UP stick L up
    bind DOWN stick L down
    bind LEFT stick L left
    bind RIGHT stick L right
  layer "Mouse"
    group dpad
    bind UP mouse move up
    bind DOWN mouse move down
    bind LEFT mouse move left
    bind RIGHT mouse move right
    bind L2 mouse click left
    bind R2 mouse click right
    bind R1 mouse wheel up
    bind L1 mouse wheel down
'''

KEYBOARD = r'''
mlayers 1
profile "Keys"
  layer "Base"
    base
    bind A key SPACE
    bind B key C-S-ESC
'''


class Run:
    def __init__(self, cfg, enabled_evdev=True, env=None, preload=True):
        self.tmp = tempfile.mkdtemp(prefix="mlayers-e2e-")
        t = self.tmp
        self.cfg_path = os.path.join(t, "layers.cfg")
        if cfg is not None:
            open(self.cfg_path, "w").write(cfg)
        self.ev_path = os.path.join(t, "event0")
        self.sdl_path = os.path.join(t, "sdl.in")
        self.li_log = os.path.join(t, "li.log")
        self.sh_log = os.path.join(t, "mlayers.log")
        os.mkfifo(self.ev_path)
        os.mkfifo(self.sdl_path)
        # keep a writer open so the app never sees EOF
        self.ev_w = os.open(self.ev_path, os.O_RDWR)
        self.sdl_w = os.open(self.sdl_path, os.O_RDWR)
        e = dict(os.environ)
        e.update(MLAYERS_CONFIG=self.cfg_path, MLAYERS_LOG=self.sh_log, FAKE_LI_LOG=self.li_log,
                 FAKE_SDL_IN=self.sdl_path,
                 MLAYERS_EVDEV=self.ev_path if enabled_evdev else os.path.join(t, "nope"))
        if preload:
            e["LD_PRELOAD"] = os.path.join(BUILD, "libmlayers.so")
        e.update(env or {})
        self.out_path = os.path.join(t, "app.out")
        self.out_f = open(self.out_path, "w")
        self.p = subprocess.Popen([os.path.join(BUILD, "fake_moonlight")], env=e,
                                  stdout=self.out_f, stderr=subprocess.STDOUT)
        wait_for(lambda: "ready" in self.app_out(), 3, "app start")
        if preload:
            wait_for(lambda: os.path.exists(self.sh_log) and os.path.getsize(self.sh_log) > 0, 3, "shim init")

    # -- inputs --
    def btn(self, name, value):
        os.write(self.ev_w, struct.pack(REC, 0, 0, 1, CODE[name], value))
        os.write(self.ev_w, struct.pack(REC, 0, 0, 0, 0, 0))             # EV_SYN
    def down(self, name): self.btn(name, 1)
    def up(self, name): self.btn(name, 0)
    def press(self, name, hold=0.02):
        self.down(name); time.sleep(hold); self.up(name); time.sleep(0.03)
    def sdl(self, typ): os.write(self.sdl_w, ("ev %x\n" % typ).encode())

    # -- outputs --
    def app_out(self):
        return open(self.out_path).read()
    def app_events(self):
        return [int(x, 16) for x in re.findall(r"^event ([0-9a-f]+)$", self.app_out(), re.M)]
    def li(self):
        return open(self.li_log).read().splitlines() if os.path.exists(self.li_log) else []
    def li_take(self):
        l = self.li(); open(self.li_log, "w").close() if os.path.exists(self.li_log) else None
        return l
    def shim_log(self):
        return open(self.sh_log).read()
    def settle(self, s=0.08): time.sleep(s)

    def close(self):
        if self.p.poll() is None:
            self.p.terminate()
        try:
            self.p.wait(5)
        except subprocess.TimeoutExpired:
            self.p.kill()
        for fd in (self.ev_w, self.sdl_w):
            os.close(fd)
        self.out_f.close()
        shutil.rmtree(self.tmp, ignore_errors=True)


def wait_for(pred, timeout, what):
    end = time.time() + timeout
    while time.time() < end:
        if pred():
            return True
        time.sleep(0.01)
    check(False, "timed out waiting for " + what)
    return False


def flags(line):
    m = re.search(r"flags=([0-9a-f]{4})", line)
    return m.group(1) if m else None


def quit_app(r):
    r.sdl(0x100)
    wait_for(lambda: r.p.poll() is not None, 3, "app exit")


# ---------------------------------------------------------------- scenarios --
def test_passthrough(title, cfg, expect_log, **kw):
    print("passthrough:", title)
    r = Run(cfg, **kw)
    try:
        for t in (0x300, 0x301, 0x303, 0x400, 0x8000):
            r.sdl(t)
        r.btn("A", 1) if kw.get("enabled_evdev", True) else None
        r.settle(0.15)
        check(r.app_events() == [0x300, 0x301, 0x303, 0x400, 0x8000],
              "every SDL event reaches the app untouched", str(r.app_events()))
        check(r.li() == [], "nothing is sent to the host", str(r.li()))
        check(expect_log in r.shim_log(), "log explains why (%s)" % expect_log, r.shim_log())
        quit_app(r)
        check(r.p.returncode == 0 and "quit" in r.app_out(), "app still quits normally")
    finally:
        r.close()


def test_no_preload():
    print("sanity: the fake app without the shim")
    r = Run(CONTROLLER, preload=False, env={})
    try:
        r.sdl(0x300); r.settle(0.1)
        check(r.app_events() == [0x300], "fake app sees the event")
        quit_app(r)
    finally:
        r.close()


def test_controller():
    print("active: controller profile")
    r = Run(CONTROLLER)
    try:
        wait_for(lambda: "active, profile: Controller" in r.shim_log(), 2, "shim active")
        log = r.shim_log()
        check("gamepad: yes" in log, "profile uses the gamepad", log)
        wait_for(lambda: len(r.li()) >= 2, 2, "arrival + neutral pad")
        li = r.li_take()
        check(li[:1] == ["arrival ctrl=0 mask=1 type=1 buttons=f7ff caps=1"], "controller arrival first", str(li))
        check(li[1:2] == ["multi ctrl=0 mask=1 flags=0000 lt=0 rt=0 l=0,0 r=0,0"], "then a neutral pad", str(li))

        # SDL keyboard events (what the stock driver makes from the same buttons) are dropped,
        # everything else (frames = user events, mouse) goes through
        for t in (0x300, 0x301, 0x302, 0x303, 0x8000, 0x400, 0x401):
            r.sdl(t)
        r.settle(0.15)
        check(r.app_events() == [0x8000, 0x400, 0x401], "keyboard events swallowed, others kept", str(r.app_events()))

        # A -> pad A
        r.down("A"); r.settle()
        check(r.li_take() == ["multi ctrl=0 mask=1 flags=1000 lt=0 rt=0 l=0,0 r=0,0"], "A down = pad A")
        r.btn("A", 2); r.btn("A", 2); r.settle()                              # auto-repeat
        check(r.li_take() == [], "auto-repeat ignored")
        r.up("A"); r.settle()
        check(r.li_take() == ["multi ctrl=0 mask=1 flags=0000 lt=0 rt=0 l=0,0 r=0,0"], "A up = released")

        # MENU and START are different buttons now
        r.down("START"); r.settle()
        check(flags(r.li_take()[-1]) == "0010", "START = pad Start")
        r.up("START"); r.settle(); r.li_take()
        r.down("MENU"); r.up("MENU"); r.settle(0.02)
        l = r.li_take()
        check(l and flags(l[0]) == "0400", "MENU tap = Guide pulse", str(l))
        r.settle(0.2)
        l = r.li_take()
        check(l and flags(l[-1]) == "0000", "Guide released again", str(l))
        r.settle(0.1)

        # MENU+X -> camera layer: X now tilts the right stick up
        r.down("MENU"); r.down("X"); r.up("X"); r.up("MENU"); r.settle()
        check(r.li_take() == [], "switching layers sends nothing")
        r.down("X"); r.settle()
        l = r.li_take()
        check(l == ["multi ctrl=0 mask=1 flags=0000 lt=0 rt=0 l=0,0 r=0,32767"], "X = right stick up", str(l))
        r.down("A"); r.settle()
        l = r.li_take()
        check(l and "r=23169,23169" in l[-1], "X+A = diagonal inside the circle", str(l))
        r.up("A"); r.up("X"); r.settle(); r.li_take()
        # and back
        r.down("MENU"); r.down("X"); r.up("X"); r.up("MENU"); r.settle(); r.li_take()
        r.down("X"); r.settle()
        check(flags(r.li_take()[-1]) == "4000", "X is a normal X again")
        r.up("X"); r.settle(); r.li_take()

        # MENU+UP -> D-pad becomes the left stick
        r.down("MENU"); r.down("UP"); r.up("UP"); r.up("MENU"); r.settle(); r.li_take()
        r.down("UP"); r.settle()
        check(r.li_take() == ["multi ctrl=0 mask=1 flags=0000 lt=0 rt=0 l=0,32767 r=0,0"], "UP = left stick up")
        r.up("UP"); r.settle(); r.li_take()

        # MENU+R1 -> mouse mode replaces the movement stick (same group)
        r.down("MENU"); r.down("R1"); r.up("R1"); r.up("MENU"); r.settle(); r.li_take()
        r.down("DOWN"); time.sleep(0.2); r.up("DOWN"); r.settle()
        l = r.li_take()
        dy = sum(int(m.group(1)) for x in l for m in [re.match(r"move 0 (-?\d+)$", x)] if m)
        check(55 <= dy <= 125, "D-pad down moved the cursor about 100 px", "dy=%d %s" % (dy, l[:6]))
        check(not any(x.startswith("multi") for x in l), "no pad output while moving the cursor")
        r.down("L2"); r.settle()
        check(r.li_take() == ["mbtn action=7 button=1"], "LT = left click")
        r.up("L2"); r.settle()
        check(r.li_take() == ["mbtn action=8 button=1"], "release")
        r.down("R2"); r.up("R2"); r.settle()
        check(r.li_take() == ["mbtn action=7 button=3", "mbtn action=8 button=3"], "RT = right click")
        r.down("R1"); r.settle(0.05)
        check(r.li_take() == ["scroll 1"], "RB = scroll up")
        r.up("R1")
        r.down("L1"); r.settle(0.05)
        check(r.li_take() == ["scroll -1"], "LB = scroll down")
        r.up("L1"); r.settle(0.4); r.li_take()

        # the quit chord reaches the application as SDL_QUIT
        r.down("MENU"); r.down("SELECT")
        wait_for(lambda: r.p.poll() is not None, 3, "app exit")
        check(r.p.returncode == 0 and "quit" in r.app_out(), "MENU+SELECT quits the app", r.app_out())
    finally:
        r.close()


def test_keyboard_only():
    print("active: keyboard profile (no gamepad)")
    r = Run(KEYBOARD)
    try:
        wait_for(lambda: "active, profile: Keys" in r.shim_log(), 2, "shim active")
        check("gamepad: no" in r.shim_log(), "no controller announced")
        r.settle(0.1)
        check(r.li() == [], "no virtual controller is created", str(r.li()))
        r.down("A"); r.settle()
        check(r.li_take() == ["key code=8020 action=3 mods=0"], "A = SPACE down")
        r.up("A"); r.settle()
        check(r.li_take() == ["key code=8020 action=4 mods=0"], "A = SPACE up")
        r.down("B"); r.settle()
        l = r.li_take()
        check(l == ["key code=80a2 action=3 mods=2", "key code=80a0 action=3 mods=3", "key code=801b action=3 mods=3"],
              "B = Ctrl+Shift+Esc", str(l))
        r.up("B"); r.settle(); r.li_take()
        r.sdl(0x300); r.settle(0.1)
        check(r.app_events() == [], "SDL key event still swallowed", str(r.app_events()))
    finally:
        r.close()


def test_error_loop():
    print("robustness: a wait that keeps failing is handed back to the app")
    r = Run(CONTROLLER, env={"FAKE_SDL_ERRORS": "1"})
    try:
        wait_for(lambda: r.p.poll() is not None, 5, "app to leave its loop")
        check("wait returned 0" in r.app_out(), "app's loop ended like it would without the shim", r.app_out())
        check("keeps failing" in r.shim_log(), "logged", r.shim_log())
    finally:
        r.close()


if __name__ == "__main__":
    test_no_preload()
    test_passthrough("no config file", None, "no config")
    test_passthrough("enabled 0", "mlayers 1\nenabled 0\nprofile \"P\"\n layer \"B\"\n", "disabled")
    test_passthrough("broken config", "mlayers 1\nbanana\n", "line 2")
    test_passthrough("button device missing", CONTROLLER, "cannot open the button device", enabled_evdev=False)
    test_controller()
    test_keyboard_only()
    test_error_loop()
    print("test_e2e                     %d checks, %d failed" % (checks, fails))
    sys.exit(1 if fails else 0)
