# Moonlight Miyoo Edition

Updated with a UI and a layering system to make it far more usable.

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


> If the menus cannot start, the old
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

> **Status:** it works and reliably. reports are welcome.
> If the library cannot load, or `layers.cfg` has an error, the app falls back to the stock keyboard
> buttons, so the stock behaviour should never be lost.

| | |
|---|---|
| ![Button layers page](layers/docs/img/layers.png) | ![Button layers edit page](layers/docs/img/layersEdit.png) |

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
- The file format is in [layers/docs/CONFIG.md](layers/docs/CONFIG.md).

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


## Credits

- Steward for SDL2
  - [GitHub Repository](https://github.com/steward-fu/sdl/tree/sdl-2.0.20_ssd202d_miyoo-mini_drastic)
  - [Moonlight Repository](https://github.com/XK9274/sdl2-moonlight-miyoo/tree/sdl-2.0.20_ssd202d_miyoo-mini_moonlight)
  
- [Moonlight Upstream GitHub Repository](https://github.com/moonlight-stream/moonlight-embedded)

- On-screen menus and button layers (`layers/`): [MiniDeck](https://github.com/zakijss/MiniDeck) was the reference for the Miyoo Mini Plus button codes and framebuffer layout. The menus' font is Pixel Operator (CC0).

- Licence: the on-screen menus, the button layers and the changes to `moonlight/script/launch.sh` are GPL-3.0-or-later
  (see [layers/LICENSE](layers/LICENSE)). The rest of this repository is the original Moonlight app port, which
  comes with its own terms.

- [The original awesome MM+ port by Vitty85](https://github.com/Vitty85/moonlight-app-miyoo)
---


