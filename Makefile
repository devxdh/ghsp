BINARY := ghsp
DIST_DIR := dist
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -s -w

PLATFORMS := \
	linux/amd64 \
	linux/arm64 \
	darwin/amd64 \
	darwin/arm64 \
	windows/amd64 \
	windows/arm64

.PHONY: all build build-all test test-unit vet install uninstall clean

all: vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

build-all:
	@rm -rf $(DIST_DIR)
	@mkdir -p $(DIST_DIR)
	@for plat in $(PLATFORMS); do \
		os=$${plat%/*}; \
		arch=$${plat#*/}; \
		ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		out="$(DIST_DIR)/$(BINARY)-$${os}-$${arch}$${ext}"; \
		echo "Building $$out..."; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o "$$out" . || exit 1; \
	done
	@cd $(DIST_DIR) && sha256sum * > checksums.txt

vet:
	go vet ./...

test:
	go test -v ./...

test-unit:
	go test -v -short ./...

install: build
	@mkdir -p $(HOME)/.local/bin
	@cp $(BINARY) $(HOME)/.local/bin/$(BINARY)
	@chmod +x $(HOME)/.local/bin/$(BINARY)
	@mkdir -p $(HOME)/.local/share/bash-completion/completions $(HOME)/.config/fish/completions $(HOME)/.local/share/zsh/site-functions
	@$(HOME)/.local/bin/$(BINARY) completion bash > $(HOME)/.local/share/bash-completion/completions/$(BINARY) || true
	@$(HOME)/.local/bin/$(BINARY) completion fish > $(HOME)/.config/fish/completions/$(BINARY).fish || true
	@$(HOME)/.local/bin/$(BINARY) completion zsh > $(HOME)/.local/share/zsh/site-functions/_$(BINARY) || true
	@echo "Installed $(BINARY) and shell completions to $(HOME)/.local"

uninstall:
	@rm -f $(HOME)/.local/bin/$(BINARY) /usr/local/bin/$(BINARY) \
		$(HOME)/.local/share/bash-completion/completions/$(BINARY) \
		$(HOME)/.config/fish/completions/$(BINARY).fish \
		$(HOME)/.local/share/zsh/site-functions/_$(BINARY)
	@echo "Removed $(BINARY) and shell completions"

clean:
	rm -rf $(BINARY) $(DIST_DIR)
