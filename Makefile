BIN          := bin
GOFLAGS      :=
LDFLAGS      := -s -w
MOUNT_TAG    := cmount

# WinFsp dev headers (vendored; only headers needed — the DLL is
# loaded at runtime). Override WINFSP_DIR to use a system install.
WINFSP_DIR   ?= $(CURDIR)/third_party/winfsp

ifeq ($(OS),Windows_NT)
export CGO_ENABLED := 1
export CGO_CFLAGS  := -DFUSE_USE_VERSION=28 -I$(WINFSP_DIR)/inc/fuse
endif

.PHONY: all build build-plain test vet clean

all: build

build: $(BIN)/rdd $(BIN)/rdd-daemon

$(BIN)/rdd:
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN)/rdd ./cmd/rdd

$(BIN)/rdd-daemon:
	go build $(GOFLAGS) -tags $(MOUNT_TAG) -ldflags "$(LDFLAGS)" -o $(BIN)/rdd-daemon ./cmd/rdd-daemon

# build without CGO/mount support (stub backend, useful for tooling)
build-plain:
	go build -o $(BIN)/rdd-daemon-nomount ./cmd/rdd-daemon

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf $(BIN) dist
