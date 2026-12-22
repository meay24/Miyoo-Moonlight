# layers.cfg

`App/moonlight/config/layers.cfg` is a plain text file. The **Button layers** page writes it; you can also edit it
on a PC. One statement per line, `#` starts a comment, names go in "double quotes". Words are not case
sensitive except inside quotes (and layer and profile names are matched without regard to case).
A line has at most 12 words, each under 40 characters. Names are cut to 23 characters.

If anything in the file is wrong, the whole file is ignored and Moonlight behaves as it did before;
the reason (`line 17: unknown button 'LB'`) is written to `App/moonlight/config/mlayers.log` and shown
by the Button layers page.

```
mlayers 1                      # must be the first statement
enabled 1                      # 0 = stock buttons, same as removing the library
active "Controller layers"     # which profile is used (no match: the first one)

profile "Controller layers"    # up to 6 profiles
  mouse_speed 500              # cursor speed in pixels/second at 100%, 20..3000   (default 500)
  mouse_accel 1                # 1 = start slow and speed up over half a second     (default 1)
  wheel_rate 8                 # scroll clicks/second while held, 1..30             (default 8)
  modifiers MENU               # buttons that can start a shortcut                  (default MENU)

  layer "Base"                 # the first layer of a profile is the base layer
    base                       # (required marker on the first layer, not allowed elsewhere)
    bind A pad A
    bind MENU+X layer toggle "Camera"

  layer "Camera"               # up to 10 layers per profile
    group face                 # optional exclusive group (not on the base layer)
    bind X stick R up
```

## Buttons

`UP DOWN LEFT RIGHT A B X Y L1 R1 L2 R2 SELECT START MENU` are the Miyoo's buttons.
(Power and volume are not available; the system handles them.)

`bind <button> <action>` sets what a button does on that layer.
`bind <modifier>+<button> <action>` sets a shortcut. The modifier must be listed in the profile's
`modifiers`, and a shortcut can be defined at most once per layer (20 per layer).
**MENU+SELECT is reserved**: it always quits Moonlight and cannot be bound.

## Actions

| Action | Meaning |
|---|---|
| `none` | the button does nothing on this layer (it stops the fall-through, see below) |
| `pad <name>` | a gamepad button: `A B X Y LB RB BACK START GUIDE LS RS UP DOWN LEFT RIGHT`, or `LT` / `RT` (the trigger pressed fully) |
| `stick L\|R up\|down\|left\|right [percent]` | push the left or right stick; the strength is 1..100 (default 100). Several bindings on the same stick add up, and diagonals are limited to a circle |
| `mouse move up\|down\|left\|right [percent]` | move the cursor at that share of `mouse_speed` (default 100) |
| `mouse click left\|right\|middle\|x1\|x2` | a mouse button, held while the button is held |
| `mouse wheel up\|down` | one scroll click on press; held, it repeats after 300 ms at `wheel_rate` |
| `key [C-][S-][A-][W-]<key>` | a keyboard key, held while the button is held, with optional Ctrl, Shift, Alt, Windows (`C-S-A-F1`) |
| `layer toggle "Name"` | switch that layer on if it is off, off if it is on |
| `layer hold "Name"` | on while the button is held |
| `layer on "Name"` / `layer off "Name"` | switch it on / off |
| `layer only "Name"` | switch it on and every other overlay off |
| `layer reset` | every overlay off, back to the base layer |

A button that is not bound on any active layer does nothing; with no config it does what the stock
app did.

### Keys

`A`-`Z`, `0`-`9`, `F1`-`F12`, `UP DOWN LEFT RIGHT`, `ENTER ESC SPACE TAB BKSP DEL INS HOME END PGUP PGDN`,
`LSHIFT RSHIFT LCTRL RCTRL LALT RALT LWIN RWIN CAPS`,
`MINUS EQUALS LBRACKET RBRACKET BACKSLASH SEMICOLON QUOTE COMMA PERIOD SLASH GRAVE`,
`KP0`-`KP9 KPPLUS KPMINUS KPMUL KPDIV KPDOT`, `PRTSC PAUSE`: 106 in all. They are sent as
Windows virtual-key codes, which is what Sunshine/GameStream expects (`tests/keys.golden` lists the codes).

## How layers combine

* The **base layer** is always on. Other layers (overlays) are switched on and off by bindings.
* A layer only lists what it changes. A button that the top layer does not mention falls through to
  the layer under it, and so on down to the base. `none` is a binding like any other: it stops the
  fall-through.
* With several overlays on, the most recently switched on is looked at first.
* **Groups**: switching on a layer switches off the other layers of the same group. The base layer
  is never in a group, and layers without a group are independent.
* A button's action is decided when it is pressed and the same action is released when it is
  released, even if layers changed in between. Nothing gets stuck on the PC.

## Modifiers and shortcuts

A modifier button (MENU by default) does not act when pressed. While it is held, a button with a
shortcut (`bind MENU+X ...`) runs that, and any other button works as usual. When the modifier is
released:

* if something was pressed while it was held, nothing more happens;
* if not, its own plain binding runs as a short (80 ms) tap. In the controller profile this is
  what makes tapping MENU press Guide.

So a modifier cannot be used as a held button; that is the price of using it for shortcuts. A shortcut
is looked for on all active layers, newest first, so a layer can give MENU+X a different meaning.
In "Classic keyboard" the modifier is SELECT instead, and MENU is an ordinary button.

## The controller

If the active profile has any `pad` or `stick` binding, the library announces an Xbox-style controller
to the PC when streaming starts and reports a neutral pad, so that the host creates it. A profile that
only uses keys and the mouse creates no controller. The host needs a virtual-gamepad driver for this
(on Windows, ViGEmBus, which Sunshine and Apollo use).

## Environment variables (for testing)

`launch.sh` sets `MLAYERS_CONFIG` itself. The rest are only for testing and troubleshooting.

| Variable | Meaning |
|---|---|
| `MLAYERS_CONFIG` | the config file (default `/mnt/SDCARD/App/moonlight/config/layers.cfg`) |
| `MLAYERS_EVDEV` | the button device to read (default `/dev/input/event0`) |
| `MLAYERS_LOG` | where to write the log (`launch.sh` sets `config/mlayers.log`; without it, `/tmp/mlayers.log`; restarted each run, capped at 64 KB) |
| `MLAYERS_DEBUG` | set to `1` for a line per button event in the log |
