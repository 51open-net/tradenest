.PHONY: build test run dev fmt generate web-install web-build web-dev

build:
	go build ./...

test:
	go test ./...

run:
	go run ./cmd serve --config configs/config.toml

dev:
	go tool gowatch

fmt:
	gofmt -w cmd internal pkg/gen

generate:
	mkdir -p pkg/gen
	protoc -I proto --go_out=pkg/gen --go_opt=paths=source_relative --connect-go_out=pkg/gen --connect-go_opt=paths=source_relative proto/auth/v1/auth.proto proto/trade/v1/trade.proto proto/market/v1/market.proto

web-install:
	npm --prefix web install

web-build:
	npm --prefix web run build

web-dev:
	npm --prefix web run dev
