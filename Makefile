.PHONY: build test test-race vet run clean fmt dist desktop desktop-release check-version

BIN := bin/phoneglide
VERSION ?= 1.2.0
CGO_ENABLED ?= 0

build:
	mkdir -p bin
	CGO_ENABLED=$(CGO_ENABLED) go build -trimpath -o $(BIN) ./cmd/phoneglide

desktop:
	cd desktop && cargo build --locked

desktop-release:
	cd desktop && cargo build --release --locked

dist:
	mkdir -p dist
	CGO_ENABLED=$(CGO_ENABLED) GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/phoneglide-linux-amd64 ./cmd/phoneglide
	CGO_ENABLED=$(CGO_ENABLED) GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/phoneglide-linux-arm64 ./cmd/phoneglide
	CGO_ENABLED=$(CGO_ENABLED) GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/phoneglide-windows-amd64.exe ./cmd/phoneglide
	CGO_ENABLED=$(CGO_ENABLED) GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/phoneglide-darwin-amd64 ./cmd/phoneglide
	CGO_ENABLED=$(CGO_ENABLED) GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/phoneglide-darwin-arm64 ./cmd/phoneglide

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

check-version:
	bash packaging/check-version.sh "$(VERSION)"

clean:
	rm -rf bin dist
