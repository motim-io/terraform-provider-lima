BINARY := terraform-provider-lima
VERSION := 0.1.0
HOSTNAME := motim
ADDRESS := registry.opentofu.org/$(HOSTNAME)/lima
TARGET := $(shell go env GOOS)_$(shell go env GOARCH)
INSTALL_DIR := $(HOME)/.local/share/opentofu/plugins/$(ADDRESS)/$(VERSION)/$(TARGET)

.PHONY: build
build:
	go build -ldflags "-X main.version=$(VERSION)" -o bin/$(BINARY) .

.PHONY: lint
lint:
	@out=$$(gofmt -l $$(git ls-files '*.go')); \
	if [ -n "$$out" ]; then \
		echo "gofmt: unformatted files (run make fix):"; \
		echo "$$out"; \
		exit 1; \
	fi
	golangci-lint run ./...

.PHONY: fix
fix:
	go mod tidy
	gofmt -w .
	golangci-lint run ./... --fix

.PHONY: update
update:
	go get -u ./...
	mise upgrade

.PHONY: test_unit
test_unit: clean_coverage
	TF_TEST_TARGET=unit go test -race -coverprofile .coverage.out ./internal/... -v

.PHONY: test_acc
test_acc: clean_coverage clean_lima
	TF_TEST_TARGET=acc go test -race -coverprofile .coverage.out ./internal/... -v -failfast -timeout 10m

.PHONY: test
test: clean_coverage clean_lima
	go test -race -coverprofile .coverage.out ./internal/... -v -failfast -timeout 10m

.PHONY: coverage_view
coverage_view:
	go tool cover -html=.coverage.out

.PHONY: install
install: build
	mkdir -p $(INSTALL_DIR)
	cp bin/$(BINARY) $(INSTALL_DIR)/$(BINARY)

.PHONY: uninstall
uninstall: clean
	rm $(INSTALL_DIR)/$(BINARY)

.PHONY: clean_lima
clean_lima:
	limactl list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl delete -f {}
	limactl disk list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl disk delete -f {}
	limactl network list --json | jq -r '.name | select(startswith("tf-lima-"))' | xargs -I {} limactl network delete -f {}

.PHONY: clean_bin
clean_bin: 
	rm -rf bin

.PHONY: clean_coverage
clean_coverage:
	rm -rf *.out 
	rm -fr coverage_* 
	rm -fr coverage.*
	rm -fr .*.out

.PHONY: clean_misc
clean_misc:
	rm -fr *.test

.PHONY: clean_cache
clean_cache:
	go clean -testcache

.PHONY: clean
clean: clean_bin clean_lima clean_coverage clean_cache clean_misc

.PHONY: inspect_instance
inspect_instance:
	limactl list | grep -E 'tf-lima-|NAME' || true

.PHONY: inspect_disk
inspect_disk:
	limactl disk list | grep -E 'tf-lima-|NAME'|| true

.PHONY: inspect_network
inspect_network:
	limactl network list | grep -E 'tf-lima-|NAME' || true

.PHONY: inspect
inspect: inspect_instance inspect_disk inspect_network
