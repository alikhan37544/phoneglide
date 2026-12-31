.PHONY: build test test-race vet run clean fmt

BIN := bin/phoneglide

build:
	mkdir -p bin
	go build -o $(BIN) ./cmd/phoneglide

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
