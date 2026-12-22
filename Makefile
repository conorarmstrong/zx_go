# zx_go — Make targets for common build/test/lint workflows.
#
# `make build` produces a clean `bin/zx_go` binary without the
# `ld: warning: ignoring duplicate libraries: '-lobjc'` cosmetic
# warning that Apple's newer linker emits when transitive
# dependencies (fyne + systray) each declare `#cgo LDFLAGS: -lobjc`.
# The duplicate libraries are silently merged by the linker; the
# warning is harmless. `-Wl,-no_warn_duplicate_libraries` opts
# out of it on darwin only. Linux / Windows builds skip the flag.
#
# Bare `go build ./cmd/zx_go` still works — these targets are a
# convenience, not a requirement.

GO       ?= go
BIN_DIR  ?= bin
BINARY   := $(BIN_DIR)/zx_go

# Stamp the build date into the binary (shown in the startup banner,
# Help → About, and --version). A bare `go build` without this still
# works — pkg/version falls back to the embedded VCS commit date.
VERSION_PKG := github.com/conorarmstrong/zx_go/pkg/version
# RFC 3339 UTC timestamp (space-free, so the linker's -X accepts it;
# pkg/version formats it as "YYYY-MM-DD HH:MM:SS UTC" for display).
BUILD_DATE  ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS     := -X $(VERSION_PKG).BuildDate=$(BUILD_DATE)

UNAME_S  := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
# macOS: silence the duplicate-libobjc linker warning fyne+systray emit.
LDFLAGS += -extldflags=-Wl,-no_warn_duplicate_libraries
endif

.PHONY: build test race vet lint clean run all web web-serve

all: build

build: $(BIN_DIR)
	$(GO) build -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/zx_go

$(BIN_DIR):
	mkdir -p $(BIN_DIR)

# With the Next ROMs and an SD card installed, cmd/zx_go boots NextZXOS dozens
# of times and runs past go test's 10-minute default timeout.
test:
	$(GO) test -timeout 40m ./...

# The race detector costs roughly 10x, which puts a bare
# `go test -race ./...` past go test's 10-minute DEFAULT per-package
# timeout: it aborts mid-package and reports a timeout instead of a
# result, which is how the emulator loop's concurrency went unchecked.
# Two things fix that. The explicit timeout covers cmd/zx_go, ~20 minutes
# under -race once the ROM-backed boot tests are unskipped. And -short
# drops the Cringle Z80 exerciser (TestZexdoc / TestZexall, the only two
# tests in the tree that honour -short): billions of instructions through
# a single goroutine, so the race detector learns nothing from it while
# costing over an hour. It keeps its own CI job at full speed.
race:
	$(GO) test -race -short -timeout 40m ./...

vet:
	$(GO) vet ./...

lint:
	golangci-lint run

run: build
	$(BINARY)

# Browser (WebAssembly) build: see docs/web.md. Output is a static site in
# bin/web that any file server can host; nothing is uploaded anywhere. The
# wasm build has no cgo linker, so it takes only the version stamp.
WEB_DIR  ?= $(BIN_DIR)/web
WEB_PORT ?= 8080

web:
	mkdir -p $(WEB_DIR)
	GOOS=js GOARCH=wasm $(GO) build -ldflags="-X $(VERSION_PKG).BuildDate=$(BUILD_DATE)" -o $(WEB_DIR)/zx_go.wasm ./cmd/zx_go_web
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" $(WEB_DIR)/wasm_exec.js
	cp cmd/zx_go_web/index.html $(WEB_DIR)/index.html

web-serve: web
	@echo "serving $(WEB_DIR) on http://localhost:$(WEB_PORT)/"
	python3 -m http.server $(WEB_PORT) --bind 127.0.0.1 --directory $(WEB_DIR)

clean:
	rm -rf $(BIN_DIR)

# Mobile builds (docs/mobile.md). They use the fyne CLI
# (go install fyne.io/tools/cmd/fyne@latest) and write to bin/mobile/.
# fyne package builds in the source directory, so each target moves its
# output out of cmd/zx_go afterwards.
FYNE             ?= $(shell $(GO) env GOPATH)/bin/fyne
ANDROID_NDK_HOME ?= /opt/homebrew/share/android-ndk
MOBILE_DIR       := $(BIN_DIR)/mobile
MOBILE_ID        := com.conorarmstrong.zxgo
MOBILE_VERSION   ?= $(patsubst v%,%,$(shell sed -n 's/^const Version = "\(.*\)"/\1/p' pkg/version/version.go))
MOBILE_BUILD     ?= 1
MOBILE_FLAGS      = --app-id $(MOBILE_ID) --name zx_go --icon Icon.png \
                    --app-version $(MOBILE_VERSION) --app-build $(MOBILE_BUILD)
# Signed iOS device build: an Apple Development certificate in the keychain
# and the name of a manually managed provisioning profile for $(MOBILE_ID).
IOS_CERT         ?=
IOS_PROFILE      ?=

.PHONY: mobile-android mobile-ios-sim mobile-ios mobile-preview

$(MOBILE_DIR):
	mkdir -p $(MOBILE_DIR)

mobile-android: $(MOBILE_DIR)
	cd cmd/zx_go && ANDROID_NDK_HOME=$(ANDROID_NDK_HOME) $(FYNE) package --os android/arm64 $(MOBILE_FLAGS)
	mv cmd/zx_go/zx_go.apk $(MOBILE_DIR)/

mobile-ios-sim: $(MOBILE_DIR)
	cd cmd/zx_go && $(FYNE) package --os iossimulator $(MOBILE_FLAGS)
	rm -rf $(MOBILE_DIR)/zx-go-simulator.app
	mv cmd/zx_go/zx-go.app $(MOBILE_DIR)/zx-go-simulator.app

mobile-ios: $(MOBILE_DIR)
	cd cmd/zx_go && $(FYNE) package --os ios $(MOBILE_FLAGS) \
		--certificate "$(IOS_CERT)" --profile "$(IOS_PROFILE)"
	rm -rf $(MOBILE_DIR)/zx-go.app
	mv cmd/zx_go/zx-go.app $(MOBILE_DIR)/

# The touch front end in a desktop window, through Fyne's mobile driver.
mobile-preview:
	$(GO) run -tags mobile ./cmd/zx_go
