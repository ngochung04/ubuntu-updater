GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
VERSION ?= $(shell v=$$(git describe --tags --abbrev=0 2>/dev/null); v=$${v#v}; [ -n "$$v" ] && echo "$$v" || echo 0.1.0)
BIN := bin/ubuntu-updater
INSTALL_BIN := $(HOME)/.local/bin/ubuntu-updater
DESKTOP_DST := $(HOME)/.local/share/applications/ubuntu-updater.desktop
SCRIPTS_SRC := internal/sources/defaults
SCRIPTS_DST := $(HOME)/.config/ubuntu-updater/scripts

.PHONY: build build-raw test install install-scripts clean

build-raw:
	@mkdir -p bin
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags="-s -w -X main.appVersion=$(VERSION)" -o $(BIN) .

build: build-raw
	@if command -v upx >/dev/null 2>&1; then \
	  upx --best --lzma -q $(BIN); \
	else \
	  echo "Lưu ý: chưa cài upx, giữ bản chưa nén ($(BIN))."; \
	fi

test:
	bash -n $(SCRIPTS_SRC)/*.sh
	$(GO) test ./internal/... -v

install: build
	./$(BIN) --install

install-scripts:
	@mkdir -p $(SCRIPTS_DST)
	@for f in $(SCRIPTS_SRC)/*.sh; do \
	  install -m 0755 "$$f" "$(SCRIPTS_DST)/$$(basename "$$f")"; \
	done
	@echo "Đã đồng bộ script mặc định vào $(SCRIPTS_DST)"

clean:
	rm -rf bin
