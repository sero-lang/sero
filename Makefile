OUT ?= sero

.PHONY: build run test test-sero fmt vet check release-snapshot clean

build:
	go build -trimpath -o $(OUT) .

run:
	go run main.go

test:
	go test ./...

test-sero:
	go run main.go test

fmt:
	go fmt ./...

vet:
	go vet ./...

check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	go vet ./...
	go test ./...
	go run main.go test

release-snapshot:
	goreleaser release --snapshot --clean

clean:
	rm -f $(OUT)
