# SPDX-License-Identifier: GPL-3.0-or-later
CC      ?= cc
CFLAGS  ?= -O2 -g
WARN    := -std=c11 -Wall -Wextra -Wshadow -Wpointer-arith -Wconversion -Wno-sign-conversion
SHIM    := shim/ml_engine.c shim/ml_config.c shim/ml_keys.c
BUILD   := build

SHIM_ALL := $(SHIM) shim/ml_shim.c
SHIM_FLAGS := -O2 -fPIC -fvisibility=hidden -ffreestanding -fno-stack-protector -fno-unwind-tables \
              -fno-asynchronous-unwind-tables -shared -nostdlib

.PHONY: all test e2e arm launch ui-test ui-arm install-binaries release screenshots clean
all: test e2e launch ui-test

$(BUILD):
	mkdir -p $(BUILD)

$(BUILD)/test_engine: tests/test_engine.c $(SHIM) shim/*.h tests/harness.h | $(BUILD)
	$(CC) $(CFLAGS) $(WARN) -Werror -o $@ tests/test_engine.c $(SHIM)

$(BUILD)/test_config: tests/test_config.c $(SHIM) shim/*.h tests/harness.h | $(BUILD)
	$(CC) $(CFLAGS) $(WARN) -Werror -o $@ tests/test_config.c $(SHIM)

$(BUILD)/cfgdump: tests/cfgdump.c $(SHIM) shim/*.h | $(BUILD)
	$(CC) $(CFLAGS) $(WARN) -Werror -o $@ tests/cfgdump.c $(SHIM)

test: $(BUILD)/test_engine $(BUILD)/test_config
	$(BUILD)/test_engine
	$(BUILD)/test_config

# ---- the preload shim, built natively and run against fake SDL / moonlight --
E2E := $(BUILD)/e2e
$(E2E): | $(BUILD)
	mkdir -p $@

$(E2E)/libmlayers.so: $(SHIM_ALL) shim/*.h | $(E2E)
	$(CC) $(SHIM_FLAGS) $(WARN) -Werror -o $@ $(SHIM_ALL)

$(E2E)/libfakesdl.so: tests/e2e/fake_sdl.c | $(E2E)
	$(CC) -O1 -fPIC -shared -Wall -Werror -o $@ $<

$(E2E)/libfakeli.so: tests/e2e/fake_li.c | $(E2E)
	$(CC) -O1 -fPIC -shared -Wall -Werror -o $@ $<

$(E2E)/fake_moonlight: tests/e2e/fake_moonlight.c $(E2E)/libfakesdl.so $(E2E)/libfakeli.so
	$(CC) -O1 -Wall -Werror -o $@ $< -L$(E2E) -Wl,--no-as-needed -lfakesdl -lfakeli -Wl,-rpath,'$$ORIGIN'

e2e: $(E2E)/libmlayers.so $(E2E)/fake_moonlight
	python3 -I tests/e2e/run_e2e.py $(E2E)

# ---- the Miyoo (ARMv7 hard-float) build; needs clang + lld, nothing else ----
ARM_CC    ?= clang
ARM_FLAGS := --target=armv7-linux-gnueabihf -mcpu=cortex-a7 -mfloat-abi=hard -mfpu=vfpv4 \
             -marm -fuse-ld=lld -Wl,--hash-style=both -Wl,-soname,libmlayers.so -Wl,--build-id=none
arm: $(BUILD)/arm/libmlayers.so
$(BUILD)/arm/libmlayers.so: $(SHIM_ALL) shim/*.h
	mkdir -p $(BUILD)/arm
	$(ARM_CC) $(ARM_FLAGS) $(SHIM_FLAGS) $(WARN) -Werror -o $@ $(SHIM_ALL)

# ---- the launcher patch ------------------------------------------------------
launch:
	sh tests/launch/test_launch.sh

# ---- the on-device menus, bin/moonlight-ui (Go, standard library only) ------
GO      ?= go
export GOTOOLCHAIN ?= local

# The menus' tests compare their layers.cfg parser with the C one, so cfgdump
# has to exist, and its absence is an error here.
ui-test: $(BUILD)/cfgdump
	cd ui && MLAYERS_REQUIRE_CFGDUMP=1 $(GO) vet ./... && MLAYERS_REQUIRE_CFGDUMP=1 $(GO) test ./...

ui-arm: $(BUILD)/arm/moonlight-ui
$(BUILD)/arm/moonlight-ui: ui/*.go ui/go.mod
	mkdir -p $(BUILD)/arm
	cd ui && CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 $(GO) build -trimpath -buildvcs=false -ldflags "-s -w" -o ../$@ .

# the pictures in docs/img, taken from the real screens with a pretend PC
screenshots:
	sh tools/screenshots.sh

# ---- the ARM builds go into the app (and are committed, like the app's other binaries) ----
REPO := ..
install-binaries: $(BUILD)/arm/libmlayers.so $(BUILD)/arm/moonlight-ui
	python3 -I tools/package.py check $^
	cp $(BUILD)/arm/libmlayers.so $(REPO)/moonlight/lib/libmlayers.so
	cp $(BUILD)/arm/moonlight-ui $(REPO)/moonlight/bin/moonlight-ui

# the zip to attach to a GitHub release: unzip it and copy App/ onto the SD card
VERSION := $(shell cat VERSION)
release:
	python3 -I tools/package.py release --version $(VERSION) --out $(BUILD)

clean:
	rm -rf $(BUILD)
