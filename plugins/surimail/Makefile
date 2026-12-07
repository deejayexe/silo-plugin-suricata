VERSION ?= $(shell python3 -c 'import json; print(json.load(open("manifest.json"))["version"])')
BIN := dist/surimail
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build build-arm64 test clean

build:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)-linux-amd64 .

build-arm64:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)-linux-arm64 .

test:
	go vet ./...
	go test ./...

clean:
	rm -rf dist
