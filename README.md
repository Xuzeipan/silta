# Silta

Silta 是用 Go 和 [MyGo](https://github.com/egoist/mygo) 开发的桌面工具。它可以翻译英文报错和日志，也可以根据中文描述生成英文标识符。两项功能共用本地 Ollama 或在线 OpenAI 兼容接口。

| 功能 | macOS | Linux |
| --- | --- | --- |
| 翻译 | 选中文字后按 `⌥⌘T` | 复制文字后按 `Alt+Super+T` |
| 智能命名 | `⌥⌘N` | `Alt+Super+N` |

## 快速启动

安装 Go 1.27.3 或更新版本，在仓库根目录运行以下命令。

```bash
cd desktop
go tool mygo dev
```

首次启动后，在菜单栏的 Silta 设置中配置模型。macOS 需要授予辅助功能权限才能读取选区。Linux 的系统依赖见[桌面端指南](desktop/README.md#在-linux-上运行)。

[桌面端指南](desktop/README.md) · [命名规则与验收清单](desktop/NAMING.md) · [开发计划](PLAN.md)
