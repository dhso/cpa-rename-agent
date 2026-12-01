PLUGIN := cpa-rename-agent
# Empty keeps the default compiled into main.version; releases pass the tag without the leading v.
VERSION ?=
PYTHON ?= python3

ifeq ($(OS),Windows_NT)
EXT := dll
else ifeq ($(shell uname -s),Darwin)
EXT := dylib
else
EXT := so
endif

.PHONY: build test check smoke clean

build:
	go build -buildmode=c-shared $(if $(VERSION),-ldflags "-X main.version=$(VERSION)") -o bin/$(PLUGIN).$(EXT) .
	rm -f bin/$(PLUGIN).h

test:
	go test ./...

check:
	go vet ./...
	go test ./...

smoke: build
	$(PYTHON) testdata/native_abi_smoke.py bin/$(PLUGIN).$(EXT)

clean:
	rm -rf bin
