BINARY := bin/hcl-utils
PACKAGE := ./cmd/hcl-utils

.PHONY: build test vet fmt install clean

build:
	go build -o $(BINARY) $(PACKAGE)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

install:
	go install $(PACKAGE)

clean:
	rm -rf bin
