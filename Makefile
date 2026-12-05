# SPM — Secure Password Manager
# 前端构建产物会被内嵌进 Go 二进制，因此 build 依赖 web。

GOOS := $(shell go env GOOS)
ifeq ($(GOOS),windows)
BIN := spm.exe
else
BIN := spm
endif

ADDR ?= 127.0.0.1:8080
DATA ?= ./data
WEB  := internal/web

.PHONY: all build web deps dev run test vet fmt check clean

all: build

## deps: 安装前端依赖（首次构建或依赖变更后执行）
deps:
	npm --prefix $(WEB) ci

## web: 类型检查并构建前端到 internal/webui/dist
web:
	npm --prefix $(WEB) run build

## build: 构建前端并编译 Go 二进制
build: web
	go build -trimpath -o $(BIN) .

## dev: 启动前端开发服务器（/api 代理到 8080）
dev:
	npm --prefix $(WEB) run dev

## run: 构建并启动服务
run: build
	./$(BIN) -addr $(ADDR) -data $(DATA)

## test: 运行 Go 单元测试
test:
	go test ./...

## vet: 静态检查
vet:
	go vet ./...

## fmt: 格式化 Go 代码
fmt:
	gofmt -l -w main.go ./internal

## check: 格式、静态检查与测试
check: fmt vet test

## clean: 删除二进制（前端产物保留，避免 go build 因缺少 dist 失败）
clean:
	rm -f $(BIN)
