.PHONY: all build run test fmt clean

APP_NAME = lisp-pic

all: build

# Build the executable
build:
	go build -o $(APP_NAME) main.go

# Run the REPL
run:
	go run main.go

# Run all tests
test:
	go test ./...

# Format all go files
fmt:
	go fmt ./...

# Clean built binaries
clean:
	rm -f $(APP_NAME)
