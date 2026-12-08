GO ?= go
APP_DIR := cmd/validex
CLI_DIR := cmd/validex-cli
BUILD_TOOL := ./cmd/validex-build
BUILD_ROOT := build
BUILD_DIR := $(BUILD_ROOT)/bin
MACOS_BIN_DIR := $(BUILD_DIR)/macos
WINDOWS_BIN_DIR := $(BUILD_DIR)/windows
LINUX_BIN_DIR := $(BUILD_DIR)/linux
TEST_ARTIFACT_DIR ?= $(abspath $(BUILD_ROOT)/test-artifacts)
GO_TEST_ARTIFACT_DIR := $(TEST_ARTIFACT_DIR)/go
E2E_TEST_ARTIFACT_DIR := $(TEST_ARTIFACT_DIR)/e2e
GOTESTSUM_VERSION ?= v1.12.3
GOTESTSUM := $(GO) run gotest.tools/gotestsum@$(GOTESTSUM_VERSION)
HOST_GOOS := $(shell $(GO) env GOOS)
HOST_GOARCH := $(shell $(GO) env GOARCH)
APP_HOST_GOOS := $(shell $(GO) env GOHOSTOS)
APP_ID := com.validex.Validex
THIRD_PARTY_NOTICES := THIRD_PARTY_NOTICES.md
LINUX_INSTALL_PREFIX ?= $(HOME)/.local

VERSION_FILE := internal/appidentity/VERSION
VERSION ?= $(strip $(shell cat $(VERSION_FILE)))
REVISION := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BASE_LDFLAGS := -s -w -X validex/internal/appidentity.Version=$(VERSION) -X validex/internal/appidentity.Revision=$(REVISION)
WINDOWS_GUI_LDFLAGS := $(BASE_LDFLAGS) -H=windowsgui

# Windows ortamindaki yerlesik OS=Windows_NT degiskenini yok say.
REQUESTED_OS := $(if $(filter Windows_NT,$(OS)),,$(OS))
TARGET_OS := $(if $(REQUESTED_OS),$(REQUESTED_OS),$(HOST_GOOS))
TARGET_ARCH := $(if $(ARCH),$(ARCH),$(if $(filter $(TARGET_OS),$(HOST_GOOS)),$(HOST_GOARCH),amd64))
WIN_ARCH := $(if $(ARCH),$(ARCH),amd64)
LINUX_ARCH := $(if $(ARCH),$(ARCH),amd64)

ifeq ($(HOST_GOOS),windows)
HOST_BIN_DIR := $(WINDOWS_BIN_DIR)
DESKTOP_BINARY := $(WINDOWS_BIN_DIR)/validex.exe
SERVER_BINARY := $(WINDOWS_BIN_DIR)/validex-server.exe
CLI_BINARY := $(WINDOWS_BIN_DIR)/validex-cli.exe
DESKTOP_LDFLAGS := $(WINDOWS_GUI_LDFLAGS)
else ifeq ($(HOST_GOOS),darwin)
HOST_BIN_DIR := $(MACOS_BIN_DIR)
DESKTOP_BINARY := $(MACOS_BIN_DIR)/validex
SERVER_BINARY := $(MACOS_BIN_DIR)/validex-server
CLI_BINARY := $(MACOS_BIN_DIR)/validex-cli
DESKTOP_LDFLAGS := $(BASE_LDFLAGS)
else
HOST_BIN_DIR := $(LINUX_BIN_DIR)
DESKTOP_BINARY := $(LINUX_BIN_DIR)/validex
SERVER_BINARY := $(LINUX_BIN_DIR)/validex-server
CLI_BINARY := $(LINUX_BIN_DIR)/validex-cli
DESKTOP_LDFLAGS := $(BASE_LDFLAGS)
endif

ifeq ($(TARGET_OS),windows)
TARGET_BIN_DIR := $(WINDOWS_BIN_DIR)
TARGET_SERVER_BINARY := $(WINDOWS_BIN_DIR)/validex-server-$(TARGET_OS)-$(TARGET_ARCH).exe
else ifeq ($(TARGET_OS),darwin)
TARGET_BIN_DIR := $(MACOS_BIN_DIR)
TARGET_SERVER_BINARY := $(MACOS_BIN_DIR)/validex-server-$(TARGET_OS)-$(TARGET_ARCH)
else
TARGET_BIN_DIR := $(LINUX_BIN_DIR)
TARGET_SERVER_BINARY := $(LINUX_BIN_DIR)/validex-server-$(TARGET_OS)-$(TARGET_ARCH)
endif

