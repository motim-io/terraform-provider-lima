BINARY := terraform-provider-lima
VERSION := 0.1.0
HOSTNAME := motim
ADDRESS := registry.opentofu.org/$(HOSTNAME)/lima
TARGET := $(shell go env GOOS)_$(shell go env GOARCH)
INSTALL_DIR := $(HOME)/.local/share/opentofu/plugins/$(ADDRESS)/$(VERSION)/$(TARGET)

.PHONY: build lint test_unit test cover_view install uninstall clean_lima clean_bin clean inspect_vm inspect_disk inspect_network inspect sweep clean_coverage clean_cache

build:
	go build -ldflags "-X main.version=$(VERSION)" -o bin/$(BINARY) .

lint:
	gofmt -d .
	golangci-lint run ./...

fix:
	go mod tidy
	gofmt -w .
	golangci-lint run ./... --fix

test_unit: clean_coverage
	TF_TEST_TARGET=unit go test -race -coverprofile .coverage.out ./internal/... -v

test_acc: clean_coverage clean_lima
	TF_TEST_TARGET=acc go test -race -coverprofile .coverage.out ./internal/... -v -failfast -timeout 10m

test: clean_coverage clean_lima
	go test -race -coverprofile .coverage.out ./internal/... -v -failfast -timeout 10m

cover_view:
	go tool cover -html=.coverage.out

install: build
	mkdir -p $(INSTALL_DIR)
	cp bin/$(BINARY) $(INSTALL_DIR)/$(BINARY)

uninstall: clean
	rm $(INSTALL_DIR)/$(BINARY)

clean_lima:
	limactl list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl delete -f {}
	limactl disk list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl disk delete -f {}
	limactl network list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl network delete -f {}

clean_bin: 
	rm -rf bin

clean_coverage:
	rm -rf *.out 
	rm -fr coverage_* 
	rm -fr coverage.*
	rm -fr .*.out

clean_cache:
	go clean -testcache

clean: clean_bin clean_lima clean_coverage clean_cache

sweep:
	go run ./cmd/sweep

inspect_vm:
	limactl list | grep -E 'tf-lima-|NAME' || true

inspect_disk:
	limactl disk list | grep -E 'tf-lima-|NAME'|| true

inspect_network:
	limactl network list | grep -E 'tf-lima-|NAME' || true

inspect: inspect_vm inspect_disk inspect_network
