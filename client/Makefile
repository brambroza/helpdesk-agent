VERSION ?= 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: deps test build windows mac-arm mac-intel

deps:
	go mod tidy

test:
	go vet ./...
	go test ./...

build: windows mac-arm mac-intel

windows:
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/helpdesk-agent.exe ./cmd/agent

mac-arm:
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/helpdesk-agent-darwin-arm64 ./cmd/agent

mac-intel:
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/helpdesk-agent-darwin-amd64 ./cmd/agent