DMG_FILE := $(MACOS_BIN_DIR)/Validex-$(VERSION)-$(HOST_GOARCH).dmg
HOST ?= 127.0.0.1
PORT ?= 0
SERVER_STATE_FILE := $(BUILD_DIR)/validex-server.json
SERVER_LOG_FILE := $(BUILD_DIR)/validex-server.log

.PHONY: help version clean cache_del frontend frontend-dev dev build-server build-server-exe build-server-linux server server-stop server-status build build-cli build-cli-exe build-cli-linux build-desktop build-dmg build-exe build-windows windows check-macos build-macos macos build-linux linux release release-manifest linux_app windows_app macos_app portable portable-windows portable-server install-linux test test-report test-go-report test-e2e test-e2e-report test-race lint test-production ci prepare-test-artifacts

version:
	@echo "$(VERSION)"

help:
	@echo "Validex Makefile Komutlari (Saf Go + Wails v3 + esbuild)"
	@echo "--------------------------------------------------------"
	@echo "  make clean              Tum build dosyalari, test/cache artifaktlari ve gecici dosyalari siler"
	@echo "  make dev                Gelistirme modunda arayuzu derler ve uygulamayi acar"
	@echo "  make build              Isletim sistemini otomatik algilar ve masaustu paketini uretir:"
	@echo "                            • macOS   -> Validex.app + Validex-$(VERSION)-$(HOST_GOARCH).dmg"
	@echo "                            • Windows -> validex.exe"
	@echo "                            • Linux   -> validex"
	@echo "  make server             Arka planda bos porttan yerel HTTP sunucusu baslatir"
	@echo "  make server-status      Arka plandaki sunucunun durumunu ve URL'sini gosterir"
	@echo "  make server-stop        Arka plandaki Validex sunucusunu temizce durdurur"
	@echo "  make portable-server    Tikla-calistir portable sunucu paketi uretir (mevcut OS'u algilar)"
	@echo "                            • Hedef secmek icin: make portable-server OS=windows"
	@echo "                            •                    make portable-server OS=linux ARCH=amd64"
	@echo "                            •                    make portable-server OS=darwin ARCH=arm64"
	@echo "  make portable           Mevcut platform icin masaustu portable paketi uretir"
	@echo "  make build-cli          Bagimsiz validex-cli komut satiri aracini derler"
	@echo "  make build-dmg          macOS icin imzali Validex.app ve .dmg paketi uretir"
	@echo "  make build-exe          Windows icin validex.exe uretir (varsayilan ARCH=amd64)"
	@echo "  make build-windows      Windows icin tum ciktilari build/bin/windows altinda uretir (alias: make windows):"
	@echo "                            • validex.exe, validex-server.exe, validex-cli.exe"
	@echo "                            • Masaustu Portable (.zip) + Sunucu Portable (.zip)"
	@echo "                            • ARM64 icin: make build-windows ARCH=arm64"
	@echo "  make build-macos        macOS icin tum ciktilari build/bin/macos altinda uretir (alias: make macos):"
	@echo "                            • Validex.app, .dmg, validex, validex-server, validex-cli"
	@echo "                            • Masaustu Portable (.zip) + Sunucu Portable (.zip)"
	@echo "  make build-linux        Linux icin tum ciktilari build/bin/linux altinda uretir (alias: make linux):"
	@echo "                            • validex-server, validex-cli, Sunucu Portable (.tar.gz)"
	@echo "  make release            VERSION=3.x.y ile tum OS derlemelerini + build/bin/release.json uretir"
	@echo "  make release-manifest   build/bin altindaki mevcut derlemeler icin release.json uretir"
	@echo "  make test               Arayuzu derler ve tum Go birim testlerini calistirir"
	@echo "  make lint               go vet ile tum paketleri denetler"

clean: server-stop
	$(GO) run $(BUILD_TOOL) clean
	$(GO) clean -testcache

cache_del: clean

frontend:
	$(GO) run $(BUILD_TOOL) frontend

frontend-dev:
	$(GO) run $(BUILD_TOOL) frontend -dev

