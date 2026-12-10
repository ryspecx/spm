GOOS := $(shell go env GOOS)
ifeq ($(GOOS),windows)
BIN := spm.exe
else
BIN := spm
endif

APP := spm
GO ?= go
NPM ?= npm
WEB_DIR := spm-web
DIST := internal/web/dist
BUILD_FLAGS := -trimpath
LDFLAGS := -s -w

.PHONY: all deps web build run test fmt vet tidy check clean dist

all: build

# 安装前端依赖
deps:
	cd $(WEB_DIR) && $(NPM) install

# 构建前端静态文件到 internal/web/dist，供后端嵌入
web: deps
	cd $(WEB_DIR) && $(NPM) run build

# 构建当前平台可执行文件
build: web
	$(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/spm

# 构建并运行
run: build
	./$(APP)

# 运行后端测试
test:
	$(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

tidy:
	$(GO) mod tidy

# 代码质量检查
check: fmt vet test

# 交叉编译多平台产物到 dist 目录
dist: web
	mkdir -p dist
	GOOS=linux GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o dist/$(APP)-linux-amd64/$(APP) ./cmd/spm
	GOOS=linux GOARCH=arm64 $(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o dist/$(APP)-linux-arm64/$(APP) ./cmd/spm
	GOOS=darwin GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o dist/$(APP)-darwin-amd64/$(APP) ./cmd/spm
	GOOS=darwin GOARCH=arm64 $(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o dist/$(APP)-darwin-arm64/$(APP) ./cmd/spm
	GOOS=windows GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -ldflags "$(LDFLAGS)" -o dist/$(APP)-windows-amd64/$(APP).exe ./cmd/spm

package: dist
	cd dist && tar -czf $(APP)-linux-amd64.tar.gz $(APP)-linux-amd64/$(APP)
	cd dist && tar -czf $(APP)-linux-arm64.tar.gz $(APP)-linux-arm64/$(APP)
	cd dist && tar -czf $(APP)-darwin-amd64.tar.gz $(APP)-darwin-amd64/$(APP)
	cd dist && tar -czf $(APP)-darwin-arm64.tar.gz $(APP)-darwin-arm64/$(APP)
	cd dist && zip -q $(APP)-windows-amd64.zip $(APP)-windows-amd64/$(APP).exe
	@echo "打包完成"

clean:
	rm -rf $(DIST) dist $(BIN) $(APP).log
