.PHONY: test vet build run container-build

APP_NAME := nexuswork-plugin-dingtalk

vet:
	go vet ./...

test:
	go test -race -count=1 -v ./...

build:
	go build -trimpath -o bin/$(APP_NAME) ./cmd/dingtalk-plugin

run:
	PORT?=8080 PUBLIC_BASE_URL?=http://127.0.0.1:8080 go run ./cmd/dingtalk-plugin

container-build:
	podman build -t $(APP_NAME):latest .