build-cli:
	@mkdir -p $(HOST_BIN_DIR)
	$(GO) build -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(CLI_BINARY) ./$(CLI_DIR)

build-desktop: frontend
	@mkdir -p $(HOST_BIN_DIR)
	$(GO) build -tags production -trimpath -ldflags "$(DESKTOP_LDFLAGS)" -o $(DESKTOP_BINARY) ./$(APP_DIR)
ifeq ($(HOST_GOOS),darwin)
	$(GO) run $(BUILD_TOOL) mac-app -binary $(DESKTOP_BINARY) -version $(VERSION) -out $(MACOS_BIN_DIR)/Validex.app
endif

# Otomatik OS algilamali masaustu derlemesi:
# - macOS   -> build/bin/macos/Validex.app + build/bin/macos/Validex-<version>-<arch>.dmg
# - Windows -> build/bin/windows/validex.exe
# - Linux   -> build/bin/linux/validex
build: build-desktop
ifeq ($(HOST_GOOS),darwin)
	$(GO) run $(BUILD_TOOL) mac-dmg -app $(MACOS_BIN_DIR)/Validex.app -version $(VERSION) -arch $(HOST_GOARCH) -out $(DMG_FILE)
	@echo "=> macOS ciktilari hazir: $(MACOS_BIN_DIR)/Validex.app ve $(DMG_FILE)"
else ifeq ($(HOST_GOOS),windows)
	@echo "=> Windows ciktisi hazir: $(DESKTOP_BINARY)"
else
	@echo "=> Linux ciktisi hazir: $(DESKTOP_BINARY)"
endif

build-dmg:
	@test "$(APP_HOST_GOOS)" = "darwin" || { echo "build-dmg yalnizca macOS uzerinde calistirilabilir." >&2; exit 1; }
	$(MAKE) build

build-exe: frontend
	@mkdir -p $(WINDOWS_BIN_DIR)
	GOOS=windows GOARCH=$(WIN_ARCH) CGO_ENABLED=0 $(GO) build -tags production -trimpath -ldflags "$(WINDOWS_GUI_LDFLAGS)" -o $(WINDOWS_BIN_DIR)/validex.exe ./$(APP_DIR)
	@echo "=> Windows ($(WIN_ARCH)) masaustu ciktisi hazir: $(WINDOWS_BIN_DIR)/validex.exe"

dev: frontend-dev
	$(GO) run ./$(APP_DIR)

build-server: frontend
	@mkdir -p $(HOST_BIN_DIR)
	CGO_ENABLED=0 $(GO) build -tags "production serveronly" -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(SERVER_BINARY) ./$(APP_DIR)

build-server-exe: frontend
	@mkdir -p $(WINDOWS_BIN_DIR)
	GOOS=windows GOARCH=$(WIN_ARCH) CGO_ENABLED=0 $(GO) build -tags "production serveronly" -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(WINDOWS_BIN_DIR)/validex-server.exe ./$(APP_DIR)
	@echo "=> Windows ($(WIN_ARCH)) sunucu ciktisi hazir: $(WINDOWS_BIN_DIR)/validex-server.exe"

build-cli-exe:
	@mkdir -p $(WINDOWS_BIN_DIR)
	GOOS=windows GOARCH=$(WIN_ARCH) CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(WINDOWS_BIN_DIR)/validex-cli.exe ./$(CLI_DIR)
	@echo "=> Windows ($(WIN_ARCH)) CLI ciktisi hazir: $(WINDOWS_BIN_DIR)/validex-cli.exe"

build-server-linux: frontend
	@mkdir -p $(LINUX_BIN_DIR)
	GOOS=linux GOARCH=$(LINUX_ARCH) CGO_ENABLED=0 $(GO) build -tags "production serveronly" -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(LINUX_BIN_DIR)/validex-server ./$(APP_DIR)
	@echo "=> Linux ($(LINUX_ARCH)) sunucu ciktisi hazir: $(LINUX_BIN_DIR)/validex-server"

build-cli-linux:
	@mkdir -p $(LINUX_BIN_DIR)
	GOOS=linux GOARCH=$(LINUX_ARCH) CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(LINUX_BIN_DIR)/validex-cli ./$(CLI_DIR)
	@echo "=> Linux ($(LINUX_ARCH)) CLI ciktisi hazir: $(LINUX_BIN_DIR)/validex-cli"

