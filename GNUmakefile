default: build

build:
	go build ./...

test:
	go test ./... -v

testacc:
	TF_ACC=1 go test ./... -v -timeout 120m

fmt:
	go fmt ./...
	gofmt -w .

vet:
	go vet ./...

lint:
	golangci-lint run ./...

tidy:
	go mod tidy

generate:
	go generate ./...

.PHONY: build test testacc fmt vet lint tidy generate
