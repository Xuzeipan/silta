# Silta

Silta 是用 Go 和 [MyGo](https://github.com/egoist/mygo) 开发的桌面工具。它可以翻译英文报错和日志，也可以根据中文描述生成英文标识符。两项功能共用本地 Ollama 或在线 OpenAI 兼容接口。在线模式可以选择常用供应商、只填写 API Key，再自动获取模型，也可以接入本机 Magpie 网关。

| 功能 | macOS | Linux |
| --- | --- | --- |
| 翻译 | 选中文字后按 `⌥⌘T` | 复制文字后按 `Alt+Super+T` |
| 智能命名 | `⌥⌘N` | `Alt+Super+N` |

## 下载与更新

在 [GitHub Releases](https://github.com/Xuzeipan/silta/releases/latest) 下载最新稳定版。Apple 芯片选 `macos-arm64`，Intel Mac 选 `macos-amd64`。解压后将 Silta.app 拖进「应用程序」。v0.3.0 使用临时签名，未经 Apple 公证，macOS 可能阻止首次打开。Linux x86_64 选 `linux-amd64.tar.gz`。

从 v0.3.0 起，Silta 启动时会向 GitHub 检查版本。也可以从菜单栏选择「检查更新…」。确认后才会下载安装，更新前请保存设置。旧版用户需要手动下载一次。

## 快速启动

安装 Go 1.27.3 或更新版本，在仓库根目录运行以下命令。

```bash
cd desktop
go tool mygo dev
```

首次启动后，在菜单栏的 Silta 设置中配置模型。macOS 需要授予辅助功能权限才能读取选区。Linux 的系统依赖见[桌面端指南](desktop/README.md#在-linux-上运行)。

[桌面端指南](desktop/README.md) · [命名规则与验收清单](desktop/NAMING.md) · [开发计划](PLAN.md)
