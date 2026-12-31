BIN      := bin
GOFLAGS  :=
LDFLAGS  := -s -w

.PHONY: all build test vet clean

all: build

build: $(BIN)/rdd $(BIN)/rdd-daemon

$(BIN)/rdd:
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN)/rdd ./cmd/rdd

$(BIN)/rdd-daemon:
	go build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN)/rdd-daemon ./cmd/rdd-daemon

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf $(BIN) dist
