# Moonlight Miyoo Edition

## Version
Moonlight for the Miyoo Mini Plus is currently at v0.7.

- [Download Latest Version](https://github.com/XK9274/moonlight-app-miyoo/releases)
- [Changelog](https://github.com/XK9274/moonlight-app-miyoo/blob/main/README.md#changelog)
- [FAQ](https://github.com/XK9274/moonlight-app-miyoo/tree/main#frequently-asked-questions-faq)
- [Credits](https://github.com/XK9274/moonlight-app-miyoo#credits)

---

## Overview

This project is in its early stages and has bugs. This is not restricted to Nvidia, you can use AMD etc with Sunshine.

- Discord Contact: @XK user: \_xk\_

---

## Requirements

- Packaged for Onion (Porting to other UIs is welcome)
- Simple terminal (st) from Onion's package manager
- Latest RC of Onion
- Recent firmware

---

## On-screen menus

The Moonlight app now opens on a menu of its own instead of the terminal screens: pair with your PC, pick
what to stream, change the video settings and set up the button layers, all with the Miyoo's buttons
(D-pad and **A** to choose, **B** to go back, Left/Right to change a value).

| | |
|---|---|
| ![Main menu](layers/docs/img/menu.png) | ![Pairing](layers/docs/img/pairing.png) |
| ![App list](layers/docs/img/apps.png) | ![Video settings](layers/docs/img/video.png) |

- **Start streaming** starts the app shown next to it. The first time, the cursor starts on the next thing to do
  (the PC address, then pairing).
- **PC address** is typed on an on-screen keyboard (**Y** types a dot). **Pair with this PC** shows a PIN in large
  digits; type it on the PC's Sunshine or Apollo web page (`https://localhost:47990`, PIN tab). **B** cancels.
  **Unpair** forgets the pairing.
- **Choose another app** asks the PC for its list of apps and remembers your choice.
- **Video**: resolution, frame rate, bitrate, codec, local network or internet, and whether quitting also closes
  the game on the PC. Changes are written to `config/moonlight.conf` straight away and apply the next time you
  stream. "Back to the recommended settings" restores 640x480, 60 fps, 5 Mbps.
- **Button layers** is the layer editor described below.
- After a stream ends you are back in the Miyoo's menu, as with the stock app.

> **Status:** the first person to try the menus on a Miyoo Mini Plus reports that they work ("it worked"). That
> report has no per-feature details. Beyond it, every screen, pairing, the app list and the settings were tested
> on a PC against a stand-in for the `moonlight` program, and the launcher script against stand-in commands.
> Reports of what does and does not work are welcome (the checklist in
> [layers/docs/CHECKLIST.md](layers/docs/CHECKLIST.md) lists what to try). If the menus cannot start, the old
> terminal menus run instead, so you can always still stream. To use the old menus on purpose, create an empty
> file `config/classic_ui` in the app folder. If something is wrong, `config/mlui.log` has the menus' error output.

- **Upside-down menus:** put `0` in a file called `config/ui_rotate` (default `180`).

---

## Button layers: gamepad, mouse and custom keys

The stock app sends the Miyoo's buttons to the PC as keyboard keys only. With **button layers** a
shortcut such as **MENU + X** changes what the buttons do, in the style of Steam Input, and the whole
layout is set up in the **Button layers** page of the app's menu:

- the face buttons can drive the camera (right) stick,
- the D-pad can drive the movement (left) stick,
- **MENU + R1** turns the D-pad into a mouse (R2 right click, L2 left click, R1 scroll up, L1 scroll down),
- every button on every layer can be a gamepad button, a stick direction, a mouse action, a keyboard key
  (with Ctrl/Shift/Alt/Win) or a switch to another layer.

> **Status:** the first person to try the layers on a real Miyoo Mini Plus (streaming Cyberpunk 2077 at
> 640x480) reports that they work, and reliably. That was the first release (0.1.0), which edited the layers
> in a separate app; the layers themselves have not changed since. The checklist in
> [layers/docs/CHECKLIST.md](layers/docs/CHECKLIST.md) is still worth going through, and reports are welcome.
> If the library cannot load, or `layers.cfg` has an error, the app falls back to the stock keyboard
> buttons, so the stock behaviour should never be lost.

![Button layers page](layers/docs/img/layers.png)

### Using it

1. Install the app (see below). Open the normal **Moonlight** app, pair and pick an app as usual. The layers are
   loaded into Moonlight while it streams.
2. To change the layout, open **Button layers** in the app's menu (not while streaming). It edits
   `moonlight/config/layers.cfg`; changes apply the next time you start a stream. **Start** saves.

### The layers you start with ("Controller layers" profile)

| Press | Result |
|---|---|
| nothing | A, B, X, Y, D-pad, L1/R1 (LB/RB), L2/R2 (LT/RT), Start, Select (Back) are the matching gamepad buttons |
| tap **MENU** | Guide button |
| **MENU + X** | toggle **Camera**: X = right stick up, B = down, A = right, Y = left |
| **MENU + D-pad Up** | toggle **Move**: the D-pad becomes the left stick |
| **MENU + R1** | toggle **Mouse**: D-pad moves the cursor, L2 = left click, R2 = right click, R1 = scroll up, L1 = scroll down |
| **MENU + L1** | back to the base layer |
| **MENU + SELECT** | quit Moonlight (same chord as before; cannot be rebound) |

A second profile, **Classic keyboard**, reproduces the stock key mapping. It was reconstructed from the
SDL library in this repository rather than from a running device, so check it against the stock app.

### Things to know

- **The PC needs a virtual gamepad** for the controller layers: on a Windows host that is the virtual-gamepad
  driver (ViGEmBus) that Sunshine and Apollo use. Keyboard and mouse actions need nothing special.
- **Back to stock:** delete `moonlight/lib/libmlayers.so`, or put `enabled 0` in `moonlight/config/layers.cfg`,
  or switch "Use layers" off on the Button layers page.
- **Log:** `moonlight/config/mlayers.log` says what the library did (and why, if it stood aside).
- The file format is in [layers/docs/CONFIG.md](layers/docs/CONFIG.md). How it works, what was and was not
  tested, and how to build it are in [layers/README.md](layers/README.md).

---

## Keybinds
![DefKbind](https://github.com/XK9274/moonlight-app-miyoo/assets/47260768/d631b786-f833-41da-bbe3-758e16fa6c2f)

**Note**: without button layers, Moonlight on the Miyoo only passes keyboard commands to the host. These are the stock keys; with [button layers](#button-layers-gamepad-mouse-and-custom-keys) switched on (the default after installing them) the buttons act as a gamepad and a mouse instead, and the "Classic keyboard" profile brings these keys back.

- **Additional Keybinds**
  - Switch screen: `Select + L1`, `Select + L2`, `Select + R1`, `Select + R2`
  - Exit: `Select + Menu`
  - Send escape: `Select + Y`

---

## Installation for Sunshine

1. **Install Sunshine (or Apollo) on your PC.** [Download Sunshine](https://github.com/LizardByte/Sunshine/releases)
2. **Browse to `https://localhost:47990/`**: create a local account and log in. You will need its **PIN** page in step 6.
3. **Copy the `moonlight` folder** to `/mnt/SDCARD/App/moonlight` on your Miyoo Mini Plus. It is the only folder
   needed; the button layers and the on-screen menus are part of it. (Updating a working install? Copy everything
   *except* `config/moonlight.conf` and `config/layers.cfg`, which hold your own settings, or back them up first.)
4. **Relaunch MainUI on your Miyoo or reboot.**
5. **Launch the Moonlight app** and choose **PC address**: type your PC's IP address.
6. **Pair with this PC**: the Miyoo shows a PIN. Type it on the Sunshine web page (PIN tab) and send.
7. **Start streaming.** The first app is "Desktop"; **Choose another app** lists the PC's apps. Sometimes an
   app fails to launch on both Moonlight and Nvidia GameStream.

<details>
<summary>The old terminal menus (used if the on-screen menus cannot start, or if <code>config/classic_ui</code> exists)</summary>

5. **Launch the Moonlight app**: Type in your PC's IP address.  
   ![script_012](https://github.com/XK9274/moonlight-app-miyoo/assets/47260768/8ec94d40-d454-4535-b660-6e68d37ff1ec)
6. **Input the PIN**: The MMP will provide a pin; you need to input this on the Sunshine dashboard.  
   ![script_014](https://github.com/XK9274/moonlight-app-miyoo/assets/47260768/ce398e2b-32a7-4a43-aeab-dea95700dbce)
7. **Confirmation Page**: On the MMP, you'll see a page asking if this was a success.  
   ![script_015](https://github.com/XK9274/moonlight-app-miyoo/assets/47260768/fdc37de4-16fa-4dca-affb-423e4652eab4)
8. **Success Screen**: You'll now see a success message.   
   ![script_016](https://github.com/XK9274/moonlight-app-miyoo/assets/47260768/ed13c223-c89d-40bc-9646-4a1491a2f4d0)
9. **App Screen**: When "yes" is selected, you'll now see the app screen.  
   ![script_017](https://github.com/XK9274/moonlight-app-miyoo/assets/47260768/f8ebbafa-a19b-49ef-94f6-b990418b514c)
10. **Connect to an App**: Select an app and it should connect.

</details>

---

## To Do

- Custom keybinds (see button layers above)
- Add keybind for sending an escape
- Mouse swap
- "Gamepad" support instead of keyboard input (see button layers above)
- Go back to the on-screen menus after a stream instead of leaving to the Miyoo's menu
- Tidy up all the drastic logic
- Correctly close Moonlight
- Proper wrapper development

---

## Credits

- Steward for SDL2
  - [GitHub Repository](https://github.com/steward-fu/sdl/tree/sdl-2.0.20_ssd202d_miyoo-mini_drastic)
  - [Moonlight Repository](https://github.com/XK9274/sdl2-moonlight-miyoo/tree/sdl-2.0.20_ssd202d_miyoo-mini_moonlight)
  
- [Moonlight Upstream GitHub Repository](https://github.com/moonlight-stream/moonlight-embedded)

- On-screen menus and button layers (`layers/`): [MiniDeck](https://github.com/zakijss/MiniDeck) was the reference for the Miyoo Mini Plus button codes and framebuffer layout. The menus' font is Pixel Operator (CC0).

- Licence: the on-screen menus, the button layers and the changes to `moonlight/script/launch.sh` are GPL-3.0-or-later
  (see [layers/LICENSE](layers/LICENSE)). The rest of this repository is the original Moonlight app port, which
  comes with its own terms.

---

## Frequently Asked Questions (FAQ)

### Is there a build script for Moonlight?
- Not yet, but soon.

### It's laggy. What can I do?
- Don't stream at 4k/2k resolutions. Remove any higher resolutions from Sunshine under the General tab.

### The display is letterboxed on the MMP display when using Sunshine. How do I fix this?
- Set your desktop resolution to a 4:3 aspect ratio, such as 1400x1050 or 1280x960. If you're launching directly into a game, set the game's aspect ratio to 4:3 as well.

### Moonlight crashes after quitting a running stream and then reconnecting with Sunshine.
- The stream takes time to fully terminate. Give it a few seconds before trying to reconnect.

### The app has stopped or is not working. What should I do?
- Use the menu option to "Unpair" and then restart the app.

### There are audio pops when opening the app. Is this normal?
- Yes, this is a known issue with the MMP in general, it's totally "normal" with how the HW is configured.

### Input continues to be passed to the host even after exiting Moonlight. Why is this?
- This is a known issue, and i'm looking into it.

### My UI locks up sometimes when Moonlight doesn’t start (Black screen). What's the cause?
- This happens when rapidsplash fails to exit. I plan to update the source code to handle signals better. To clear it, open the gameswitcher or use the Search function with the Menu or Y key.

### There's a black screen when starting the app. How can I resolve this?
- This is caused by Shellect, which builds the shell menus. A change to this component is planned. To temporarily fix it, scroll down on your D-pad several times, press A, and then open the gameswitcher/search menu. Close this and reopen Moonlight.

---

## Changelog
### Unreleased: on-screen menus and button layers
  - Added `bin/moonlight-ui`: on-screen menus for pairing (with the PIN shown on screen), choosing the app,
    video settings and the button layers. `launch.sh` runs it first and falls back to the old terminal menus
    if it cannot start or `config/classic_ui` exists. Reported working on a Miyoo Mini Plus
  - Added `libmlayers.so` (loaded into Moonlight by `launch.sh`): gamepad, stick, mouse and key bindings on
    switchable layers. Reported working on a Miyoo Mini Plus
  - `launch.sh` loads the library when `lib/libmlayers.so` exists; otherwise unchanged
  - The separate "Moonlight Controls" app of the 0.1.0 preview is gone: its editor is the **Button layers** page of the menu

### V0.8
  - New terminal w/ font by eggs
  - Better displays
  - Some error checking
  - Footer messages for help knowing which keys to press

### V0.7
  - Fixed black screen issue
  - Fixed input spam at end of session
  - Added new key shortcut: Select + Menu to exit
  - Handles SIGINT/SIGTERM sent from term to cleanup mi_gfx/mi_sys
  - Remove pressmenu2Kill from launch.sh

### V0.6
  - Fixed app list loop (Thank you for checking, [vitty85](https://github.com/Vitty85)

### V0.5
- Added ability to swap screens with `Select + Bumpers`

### V0.4
- Added pair check
- Changes in `launch.sh` and `pair.sh`
- Added `util.sh`
- Added exit menu item

### V0.3
- Added selection menu for the app to launch
- Added Gamestream support (Nvidia Geforce)
- Added `Unpair` menu selection to start screen

### V0.2
- [Download Older Version](https://drive.google.com/file/d/1bVOTvM2zHQSZ4IN4r1TF5NskHOQlbD4g/view?usp=sharing)
  - Fixed Controls: L2 now works, control scheme changed
  - Changed how moonlight is launched in `launch.sh`
  - Added an animated splash to the launching stage (after pairing)  
    **Note**: Source of gif unknown, if it’s yours, I can remove it or credit you

### V0.1
- Initial build (buggy and unreleased)
  - Added functional Moonlight and wrapper `launch.sh`/`pair.sh`

---
