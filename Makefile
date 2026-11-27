VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet install clean

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/sync-skills .

test: vet
	go test -race -count=1 ./...

vet:
	test -z "$$(gofmt -l .)"
	go vet ./...

install:
	go install -trimpath -ldflags '$(LDFLAGS)' .

clean:
	rm -rf bin
