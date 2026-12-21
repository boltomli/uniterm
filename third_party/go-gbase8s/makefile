# ============================================================
# GBase8s Go Driver — Makefile
# Copyright (c) 2025-present 南大通用数据技术股份有限公司 (GBase)
# ============================================================

# ---------- 变量定义 ----------
BINARY_NAME   := gbase8s
MODULE        := $(shell go list -m)
GO            := go
GOFLAGS       :=
COVERAGE_DIR  := ./coverage
COVERAGE_OUT  := $(COVERAGE_DIR)/coverage.out
COVERAGE_HTML := $(COVERAGE_DIR)/coverage.html

# 集成测试连接字符串，可通过命令行参数或环境变量设置。
GBASE_DSN ?=

# 版本信息：优先读取 Git 标签。
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0-dev")
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")

# 终端颜色
GREEN  := \033[0;32m
YELLOW := \033[0;33m
RED    := \033[0;31m
RESET  := \033[0m

# ---------- 默认目标 ----------
.DEFAULT_GOAL := help

.PHONY: help
help: ## 显示所有可用命令
	@echo ""
	@echo "  GBase8s Go Driver - 可用命令"
	@echo ""
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ { printf "  $(GREEN)%-28s$(RESET) %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
	@echo ""

# ---------- 开发工具 ----------
.PHONY: fmt
fmt: ## 格式化 Go 源代码
	@echo "$(GREEN)► 正在格式化代码...$(RESET)"
	$(GO) fmt ./...
	@echo "$(GREEN)✔ 代码格式化完成$(RESET)"

.PHONY: vet
vet: ## 执行 Go 静态分析（含集成测试文件的编译检查）
	@echo "$(GREEN)► 正在执行静态分析...$(RESET)"
	$(GO) vet ./...
	$(GO) vet -tags integration ./...
	@echo "$(GREEN)✔ 静态分析通过$(RESET)"

.PHONY: lint
lint: ## 执行代码规范检查（需要 golangci-lint v2）
	@if command -v golangci-lint >/dev/null 2>&1; then \
		echo "$(GREEN)► 正在检查代码规范...$(RESET)"; \
		golangci-lint run ./...; \
	else \
		echo "$(RED)✘ 未找到 golangci-lint，请先安装 v2$(RESET)"; \
		exit 1; \
	fi

.PHONY: tidy
tidy: ## 整理 Go 模块依赖
	@echo "$(GREEN)► 正在整理依赖...$(RESET)"
	$(GO) mod tidy
	@echo "$(GREEN)✔ 依赖整理完成$(RESET)"

# ---------- 单元测试 ----------
.PHONY: test
test: ## 运行单元测试
	@echo "$(GREEN)► 正在运行单元测试...$(RESET)"
	$(GO) test -count=1 $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 单元测试完成$(RESET)"

.PHONY: test-v
test-v: ## 运行单元测试并显示详细信息
	@echo "$(GREEN)► 正在运行详细单元测试...$(RESET)"
	$(GO) test -v $(GOFLAGS) ./...

.PHONY: test-run
test-run: ## 运行指定测试（用法：make test-run T=TestName）
	@test -n "$(T)" || { echo "$(RED)✘ 请指定测试名称，例如 T=TestConnect$(RESET)"; exit 1; }
	@echo "$(GREEN)► 正在运行测试：$(T)$(RESET)"
	$(GO) test -v -run "$(T)" $(GOFLAGS) ./...

.PHONY: test-race
test-race: ## 运行单元测试并检测数据竞争
	@echo "$(YELLOW)► 正在执行竞态检测...$(RESET)"
	$(GO) test -race $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 竞态检测完成$(RESET)"

# ---------- 交叉编译检查 ----------
.PHONY: test-cross
test-cross: ## 四平台交叉编译检查（arm32/amd32/arm64/amd64 的 build+vet）
	@echo "$(GREEN)► 交叉编译检查：arm32、amd32、arm64、amd64 ...$(RESET)"
	@GOOS=linux GOARCH=arm GOARM=7 $(GO) build $(GOFLAGS) ./...
	@GOOS=linux GOARCH=arm GOARM=7 $(GO) vet -tags integration $(GOFLAGS) ./...
	@GOOS=linux GOARCH=386 $(GO) build $(GOFLAGS) ./...
	@GOOS=linux GOARCH=386 $(GO) vet -tags integration $(GOFLAGS) ./...
	@GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS) ./...
	@GOOS=linux GOARCH=arm64 $(GO) vet $(GOFLAGS) ./...
	@GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) ./...
	@GOOS=linux GOARCH=amd64 $(GO) vet $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 四平台交叉编译检查通过$(RESET)"

.PHONY: test-short
test-short: ## 运行短测试，跳过耗时较长的用例
	$(GO) test -short $(GOFLAGS) ./...

.PHONY: bench
bench: ## 运行基准测试并统计内存分配
	@echo "$(YELLOW)► 正在运行基准测试...$(RESET)"
	$(GO) test -bench=. -benchmem $(GOFLAGS) ./...

# ---------- 集成测试 ----------
# 运行前需要设置 GBASE_DSN。
# 示例：
#   make test-integration GBASE_DSN='gbase8s://user:password@host:9088/dbname?GBASEDBTSERVER=server&PROTOCOL=onsoctcp'
# 也可以提前导出环境变量： &wiretrace=true
# 	export GBASE_DSN='gbase8s://user:pwd@127.0.0.1:9088/testdb?PROTOCOL=onsoctcp&timeout=30s&DBDATE=Y4MD-&ParseTime=true&loc=Asia/Shanghai'
.PHONY: test-integration
test-integration: ## 运行集成测试（需要设置 GBASE_DSN）
	@test -n "$(GBASE_DSN)" || { echo "$(RED)✘ 请先设置 GBASE_DSN$(RESET)"; exit 1; }
	@echo "$(GREEN)► 正在运行集成测试...$(RESET)"
	GBASE_DSN="$(GBASE_DSN)" $(GO) test -count=1 -tags integration -v $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 集成测试完成$(RESET)"

.PHONY: test-integration-race
test-integration-race: ## 运行集成测试并检测数据竞争
	@test -n "$(GBASE_DSN)" || { echo "$(RED)✘ 请先设置 GBASE_DSN$(RESET)"; exit 1; }
	@echo "$(YELLOW)► 正在运行集成测试及竞态检测...$(RESET)"
	GBASE_DSN="$(GBASE_DSN)" $(GO) test -tags integration -race $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 集成测试及竞态检测完成$(RESET)"

# ---------- 压力测试 ----------
.PHONY: stress
stress: ## 运行压力测试（需要设置 GBASE_DSN）
	@test -n "$(GBASE_DSN)" || { echo "$(RED)✘ 请先设置 GBASE_DSN$(RESET)"; exit 1; }
	@echo "$(YELLOW)► 正在运行压力测试...$(RESET)"
	GBASE_DSN="$(GBASE_DSN)" $(GO) test -tags "integration stress" -v -run "^TestStress" -timeout 20m $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 压力测试完成$(RESET)"

.PHONY: stress-soak
stress-soak: ## 运行长时间稳定性压测（约 30 分钟）
	@test -n "$(GBASE_DSN)" || { echo "$(RED)✘ 请先设置 GBASE_DSN$(RESET)"; exit 1; }
	@echo "$(YELLOW)► 正在运行长稳压测...$(RESET)"
	GBASE_DSN="$(GBASE_DSN)" $(GO) test -tags "integration stress" -v -run "^TestStress_Soak" -short=false -timeout 40m $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 长稳压测完成$(RESET)"

.PHONY: bench-stress
bench-stress: ## 运行数据库压力基准测试（需要设置 GBASE_DSN）
	@test -n "$(GBASE_DSN)" || { echo "$(RED)✘ 请先设置 GBASE_DSN$(RESET)"; exit 1; }
	@echo "$(YELLOW)► 正在运行压力基准测试...$(RESET)"
	GBASE_DSN="$(GBASE_DSN)" $(GO) test -tags "integration stress" -bench=. -benchmem -run='^$$' -cpu=1,8,32,64 -timeout 15m $(GOFLAGS) ./...
	@echo "$(GREEN)✔ 压力基准测试完成$(RESET)"

# ---------- 覆盖率 ----------
.PHONY: cover
cover: ## 生成单元测试覆盖率报告
	@echo "$(GREEN)► 正在生成单元测试覆盖率报告...$(RESET)"
	@mkdir -p $(COVERAGE_DIR)
	$(GO) test -coverprofile=$(COVERAGE_OUT) -covermode=atomic $(GOFLAGS) ./...
	$(GO) tool cover -func=$(COVERAGE_OUT)
	@echo "$(GREEN)✔ 覆盖率报告已生成：$(COVERAGE_OUT)$(RESET)"

.PHONY: cover-integration
cover-integration: ## 生成集成测试覆盖率报告（需要设置 GBASE_DSN）
	@test -n "$(GBASE_DSN)" || { echo "$(RED)✘ 请先设置 GBASE_DSN$(RESET)"; exit 1; }
	@echo "$(GREEN)► 正在生成集成测试覆盖率报告...$(RESET)"
	@mkdir -p $(COVERAGE_DIR)
	GBASE_DSN="$(GBASE_DSN)" $(GO) test -tags integration -coverprofile=$(COVERAGE_OUT) -covermode=atomic -coverpkg=./... $(GOFLAGS) ./...
	$(GO) tool cover -func=$(COVERAGE_OUT)
	@echo "$(GREEN)✔ 覆盖率报告已生成：$(COVERAGE_OUT)$(RESET)"

.PHONY: cover-html
cover-html: cover ## 生成并打开单元测试 HTML 覆盖率报告
	$(GO) tool cover -html=$(COVERAGE_OUT) -o $(COVERAGE_HTML)
	@echo "$(GREEN)✔ HTML 报告已生成：$(COVERAGE_HTML)$(RESET)"
	@open $(COVERAGE_HTML) 2>/dev/null || xdg-open $(COVERAGE_HTML) 2>/dev/null || echo "$(YELLOW)请手动打开：$(COVERAGE_HTML)$(RESET)"

.PHONY: cover-integration-html
cover-integration-html: cover-integration ## 生成并打开集成测试 HTML 覆盖率报告
	$(GO) tool cover -html=$(COVERAGE_OUT) -o $(COVERAGE_HTML)
	@echo "$(GREEN)✔ HTML 报告已生成：$(COVERAGE_HTML)$(RESET)"
	@open $(COVERAGE_HTML) 2>/dev/null || xdg-open $(COVERAGE_HTML) 2>/dev/null || echo "$(YELLOW)请手动打开：$(COVERAGE_HTML)$(RESET)"

# ---------- 测试报告 ----------
.PHONY: test-report
test-report: ## 测试报告（统计 + 详情 + 覆盖率）
	@echo "$(GREEN)► 生成测试报告...$(RESET)"
	@mkdir -p $(COVERAGE_DIR)
	@$(GO) test -json -coverprofile=$(COVERAGE_OUT) -covermode=atomic ./... 2>&1 | awk \
	  'BEGIN { print "──────────────── 测试统计 ────────────────" } \
	   /"Action":"pass"/ && /"Test":/ { pass++; tests[pass] = "  ✔ " } \
	   /"Action":"fail"/ && /"Test":/ { fail++ } \
	   END { \
	     print "用例总数: " pass+fail; \
	     print "✔ 通过:   " pass+0; \
	     print "✘ 失败:   " fail+0; \
	   }'
	@echo ""
	@echo "──────────────── 测试详情 ────────────────"
	@$(GO) test -json ./... 2>&1 | awk \
	  '/"Action":"pass"/ && /"Test":/ { \
	     line = $$0; gsub(/.*"Test":"/, "", line); gsub(/".*/, "", line); \
	     printf "  ✔ %s\n", line; \
	   } \
	   /"Action":"fail"/ && /"Test":/ { \
	     line = $$0; gsub(/.*"Test":"/, "", line); gsub(/".*/, "", line); \
	     printf "  ✘ %s\n", line; \
	   }'
	@echo ""
	@echo "──────────────── 代码覆盖率 ────────────────"
	@$(GO) tool cover -func=$(COVERAGE_OUT) | awk \
	  '/^total:/ { total = $$3; next } \
	   { \
	     n = split($$1, a, "/"); file = a[n-1]"/"a[n]; \
	     gsub(/:.*/, "", file); \
	     val = $$3; gsub(/%/, "", val); \
	     sum[file] += val; cnt[file]++; \
	   } \
	   END { \
	     print "整体覆盖率: " total; \
	     print ""; \
	     for (f in sum) printf "  %-40s %.1f%%\n", f, sum[f]/cnt[f]; \
	   }'
	@echo "$(GREEN)✔ 报告完成$(RESET)"

# ---------- 综合检查 ----------
.PHONY: check
check: fmt vet lint test test-cross ## 一键检查：格式化、静态分析、代码规范、单元测试和四平台交叉编译
	@echo "$(GREEN)✔ 全部检查通过$(RESET)"

.PHONY: check-all
check-all: fmt vet lint test-race cover ## 完整检查：包含竞态检测和覆盖率
	@echo "$(GREEN)✔ 完整检查通过$(RESET)"

.PHONY: check-integration
check-integration: fmt vet test-integration-race cover-integration ## 完整检查：包含集成测试
	@echo "$(GREEN)✔ 集成测试检查通过$(RESET)"

# ---------- 版本信息 ----------
.PHONY: version
version: ## 显示版本、提交和 Go 版本信息
	@echo "  版本：     $(VERSION)"
	@echo "  提交：     $(COMMIT)"
	@echo "  Go 版本：  $(shell $(GO) version)"

# ---------- 清理 ----------
.PHONY: clean
clean: ## 清理覆盖率报告和 Go 构建缓存
	@echo "$(YELLOW)► 正在清理...$(RESET)"
	@rm -rf $(COVERAGE_DIR)
	$(GO) clean ./...
	@echo "$(GREEN)✔ 清理完成$(RESET)"