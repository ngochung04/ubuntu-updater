GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
BIN := bin/ubuntu-updater
INSTALL_BIN := $(HOME)/.local/bin/ubuntu-updater
DESKTOP_DST := $(HOME)/.local/share/applications/ubuntu-updater.desktop

.PHONY: build test install clean

build:
	@mkdir -p bin
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags="-s -w" -o $(BIN) .

test:
	$(GO) test ./internal/... -v

install: build
	@mkdir -p $(HOME)/.local/bin $(HOME)/.local/share/applications
	install -m 0755 $(BIN) $(INSTALL_BIN)
	sed "s|@EXEC@|$(INSTALL_BIN)|g" build/ubuntu-updater.desktop > $(DESKTOP_DST)
	@echo "Đã cài đặt: $(INSTALL_BIN)"
	@echo "Shortcut menu: $(DESKTOP_DST)"

clean:
	rm -rf bin