portable-windows: build-exe build-cli-exe
	$(GO) run $(BUILD_TOOL) portable -version $(VERSION) -os windows -arch $(WIN_ARCH)

# Windows icin derlenebilecek tum ikili ve portable paketleri build/bin/windows altinda uretir.
# Varsayilan mimari amd64'tur; ARM64 icin "make build-windows ARCH=arm64" kullanilabilir.
build-windows: frontend build-exe build-server-exe build-cli-exe
	$(GO) run $(BUILD_TOOL) portable -version $(VERSION) -os windows -arch $(WIN_ARCH)
	$(GO) run $(BUILD_TOOL) portable-server -binary $(WINDOWS_BIN_DIR)/validex-server.exe -version $(VERSION) -os windows -arch $(WIN_ARCH)
	$(GO) run $(BUILD_TOOL) release-manifest -bin-dir $(BUILD_DIR) -version $(VERSION) -notes '$(subst ','\'',$(NOTES))' -out $(BUILD_DIR)/release.json
	@echo ""
	@echo "=> Windows ($(WIN_ARCH)) tum ciktilar hazir ($(WINDOWS_BIN_DIR)):"
	@echo "   • Masaustu EXE:         $(WINDOWS_BIN_DIR)/validex.exe"
	@echo "   • Sunucu EXE:           $(WINDOWS_BIN_DIR)/validex-server.exe"
	@echo "   • CLI EXE:              $(WINDOWS_BIN_DIR)/validex-cli.exe"
	@echo "   • Masaustu Portable:    $(WINDOWS_BIN_DIR)/Validex-portable-$(VERSION)-windows-$(WIN_ARCH).zip"
	@echo "   • Sunucu Portable:      $(WINDOWS_BIN_DIR)/Validex-server-portable-$(VERSION)-windows-$(WIN_ARCH).zip"

windows: build-windows

check-macos:
	@test "$(APP_HOST_GOOS)" = "darwin" || { echo "build-macos yalnizca macOS uzerinde calistirilabilir." >&2; exit 1; }

# macOS icin derlenebilecek tum ikili, .app, .dmg ve portable paketleri build/bin/macos altinda uretir.
build-macos: check-macos build-desktop build-server build-cli
	$(GO) run $(BUILD_TOOL) mac-dmg -app $(MACOS_BIN_DIR)/Validex.app -version $(VERSION) -arch $(HOST_GOARCH) -out $(DMG_FILE)
	$(GO) run $(BUILD_TOOL) portable -version $(VERSION) -os darwin -arch $(HOST_GOARCH)
	$(GO) run $(BUILD_TOOL) portable-server -binary $(SERVER_BINARY) -version $(VERSION) -os darwin -arch $(HOST_GOARCH)
	$(GO) run $(BUILD_TOOL) release-manifest -bin-dir $(BUILD_DIR) -version $(VERSION) -notes '$(subst ','\'',$(NOTES))' -out $(BUILD_DIR)/release.json
	@echo ""
	@echo "=> macOS ($(HOST_GOARCH)) tum ciktilar hazir ($(MACOS_BIN_DIR)):"
	@echo "   • Uygulama Paketi:      $(MACOS_BIN_DIR)/Validex.app"
	@echo "   • DMG Kurulum Paketi:   $(DMG_FILE)"
	@echo "   • Masaustu Ikilisi:     $(DESKTOP_BINARY)"
	@echo "   • Sunucu Ikilisi:       $(SERVER_BINARY)"
	@echo "   • CLI Ikilisi:          $(CLI_BINARY)"
	@echo "   • Masaustu Portable:    $(MACOS_BIN_DIR)/Validex-portable-$(VERSION)-darwin-$(HOST_GOARCH).zip"
	@echo "   • Sunucu Portable:      $(MACOS_BIN_DIR)/Validex-server-portable-$(VERSION)-darwin-$(HOST_GOARCH).zip"

macos: build-macos

