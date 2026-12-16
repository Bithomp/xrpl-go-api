.DEFAULT_GOAL := test

.PHONY:fmt vet test race update lint vuln
fmt:
		go fmt ./...

vet: fmt
		go vet ./...
		
lint: vet
		golangci-lint run --fix

test: vet
		go test ./... -cover

race: vet
		go test -race ./...

update:
	go get -u ./...
	go get -u all
	go mod tidy

vuln: vet
	govulncheck ./...
