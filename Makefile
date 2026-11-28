APP      := labborrow
BIN      := bin/$(APP)
GO       ?= go
BUILDOS  ?= linux
BUILDARCH?= amd64

.PHONY: all build run test fmt vet clean

all: build

build:
	@mkdir -p bin
	CGO_ENABLED=1 GOOS=$(BUILDOS) GOARCH=$(BUILDARCH) $(GO) build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/server

run: build
	./$(BIN)

test:
	CGO_ENABLED=1 $(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	CGO_ENABLED=1 $(GO) vet ./...

clean:
	rm -rf bin
