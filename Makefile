BINARY  := govpn
PKG     := ./cmd/govpn
BUILD_FLAGS := -trimpath -ldflags="-s -w"

.PHONY: build build-linux build-darwin test vet run-server run-client clean

# Native build for the host platform.
build:
	CGO_ENABLED=0 go build $(BUILD_FLAGS) -o bin/$(BINARY) $(PKG)

# Explicit cross-builds.
build-linux:
	GOOS=linux  CGO_ENABLED=0 go build $(BUILD_FLAGS) -o bin/$(BINARY)-linux  $(PKG)

build-darwin:
	GOOS=darwin CGO_ENABLED=0 go build $(BUILD_FLAGS) -o bin/$(BINARY)-darwin $(PKG)

test:
	go test -race ./...

vet:
	go vet ./...

# Quick local-loopback runs. macOS users: drop --tun, the kernel assigns utunN.
run-server: build
	sudo ./bin/$(BINARY) server --listen :51820 --subnet 10.8.0.0/24

run-client: build
	sudo ./bin/$(BINARY) client --server 127.0.0.1:51820

clean:
	rm -rf bin/
