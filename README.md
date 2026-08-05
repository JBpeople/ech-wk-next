# ECH Workers Next

面向 Windows 的 ECH Workers 桌面客户端重写版。Go 核心和桌面界面集成在同一个程序中，不再依赖 Python GUI 或外部核心进程。

## 当前功能

- 类 Clash 的桌面界面：概览、节点、规则、连接、日志和设置
- HTTP 与 SOCKS5 混合代理入口
- `Rule / Global / Direct` 三种运行模式
- 有序分流规则：`DOMAIN`、`DOMAIN-SUFFIX`、`DOMAIN-KEYWORD`、`IP-CIDR`、`IP-CIDR6`、`GEOIP,CN` 和 `MATCH`
- `ECH / DIRECT / REJECT` 三种规则动作
- 多 Worker 节点管理与延迟测试
- 活动连接、规则命中和上下行流量统计
- Windows 系统代理备份、设置与恢复
- Windows 开机启动
- 关闭窗口后最小化到 Windows 托盘，托盘菜单可显示窗口、启动/停止代理或退出程序
- 与原 `_worker.js` WebSocket 协议兼容

## 暂未包含

- TUN 模式
- 通用 UDP 转发
- 策略组、自动选优与规则订阅

这些功能建议在 Windows 首版稳定后逐步加入。

## 构建环境

- Windows 10/11 x64
- Go 1.23 或更新版本
- Node.js、pnpm
- Microsoft Edge WebView2 Runtime（Windows 10/11 通常已安装）

## 构建

在 PowerShell 中运行：

```powershell
.\build.ps1
```

生成文件：

```text
build\bin\ECHWorkersNext.exe
```

## GitHub Actions

仓库包含 `.github/workflows/windows-build.yml`。推送到 `main`、创建 Pull Request 或手动触发工作流时，会自动：

1. 安装锁定版本的前端依赖并构建界面。
2. 运行 Go 测试和 `go vet`。
3. 编译带应用图标的 Windows x64 EXE。
4. 打包并上传 `ECHWorkersNext-windows-amd64.zip`，可在对应 Actions 运行页面的 Artifacts 区域下载。

`data\`、`build\bin\`、本地工具链与缓存均被 Git 忽略，不会提交节点 Token 或个人配置。

## 首次使用

1. 打开“节点”，填写 Worker 地址，例如 `your-worker.workers.dev:443`。
2. 如有 Token、优选 IP 或自定义 DoH，一并填写后保存。
3. 打开“规则”，检查最后一条为 `MATCH,ECH`。
4. 点击左下角“启动服务”。
5. 开启右上角“系统代理”。

程序采用绿色便携模式，无需安装。首次使用 `GEOIP,CN` 时，核心会下载中国 IPv4/IPv6 地址数据。配置、规则数据和系统代理备份统一保存在 EXE 旁边：

```text
ECHWorkersNext.exe
data\
  config.json
  system-proxy-backup.json
  rules\
```

迁移自旧版本时，如果 `data\config.json` 尚不存在，程序会自动从 `%APPDATA%\ECHWorkersNext` 复制现有配置；旧文件会保留，不会删除。

## 项目结构

```text
frontend/                 React + TypeScript 桌面界面
internal/config/          配置模型与持久化
internal/core/            应用生命周期和核心编排
internal/proxy/           HTTP/SOCKS5 混合代理
internal/routing/         有序规则引擎与 GEOIP 数据
internal/transport/ech/   ECH + WebSocket Worker 出站
internal/sysproxy/        Windows 系统代理管理
internal/telemetry/       活动连接和流量统计
```
