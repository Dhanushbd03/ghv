BINARY := ghv
LDFLAGS := -s -w

.PHONY: build install test bench clean

build:
	go build -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/ghv

install:
	go install -ldflags="$(LDFLAGS)" ./cmd/ghv

test:
	go test -race ./...

bench:
	go test -bench=. -benchmem ./internal/diff/...

clean:
	rm -f $(BINARY)
