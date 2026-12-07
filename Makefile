.PHONY: build test vet clean
build:
	mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=$${GOARCH:-amd64} go build -trimpath -ldflags="-s -w" -o bin/forgebox ./cmd/forgebox
test:
	go test ./...
vet:
	go vet ./...
clean:
	rm -rf bin
