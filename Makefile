.PHONY: build vet test test-race lint check tidy

build:
	go build ./...

vet:
	go vet ./...

test:
	go test ./...

test-race:
	go test -race ./...

lint:
	golangci-lint run

tidy:
	go mod tidy

check: vet lint test-race
