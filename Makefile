.PHONY: build test test-race vet run clean fmt dist desktop desktop-release

BIN := bin/phoneglide
VERSION ?= 1.1.1

build:
	mkdir -p bin
	go build -o $(BIN) ./cmd/phoneglide

desktop:
	cd desktop && cargo build

desktop-release:
	cd desktop && cargo build --release

dist:
	mkdir -p dist
	GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o dist/phoneglide-linux-amd64 ./cmd/phoneglide
	GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" -o dist/phoneglide-linux-arm64 ./cmd/phoneglide
	GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o dist/phoneglide-windows-amd64.exe ./cmd/phoneglide
	GOOS=darwin GOARCH=amd64 go build -ldflags "-s -w" -o dist/phoneglide-darwin-amd64 ./cmd/phoneglide
	GOOS=darwin GOARCH=arm64 go build -ldflags "-s -w" -o dist/phoneglide-darwin-arm64 ./cmd/phoneglide

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w $$(find cmd internal -name '*.go')

run: build
	./$(BIN) serve --open

clean:
	rm -rf bin dist
