# First run on a real Miyoo: a checklist

What has run on a Miyoo: the button layers (sections 2 to 4), reported working reliably by the first person to
try them (release 0.1.0, Cyberpunk 2077 at 640x480), and the on-screen menus (section 1, new in 0.2.0), reported
as working. Neither report has per-feature details, so this list is for checking the parts you care about.
Every step says what you should see and what to tell me (or write in an issue) if you do not.

The menus' error output goes to **`App/moonlight/config/mlui.log`**, and the preload library writes what it did
to **`App/moonlight/config/mlayers.log`** (read them on a PC; each is replaced on every run).

## 1. The on-screen menus

Open the **Moonlight** app from the Apps list.

| Check | Expect | If not |
|---|---|---|
| The picture appears | the menu "Moonlight" with Start streaming, Choose another app, PC address, ... | the old terminal menus appear instead: the menus could not start; send `config/mlui.log`. A black screen or a return to MainUI at once: same |
| The picture is the right way up | readable text | upside down: put `0` in a file called `config/ui_rotate` in the app folder |
| D-pad moves the highlight, A selects, B goes back | yes | note which buttons do nothing |
| **PC address**: type your PC's IP address (digits row, **Y** types a dot), **Start** to finish | the address shows in the menu; `config/moonlight.conf` has `address = ...` as its first line | send `config/moonlight.conf` |
| **Pair with this PC** | a large PIN appears within a few seconds; after you type it on the Sunshine or Apollo page the screen closes and the row says "paired" | a message says why it failed (wrong PIN, PC busy, no answer). If the PIN never appears, or a message you do not understand: send `config/mlui.log` and say what Moonlight prints when you run `moonlight pair <ip>` in a terminal |
| **Choose another app** | a spinner, then your PC's apps; choosing one marks it "IN USE" | the error is shown; send it. Check the PC is on and you are paired |
| **Video**: change the resolution, leave and reopen | the value is kept; `config/moonlight.conf` shows the new `width` and `height` lines, with its comments intact | send the file |
| **Start streaming** | the screen says "Starting ...", then Moonlight takes over and streams the chosen app | note what happens; a stream that fails to start leaves you in the Miyoo's menu |
| After the stream (MENU + SELECT) the Miyoo's menu comes back with a normal picture | yes | a black or garbled screen: say which |
| **Button layers**: open it, press **B** | back at the main menu, not out of the app | note what happened |
| Create `config/classic_ui` and open the app again | the old terminal menus, as before | tell me |

### The button layers page

| Check | Expect | If not |
|---|---|---|
| **Test the buttons**: press each of the 15 buttons | each one is named, and a Linux key code is shown | a button with a different name or none: that is a scan-code difference; send a photo of the screen. These are the codes the menus expect: Up 103, Down 108, Left 105, Right 106, A 57, B 29, X 42, Y 56, L1 18, R1 20, L2 15, R2 14, Select 97, Start 28, Menu 1 |
| Change something, **Start**, then look at `config/layers.cfg` on a PC | the file changed, and `layers.cfg.bak` holds the old one | send the file |
| Change something, press **B**, choose "Leave without saving" | back at the main menu; opening the page again shows the saved layout | tell me |

## 2. The library loads, and gets out of the way

1. Start **Moonlight** normally and stream a desktop.
2. Leave with MENU + SELECT. (This is the new quit shortcut, so it is also a test.)
3. Read `config/mlayers.log` on a PC. You should see:

   ```
   active, profile: Controller layers
   config: /mnt/SDCARD/App/moonlight/config/layers.cfg
   gamepad: yes
   ```

Anything else tells you why it stood aside:

| Log line | Meaning |
|---|---|
| (no log file at all) | the library was not loaded: check that `lib/libmlayers.so` exists and that `script/launch.sh` is the patched one |
| `SDL_WaitEvent not found` | Moonlight on your device is not the build this was written for; send the log |
| `a required SDL / moonlight-common function is missing` | same |
| `cannot open the button device` | `/dev/input/event0` is not readable; send the log |
| `config error ...` | the line number and reason are in the log |

If Moonlight behaves like the stock app (the original keyboard buttons) the library is out of the way
and nothing is lost: that is the intended failure mode.

## 3. Buttons reach the PC

Use a PC with the gamepad driver installed, and stream the desktop or a game.

1. Open a controller tester on the PC (a gamepad tester web page in a browser, or Windows'
   "Set up USB game controllers").
2. Press A, B, X, Y, the D-pad, L1/R1, L2/R2, Start, Select. Expect the matching gamepad buttons and
   triggers. Nothing should also type letters on the PC.
3. Tap MENU: expect the Guide button.

| Problem | Likely cause |
|---|---|
| Nothing at all, but the log says `gamepad: yes` | the PC has no virtual-gamepad driver (ViGEmBus), or Sunshine/Apollo's gamepad setting is off |
| The right buttons, but also keyboard letters | the stock keyboard events were not swallowed: send the log |
| Some buttons wrong | send a photo of the Test screen (Button layers page) and the layer view |

## 4. Layers

1. MENU + X, then X, B, A, Y: the right stick moves up, down, right, left in the tester. MENU + X again: back to
   normal.
2. MENU + D-pad Up, then the D-pad: the left stick. MENU + L1: everything back to normal.
3. MENU + R1, then the D-pad moves the cursor (and speeds up as you hold it), L2 left click, R2 right click, R1
   scroll up, L1 scroll down. MENU + L1 to leave.
4. Switch on Move, then Mouse: Move should switch off (same group). Camera can stay on.
5. Hold a face button, switch a layer, release: nothing stays pressed.
6. MENU + SELECT: Moonlight closes and the Miyoo menu comes back with a normal picture.

## 5. The keyboard profile

Open **Button layers**, choose "Classic keyboard" in the profile list, **Start** to save, and stream again: arrows, A = Space,
B = Backspace, X, Y, L1 = E, R1 = T, L2 = Q, R2 = P, Select = M, Start = Enter should type on the PC.
Compare it with how the stock app behaves on the same device and tell me any difference; that profile was
reconstructed from the SDL library in the repository, not from a running device.

The SDL library in the app has a mouse-emulation mode of its own. I have not found out how it is switched
on, and the library here does not touch it. If the cursor moves twice as much as it should in the Mouse
layer, that mode is on; tell me how you got into it.
