.PHONY: build install test vet tidy

BINARY=saferouter

build:
	go build -o $(BINARY) .

install:
	mkdir -p ~/.local/bin
	go build -o ~/.local/bin/$(BINARY) .

test:
	go test -v ./...

vet:
	go vet ./...

tidy:
	go mod tidy
