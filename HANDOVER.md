# sysmanager — Handover Document

## 项目概述

sysmanager 是一个类 YaST 的系统管理平台，核心哲学：**每次系统变更都可理解、可回滚、可恢复**。

- 二进制：`sysmgr`（守护进程）、`sysman`（CLI 客户端）
- DBus 接口：`org.flmp.SysManager`
- 事务存储：SQLite
- 语言：Go 1.26

## 当前完成状态

| # | 任务 | 状态 | Commit |
|---|------|------|--------|
| 1 | WSL/Linux 集成测试 | ✅ | a3fc709 |
| 2 | Config Backend (/etc 文件管理) | ✅ | cd647a6 |
| 3 | System bus mode (--system-bus 标志) | ✅ | 94c5a90 |
| 4 | 守护进程集成测试 (12 tests) | ✅ | f9b1b12 |
| 5 | fmpm Backend (真实 fmpm 集成) | ✅ 已完成 | (本次) |
| 6 | Snapshot/Restore library | ✅ 已完成 | (本次) |

## 项目结构

```
~/sysmanager/
├── cmd/
│   ├── sysman/main.go          # CLI 客户端 (DBus 调用方)
│   └── sysmgr/main.go          # 守护进程入口 (支持 --system-bus)
├── internal/
│   ├── backend/
│   │   ├── config/             # Config Backend (已完成)
│   │   │   ├── backend.go
│   │   │   └── backend_test.go
│   │   ├── fmpm/               # fmpm Backend (占位，有测试未通过)
│   │   │   ├── backend.go
│   │   │   └── backend_test.go
│   │   └── service/            # Service Backend (已完成)
│   │       ├── backend.go
│   │       └── backend_test.go
│   └── daemon/
│       ├── daemon.go           # DBus 服务注册、总线连接
│       ├── daemon_test.go      # 集成测试 (12 个)
│       └── interface.go        # DBus 方法实现 (6+1 个)
├── libsyscore/
│   ├── auth/                   # 授权框架 (AllowAll / SimplePolicy)
│   ├── hardware/               # 硬件检测接口 (stub)
│   ├── restore/                # Btrfs 快照管理 (Create/List/Rollback/Delete)
│   ├── service/                # 服务管理接口 (stub)
│   ├── state/                  # 系统状态模型 + Diff 引擎
│   └── transaction/            # 事务管理器 (核心)
├── API.md                      # DBus 接口规范
├── AGENTS.md                   # 项目约定
├── TODOS.md                    # 完整 TODO 列表 (219 行)
├── HANDOVER.md                 # 本文件
└── go.mod / go.sum
```

## 架构概览

```
CLI (sysman) --DBus--> Daemon (sysmgr) --调用--> Manager
                                                    |
                                              ┌─────┴──────┐
                                          Journal(SQLite) Backends
                                                         │
                                          ┌──────────────┼──────────────────┐
                                     config/        service/            fmpm/
                                   (文件管理)     (systemctl)    (包管理 → fmpm-core + libsolver)
```

所有系统修改走事务：`Begin → AddAction → Preview → Commit → Rollback`

## 待完成工作

### #5 fmpm Backend (已完成，集成真实 fmpm)

已完成真实 fmpm 包管理器集成：
- 新建 `fmpm-core/api/` 公共 API 包，封装 fmpm-core 内部包，提供 `Open/Close/Install/Remove/InstalledPackages/SyncRepos`
- `internal/backend/fmpm/backend.go` 已重写为双模式：
  - 模拟模式（`SYSMGR_SIMULATE_FMPM=1`）：使用 in-memory backup 跟踪状态（用于测试）
  - 真实模式：通过 `fmpmapi.Manager` 调用实际 fmpm solver + transaction engine 执行包操作
- `go.mod` 添加 `replace fmpm-core => ../fmpm/fmpm-core` 和 `replace libsolver => ../fmpm/libsolver`
- 所有 12 个单元测试全部通过

### #6 Snapshot/Restore library (已完成)

新建 `libsyscore/restore/` 包，提供 Btrfs 快照管理 API：
- `Create(subvol, description)` — 创建只读快照
- `List()` — 列出所有快照（按创建时间倒序）
- `Rollback(id)` — 回滚到指定快照（创建可写快照替换原子卷）
- `Delete(id)` — 删除快照
- 模拟模式（`simulate=true`）用于测试，实际模式通过 `btrfs` CLI 操作
- 元数据持久化到 `snapshots.json`
- 12 个单元测试全部通过

### 后续重要任务 (来自 TODOS.md)

- Polkit 授权集成（替换 AllowAll）
- 插件系统（loadable modules）
- 系统恢复环境 (SRE)
- 统一权限模型
- GUI 前端 (KCM/Qt)

## 构建与测试

```bash
cd ~/sysmanager
go build -o sysmgr ./cmd/sysmgr
go build -o sysman ./cmd/sysman
go test ./...
go vet ./...
```

运行集成测试需 DBus session bus 可用（WSL/桌面环境均有）。

## 关键设计决策

1. **"至少一个 Backend 通过"** 的验证策略 — 而非要求所有 Backend 都通过
2. **In-memory backup** — Config Backend 用内存备份支持 simulate 模式下的回滚
3. **模拟模式** — 所有 Backend 通过 `SYSMGR_SIMULATE_*` 环境变量控制，方便测试
4. **BusMode 参数** — `daemon.New(BusModeSession)` 支持 session/system 双模式
