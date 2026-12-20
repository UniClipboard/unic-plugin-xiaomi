.PHONY: schema test e2e verify build package clean

BINARY ?= unic-plugin-starter
PKG ?= ./cmd/$(BINARY)

schema:
	GOWORK=off go generate ./...

test:
	GOWORK=off go test -race ./...

e2e:
	GOWORK=off go test -race ./e2e/process/... -count=1 -v

verify:
	sh scripts/verify.sh

build:
	mkdir -p dist
	GOWORK=off go build -trimpath -buildvcs=false -o dist/$(BINARY) $(PKG)

package:
	sh scripts/package.sh .cache/package

clean:
	rm -rf dist .cache
