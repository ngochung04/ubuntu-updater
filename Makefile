GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
BIN := bin/ubuntu-updater
INSTALL_BIN := $(HOME)/.local/bin/ubuntu-updater
DESKTOP_DST := $(HOME)/.local/share/applications/ubuntu-updater.desktop
SCRIPTS_DST := $(HOME)/.config/ubuntu-updater/scripts

.PHONY: build test install install-scripts clean

build:
	@mkdir -p bin
	CGO_ENABLED=1 $(GO) build -trimpath -ldflags="-s -w" -o $(BIN) .

test:
	bash -n scripts/*.sh
	$(GO) test ./internal/... -v

install: build
	@mkdir -p $(HOME)/.local/bin $(HOME)/.local/share/applications $(SCRIPTS_DST)
	install -m 0755 $(BIN) $(INSTALL_BIN)
	sed "s|@EXEC@|$(INSTALL_BIN)|g" build/ubuntu-updater.desktop > $(DESKTOP_DST)
	@for f in scripts/*.sh; do \
	  base=$$(basename "$$f"); \
	  if [ ! -e "$(SCRIPTS_DST)/$$base" ]; then \
	    install -m 0755 "$$f" "$(SCRIPTS_DST)/$$base"; \
	  fi; \
	done
	@echo "Đã cài đặt: $(INSTALL_BIN)"
	@echo "Shortcut menu: $(DESKTOP_DST)"
	@echo "Thư mục script: $(SCRIPTS_DST)"

install-scripts:
	@mkdir -p $(SCRIPTS_DST)
	@for f in scripts/*.sh; do \
	  install -m 0755 "$$f" "$(SCRIPTS_DST)/$$(basename "$$f")"; \
	done
	@echo "Đã đồng bộ script mặc định vào $(SCRIPTS_DST)"

clean:
	rm -rf bin
