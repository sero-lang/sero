.PHONY: all build run test test-lm fmt vet check clean

APP_NAME = lisp-pic

all: build

# Build the executable
build:
	go build -o $(APP_NAME) main.go

# Run the REPL
run:
	go run main.go

# Run all Go tests
test:
	go test ./...

# Run self-hosted lm tests (*_test.x)
test-lm:
	go run main.go test

# Format all go files
fmt:
	go fmt ./...

# Vet all packages
vet:
	go vet ./...

# Run formatting, vet, and test checks
check:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "Unformatted files:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go test ./...

# Clean built binaries
clean:
	rm -f $(APP_NAME)