# Linux icin derlenebilecek ciktilari build/bin/linux altinda uretir.
# macOS/Windows uzerinde server + CLI + portable-server cross-compile edilir;
# Linux host uzerinde buna ek olarak yerli masaustu (validex) + portable paketi de uretilir.
build-linux: frontend build-server-linux build-cli-linux
ifeq ($(APP_HOST_GOOS),linux)
	$(GO) build -tags production -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(LINUX_BIN_DIR)/validex ./$(APP_DIR)
	$(GO) run $(BUILD_TOOL) portable -version $(VERSION) -os linux -arch $(LINUX_ARCH)
endif
	$(GO) run $(BUILD_TOOL) portable-server -binary $(LINUX_BIN_DIR)/validex-server -version $(VERSION) -os linux -arch $(LINUX_ARCH)
	$(GO) run $(BUILD_TOOL) release-manifest -bin-dir $(BUILD_DIR) -version $(VERSION) -notes '$(subst ','\'',$(NOTES))' -out $(BUILD_DIR)/release.json
	@echo ""
	@echo "=> Linux ($(LINUX_ARCH)) ciktilar hazir ($(LINUX_BIN_DIR)):"
	@echo "   • Sunucu Ikilisi:       $(LINUX_BIN_DIR)/validex-server"
	@echo "   • CLI Ikilisi:          $(LINUX_BIN_DIR)/validex-cli"
	@echo "   • Sunucu Portable:      $(LINUX_BIN_DIR)/Validex-server-portable-$(VERSION)-linux-$(LINUX_ARCH).tar.gz"

linux: build-linux

# build/bin altindaki mevcut derlemeler icin SHA-256 dogrulamali release.json uretir.
# Ornek: make release-manifest NOTES="Ortam renk etiketleri ve otomatik guncelleme"
release-manifest:
	$(GO) run $(BUILD_TOOL) release-manifest -bin-dir $(BUILD_DIR) -version $(VERSION) -notes '$(subst ','\'',$(NOTES))' -out $(BUILD_DIR)/release.json

# Yeni surum yayinlamak icin tek komut:
#   make release VERSION=3.0.0 NOTES="Yeni ozellikler ve duzeltmeler"
release:
	@rm -rf $(BUILD_DIR)
	$(GO) run $(BUILD_TOOL) set-version -version $(VERSION)
	$(MAKE) build-windows VERSION=$(VERSION)
	$(MAKE) build-macos VERSION=$(VERSION)
	$(MAKE) build-linux VERSION=$(VERSION)
	$(GO) run $(BUILD_TOOL) release-manifest -bin-dir $(BUILD_DIR) -version $(VERSION) -notes '$(subst ','\'',$(NOTES))' -out $(BUILD_DIR)/release.json
	@echo ""
	@echo "=> Validex v$(VERSION) surumu hazir! Git reposuna gondermek icin:"
	@echo "   git add internal/appidentity/VERSION build/bin"
	@echo "   git commit -m \"release: v$(VERSION)\""
	@echo "   git tag v$(VERSION)"
	@echo "   git push origin master --tags"

server: build-server
	$(GO) run $(BUILD_TOOL) server-start -binary $(SERVER_BINARY) -host $(HOST) -port $(PORT) -state $(SERVER_STATE_FILE) -log $(SERVER_LOG_FILE)

server-status:
	$(GO) run $(BUILD_TOOL) server-status -state $(SERVER_STATE_FILE)

server-stop:
	$(GO) run $(BUILD_TOOL) server-stop -state $(SERVER_STATE_FILE)

macos_app: build-dmg

linux_app:
	@test "$(APP_HOST_GOOS)" = "linux" || { echo "linux_app yalnizca Linux uzerinde calistirilabilir." >&2; exit 1; }
	$(MAKE) build

windows_app: build-exe

portable: build-desktop
	$(GO) run $(BUILD_TOOL) portable -version $(VERSION)

# Tikla-calistir portable sunucu paketi:
# Varsayilan olarak mevcut OS/mimariyi algilar; istege bagli OS=windows|linux|darwin ARCH=amd64|arm64 verilebilir.
portable-server: frontend
	@mkdir -p $(TARGET_BIN_DIR)
	GOOS=$(TARGET_OS) GOARCH=$(TARGET_ARCH) CGO_ENABLED=0 $(GO) build -tags "production serveronly" -trimpath -ldflags "$(BASE_LDFLAGS)" -o $(TARGET_SERVER_BINARY) ./$(APP_DIR)
	$(GO) run $(BUILD_TOOL) portable-server -binary $(TARGET_SERVER_BINARY) -version $(VERSION) -os $(TARGET_OS) -arch $(TARGET_ARCH)
	@rm -f $(TARGET_SERVER_BINARY)

