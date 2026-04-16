BINARY := analyzer-mcp
TAG ?= latest
IMG ?= quay.io/konveyor/analyzer-mcp:$(TAG)

build:
	mkdir -p build
	go build -o build/$(BINARY) ./cmd/analyzer-mcp/

test:
	go test -v ./...

lint:
	golangci-lint run ./...

clean:
	rm -rf build/

image-build:
	podman build -f Dockerfile . -t $(IMG)

.PHONY: build test lint clean image-build
