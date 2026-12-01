.DEFAULT_GOAL := test

.PHONY:fmt vet test race update
fmt:
		go fmt ./...

vet: fmt
		go vet ./...
		
test: vet
		go test ./...

race: vet
		go test -race ./...

update:
	go get -u ./...
	go get -u all
	go mod tidy
