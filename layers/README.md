# layers/: the on-screen menus and the button layers

Source, tests and documentation for the on-screen menus and the button layers described in the
[top-level README](../README.md). Both go into the one app, `../moonlight`: the preload library is
`moonlight/lib/libmlayers.so` and the menus are `moonlight/bin/moonlight-ui`. Both binaries are committed, like
the rest of the app's binaries; this folder is what they are built from.

| Folder | What it is |
|---|---|
| `shim/` | the preload library (freestanding C): config parser, layer engine, key table, and the `SDL_WaitEvent` interposer |
| `ui/` | the on-screen menus (Go, standard library only; font is Pixel Operator, CC0): main menu, pairing, app list, video settings and the layer editor. Also the code that reads and writes `moonlight.conf` and runs `bin/moonlight` for `list`, `pair` and `unpair` |
| `tests/` | engine and parser unit tests, a corpus of 67 valid and invalid configs, an end-to-end test with a stand-in Moonlight, and tests of the launcher script |
| `docs/` | [CONFIG.md](docs/CONFIG.md) (file format), [CHECKLIST.md](docs/CHECKLIST.md) (first run on a real device) and `img/` (pictures of the screens, made by `make screenshots`) |
| `patches/` | `launch.sh.patch`: the change to the app's `launch.sh`, for anyone whose copy differs |
| `tools/` | `package.py`: ELF check for the ARM builds and the release zip; `screenshots.sh`: the pictures in `docs/img` |

## How it works

Moonlight reads the Miyoo's buttons through a modified SDL that turns them into keyboard events.
`libmlayers.so` is loaded ahead of everything else (`LD_PRELOAD`, set in `moonlight/script/launch.sh`) and
replaces one function, `SDL_WaitEvent`, which is where Moonlight's main loop waits. It reads the buttons itself
from `/dev/input/event0`, discards the keyboard events the SDL would have produced, runs the layer engine, and
sends the result to the PC with Moonlight's own `LiSend...` functions. If anything it needs is missing (config,
those functions, the button device) it steps aside and the stock behaviour remains. It does not touch the
pairing and app-list screens, because `LD_PRELOAD` is only set for the `moonlight stream` command.

The library is not compiled into `bin/moonlight` because that binary's source (the Miyoo SDL fork) is not in
this repository. The engine is plain C with no dependencies, so it can be linked into Moonlight directly if the
source is available.

## How the menus work

`moonlight/script/launch.sh` runs `bin/moonlight-ui -dir <app folder>` before anything else. The menus draw
straight onto the framebuffer and read the buttons from `/dev/input/event0`. They never link to Moonlight; they
run the `moonlight` program the way the old terminal scripts did (same working folder, library path and
`LD_PRELOAD`):

- `moonlight list <ip>` for the app list (the lines `N. Name`),
- `moonlight pair <ip>` for pairing: it prints the PIN, which the menus show in large digits, and exits when the
  PC accepts it,
- `moonlight unpair <ip>`.

Their settings are `config/moonlight.conf` (rewritten in place: comments, the order of the lines and the
`address` first line are kept, and the first save keeps the original as `moonlight.conf.bak`) and
`config/pairdone`, the same marker file the old scripts used. "Start streaming" writes `stream` to
`/tmp/mlui_cmd` and exits; `launch.sh` then runs its usual `start_moonlight`. If the menus exit with an error,
or `config/classic_ui` exists, the old terminal flow runs instead; nothing in it was removed.

## Building

Needs a C compiler, `clang` with `ld.lld` (for the ARM build), and Go (built with 1.24; `go.mod` says 1.22).
No network access is needed. From this folder:

```sh
make                      # unit tests, end-to-end tests, launcher tests, menu tests
make arm ui-arm           # build/arm/libmlayers.so and build/arm/moonlight-ui (32-bit ARM, hard-float)
make install-binaries     # check them and copy them into ../moonlight/lib and ../moonlight/bin
make release              # build/moonlight-app-miyoo-<version>.zip, for a GitHub release
make screenshots          # docs/img/*.png, from the real screens and a pretend PC
```

To look at the menus on a PC without a Miyoo: `cd ui && go run . -dir <a copy of ../moonlight> -fake -png /tmp/out
-keys down,down,a` writes a picture after every button press (`-fake` swaps in a pretend PC with three apps).

If you change `ui/templates.go`, regenerate the shipped default with
`cd ui && go run . -print-defaults > ../../moonlight/config/layers.cfg` (a test fails if they differ).

## What is and is not tested

**On a real Miyoo Mini Plus** (reported by the first tester): the preload library and the layer editor in
release 0.1.0, streaming Cyberpunk 2077 at 640x480 ("it worked, and reliably"); and the on-screen menus of
release 0.2.0 ("it worked"). I have no per-feature details beyond that, so the checklist is still worth going
through.

**On a PC only** (x86-64, plus a 32-bit x86 run of the menus' tests, and the race detector):
- the engine and parser (114 and 563 checks, and a mutation check in which every one of 18 deliberate bugs was
  caught); the preload library inside a stand-in Moonlight with stand-in SDL and Moonlight-protocol libraries
  (48 end-to-end checks);
- the menus: every screen, the pairing flow (PIN, success, wrong PIN, PC busy, no answer, cancel), the app list,
  unpairing, the video settings and the `moonlight.conf` they write, returning from the layer editor to the
  main menu, and the layer file format against the C parser on 300 random configurations;
- the code that runs `moonlight` (arguments, working folder, environment, timeouts, cancelling) against a shell
  script that pretends to be it, printing what the real program's source and strings say it prints;
- the launcher script against stand-in commands: stream on request, nothing on exit, a stale command file, a
  failing, missing or non-executable menu program, `config/classic_ui`, and the rotation file (with deliberate
  breakage of the script to check the tests notice).

**Not reported in detail, because it needs the device:** which parts of the menus were exercised (a first
pairing, cancelling one, the app list, each video setting); what the real `moonlight pair` prints on a real PC
(only its source was read: the PIN line is flushed, so reading it through a pipe works); Sunshine's and Apollo's
behaviour when a pairing is cancelled; and the state the screen is left in between the menus closing and
Moonlight starting. No ARM binary has been *run* here; the ARM builds were inspected (32-bit ARM, hard-float,
no dependencies that the device would lack).

Also untested on the device, from the layers work: the match of the "Classic keyboard" profile to the stock keys
(reconstructed from the SDL binary), and how the SDL library's own mouse-emulation mode interacts with the Mouse
layer.

`ci/layers.yml` is a GitHub Actions workflow that runs the tests and the ARM builds; copy it to
`.github/workflows/layers.yml` to use it. It has not been run yet.

## Licence

GPL-3.0-or-later, see [LICENSE](LICENSE) in this folder. It covers everything in `layers/`, the binaries built from
it (`moonlight/bin/moonlight-ui`, `moonlight/lib/libmlayers.so`) and the changes to `moonlight/script/launch.sh`.
The rest of the repository is the original Moonlight port, which comes with its own terms.
