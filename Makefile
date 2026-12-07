# hfmd 构建脚本

APP      := hfmd
WEB_DIR  := hfmd-web
WEB_OUT  := internal/web
RELEASE  := release
GO       := go
NPM      := npm
LDFLAGS  := -s -w

# 当前平台信息，用于本机构建产物目录
GOOS_LOCAL   := $(shell $(GO) env GOOS)
GOARCH_LOCAL := $(shell $(GO) env GOARCH)
APP_EXT      := $(if $(filter windows,$(GOOS_LOCAL)),.exe,)
LOCAL_BIN    := $(RELEASE)/$(GOOS_LOCAL)-$(GOARCH_LOCAL)/$(APP)$(APP_EXT)

.PHONY: all web backend build run dev deps test fmt vet tidy check clean \
	build-linux build-darwin build-windows build-all release

all: build

# 安装前后端依赖
deps:
	$(GO) mod download
	cd $(WEB_DIR) && $(NPM) install

# 构建前端静态资源（输出到 internal/web 供 Go 内嵌）
web:
	cd $(WEB_DIR) && $(NPM) install && $(NPM) run build
	@touch $(WEB_OUT)/.gitkeep

# 构建当前平台可执行文件到 release/<平台>/（依赖前端资源）
backend:
	@mkdir -p $(dir $(LOCAL_BIN))
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(LOCAL_BIN) .

# 构建完整应用
build: web backend

# 构建并运行
run: build
	./$(LOCAL_BIN)

# 开发模式提示
dev:
	@echo "后端：go run .    前端：cd $(WEB_DIR) && npm run dev"

test:
	$(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

check: fmt vet test

clean:
	rm -rf $(RELEASE)/windows-amd64
	rm -rf $(RELEASE)/linux-amd64 $(RELEASE)/linux-arm64
	rm -rf $(RELEASE)/darwin-arm64 $(RELEASE)/darwin-amd64
	rm -rf $(RELEASE)/$(GOOS_LOCAL)-$(GOARCH_LOCAL)
	rm -f $(RELEASE)/*.tar.gz $(RELEASE)/*.zip
	rm -f $(APP) $(APP).exe hfmd-linux-* hfmd-darwin-* hfmd-windows-*

# 交叉编译产物统一输出到 release/<系统>-<架构>/
build-linux: web
	@mkdir -p $(RELEASE)/linux-amd64 $(RELEASE)/linux-arm64
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(RELEASE)/linux-amd64/$(APP) .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(RELEASE)/linux-arm64/$(APP) .

build-darwin: web
	@mkdir -p $(RELEASE)/darwin-arm64 $(RELEASE)/darwin-amd64
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(RELEASE)/darwin-arm64/$(APP) .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(RELEASE)/darwin-amd64/$(APP) .

build-windows: web
	@mkdir -p $(RELEASE)/windows-amd64
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(RELEASE)/windows-amd64/$(APP).exe .

build-all: build-linux build-darwin build-windows

# 构建全部平台并打包：Linux/macOS 为 tar.gz，Windows 为 zip
release: build-all
	cd $(RELEASE) && tar -czf $(APP)-linux-amd64.tar.gz linux-amd64/$(APP)
	cd $(RELEASE) && tar -czf $(APP)-linux-arm64.tar.gz linux-arm64/$(APP)
	cd $(RELEASE) && tar -czf $(APP)-darwin-arm64.tar.gz darwin-arm64/$(APP)
	cd $(RELEASE) && tar -czf $(APP)-darwin-amd64.tar.gz darwin-amd64/$(APP)
	cd $(RELEASE) && zip -q $(APP)-windows-amd64.zip windows-amd64/$(APP).exe
	@echo "打包完成："
	@ls -lh $(RELEASE)/*.tar.gz $(RELEASE)/*.zip