install-linux: build-desktop
ifeq ($(HOST_GOOS),linux)
	@set -eu; \
	install_prefix="$(abspath $(LINUX_INSTALL_PREFIX))"; \
	if [ "$$install_prefix" = "/" ]; then \
		echo "Refusing to install Validex into filesystem root." >&2; \
		exit 1; \
	fi; \
	install_root="$$install_prefix/lib/validex"; \
	executable="$$install_prefix/bin/validex"; \
	desktop_file="$(BUILD_DIR)/$(APP_ID).desktop"; \
	rm -rf "$$install_root"; \
	mkdir -p "$$install_root" "$$install_prefix/bin"; \
	install -Dm755 "$(DESKTOP_BINARY)" "$$install_root/validex"; \
	ln -sfn "$$install_root/validex" "$$executable"; \
	install -Dm644 "$(THIRD_PARTY_NOTICES)" \
		"$$install_prefix/share/doc/validex/THIRD_PARTY_NOTICES.md"; \
	install -Dm644 "$(BUILD_ROOT)/appicon.svg" \
		"$$install_prefix/share/icons/hicolor/scalable/apps/$(APP_ID).svg"; \
	sed "s|@VALIDEX_EXEC@|$$executable|g" \
		"$(BUILD_ROOT)/linux/$(APP_ID).desktop.in" > "$$desktop_file"; \
	if command -v desktop-file-validate >/dev/null 2>&1; then \
		desktop-file-validate "$$desktop_file"; \
	fi; \
	install -Dm644 "$$desktop_file" \
		"$$install_prefix/share/applications/$(APP_ID).desktop"; \
	if command -v update-desktop-database >/dev/null 2>&1; then \
		update-desktop-database "$$install_prefix/share/applications" >/dev/null 2>&1 || true; \
	fi; \
	if command -v gtk-update-icon-cache >/dev/null 2>&1; then \
		gtk-update-icon-cache -f -t "$$install_prefix/share/icons/hicolor" >/dev/null 2>&1 || true; \
	fi; \
	echo "Validex installed at $$executable"
else
	@echo "install-linux is available only when GOOS=linux." >&2
	@exit 1
endif

test: frontend
	$(GO) test ./...

prepare-test-artifacts:
	mkdir -p \
		$(GO_TEST_ARTIFACT_DIR) \
		$(E2E_TEST_ARTIFACT_DIR)

test-go-report: frontend prepare-test-artifacts
	$(GOTESTSUM) \
		--format pkgname \
		--junitfile $(GO_TEST_ARTIFACT_DIR)/junit.xml \
		--jsonfile $(GO_TEST_ARTIFACT_DIR)/test.json \
		-- \
		-covermode=atomic \
		-coverprofile=$(GO_TEST_ARTIFACT_DIR)/coverage.out \
		./...
	$(GO) tool cover \
		-html=$(GO_TEST_ARTIFACT_DIR)/coverage.out \
		-o $(GO_TEST_ARTIFACT_DIR)/coverage.html

test-report: test-go-report

test-e2e: frontend
	cd tests/e2e && $(GO) test -count=1 -timeout=15m -v ./...

test-e2e-report: frontend prepare-test-artifacts
	cd tests/e2e && $(GOTESTSUM) \
		--format standard-verbose \
		--junitfile $(E2E_TEST_ARTIFACT_DIR)/junit.xml \
		--jsonfile $(E2E_TEST_ARTIFACT_DIR)/test.json \
		-- \
		-count=1 \
		-timeout=15m \
		-covermode=atomic \
		-coverprofile=$(E2E_TEST_ARTIFACT_DIR)/coverage.out \
		./...
	cd tests/e2e && $(GO) tool cover \
		-html=$(E2E_TEST_ARTIFACT_DIR)/coverage.out \
		-o $(E2E_TEST_ARTIFACT_DIR)/coverage.html

test-race: frontend
	$(GO) test -race ./...

lint: frontend
	$(GO) vet ./...

test-production: test
	$(MAKE) test-e2e
	$(MAKE) test-race
	$(MAKE) lint

ci: test-report test-race lint
