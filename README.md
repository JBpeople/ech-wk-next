# ECH Workers Next

[![Windows Build](https://github.com/JBpeople/ech-wk-next/actions/workflows/windows-build.yml/badge.svg)](https://github.com/JBpeople/ech-wk-next/actions/workflows/windows-build.yml)

面向 Windows 的 ECH Workers 绿色桌面客户端。项目使用 Go + Wails + React 构建，将代理核心、规则分流、节点管理和桌面界面集成在同一个 EXE 中，不依赖 Python GUI 或单独的核心进程。

![ECH Workers Next 概览界面](docs/pics/ScreenShot.png)

## 功能

- 类 Clash 的桌面界面：概览、节点、规则、连接、日志和设置
- HTTP 与 SOCKS5 混合代理入口
- `Rule / Global / Direct` 三种运行模式
- 支持 `DOMAIN`、`DOMAIN-SUFFIX`、`DOMAIN-KEYWORD`、`IP-CIDR`、`IP-CIDR6`、`GEOIP,CN` 和 `MATCH` 规则
- 支持 `ECH / DIRECT / REJECT` 三种规则动作
- 多 ECH Worker 节点管理、切换与延迟测试
- 活动连接、规则命中和上下行流量统计
- Windows 系统代理备份、设置与恢复
- Windows 开机启动
- 关闭窗口后隐藏到系统托盘
- 托盘菜单支持显示窗口、启动/停止代理及退出程序
- 与原 `_worker.js` WebSocket 协议兼容

## 下载

推荐直接从 [Releases](https://github.com/JBpeople/ech-wk-next/releases/latest) 下载最新的 Windows x64 绿色版：

1. 下载 `ECHWorkersNext-windows-amd64.zip`。
2. 解压并运行 `ECHWorkersNext.exe`，无需安装。

每次推送 `v*` 版本标签时，GitHub Actions 会自动编译并发布 Release。普通 `main` 构建也会上传保留 14 天的 Actions Artifact。

## 快速开始

1. 打开“节点”，填写 Worker 地址，例如 `your-worker.workers.dev:443`。
2. 根据服务端配置填写 Token、优选 IP、自定义 DoH 和 ECH 域名。
3. 打开“规则”，确认最后存在一条 `MATCH,ECH` 兜底规则。
4. 点击左下角“启动服务”。
5. 根据需要开启右上角“系统代理”。

默认混合代理监听地址为：

```text
127.0.0.1:30000
```

## 绿色便携模式

程序不会安装到系统目录。首次运行时会在 EXE 旁创建 `data` 文件夹：

```text
ECHWorkersNext.exe
data\
  config.json
  system-proxy-backup.json
  rules\
    chn_ip.txt
    chn_ip_v6.txt
```

迁移到另一台电脑时，请同时复制 `ECHWorkersNext.exe` 和 `data` 文件夹。

如果 `data\config.json` 尚不存在，程序会尝试从旧版 `%APPDATA%\ECHWorkersNext` 复制已有配置；旧配置不会被删除。

> `config.json` 中可能包含 Worker Token。`data\` 已加入 Git 忽略列表，请勿手动将个人配置提交到公开仓库。

## 本地构建

### 环境要求

- Windows 10/11 x64
- Go 1.23 或更新版本
- Node.js 22
- pnpm 11
- Microsoft Edge WebView2 Runtime（Windows 10/11 通常已经安装）

在 PowerShell 中运行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\build.ps1
```

生成文件：

```text
build\bin\ECHWorkersNext.exe
```

## 自动构建

`.github/workflows/windows-build.yml` 会在以下情况自动运行：

- 推送到 `main` 分支
- 创建或更新 Pull Request
- 在 GitHub Actions 页面手动触发

工作流会构建前端、运行 Go 测试和 `go vet`、编译带图标的 Windows x64 EXE，并上传绿色版 ZIP。

发布新版本时创建并推送版本标签：

```powershell
git tag v0.1.0
git push origin v0.1.0
```

标签构建成功后，工作流会自动创建对应的 GitHub Release、生成更新说明并上传 `ECHWorkersNext-windows-amd64.zip`。

## 项目结构

```text
frontend/                 React + TypeScript 桌面界面
internal/config/          配置模型与便携持久化
internal/core/            应用生命周期和核心编排
internal/proxy/           HTTP/SOCKS5 混合代理
internal/routing/         有序规则引擎与 GEOIP 数据
internal/transport/ech/   ECH + WebSocket Worker 出站
internal/sysproxy/        Windows 系统代理管理
internal/telemetry/       活动连接和流量统计
internal/tray/            Windows 系统托盘
build/windows/            Windows 图标资源
```

## 计划

- TUN 模式
- 通用 UDP 转发
- 策略组与自动选优
- 规则订阅

## 参考与致谢

本项目的早期功能设计、ECH Worker 客户端行为及 `_worker.js` 协议兼容实现参考了 [byJoey/ech-wk](https://github.com/byJoey/ech-wk)，感谢原作者及贡献者提供的开源项目与实现思路。

ECH Workers Next 是面向 Windows、使用 Go + Wails + React 重新实现的独立项目，并非原项目的官方版本或官方分支。

`GEOIP,CN` 使用的中国 IPv4/IPv6 地址数据来自 [mayaxcn/china-ip-list](https://github.com/mayaxcn/china-ip-list)。

## 说明

本项目仍处于 Windows 首版开发阶段。使用系统代理前，请确认节点和分流规则配置正确；退出程序时会尝试恢复启动前的系统代理设置。
