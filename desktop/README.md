# Silta 桌面端指南

## 开发与构建

按[快速启动](../README.md#快速启动)运行开发版。以下命令均在 `desktop/` 目录执行。

`mygo dev` 会编译并打开开发版（菜单栏里可能叫 Silta Dev）。改 `.go` 文件后它会重新编译。退出应用，或在终端按 Ctrl+C，就停。

打一个可以拷走的 app：

```bash
go tool mygo build
```

产物在 `build/`，macOS 上是 `Silta.app`。开发版和正式版的辅助功能权限是分开的。

只检查能不能编译（不打开界面）：

```bash
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o /tmp/silta .
```

## 辅助功能

第一次启动会打开设置，并请系统弹出辅助功能授权。若没有弹出：

系统设置 → 隐私与安全性 → 辅助功能 → 勾选 Silta（开发版勾选 Silta Dev）。

没有这项权限，就读不到选中的文字，也发不出模拟的 ⌘C，浮层会说明这一点。授权之后如果还是读不到，退出再打开一次。

Silta 先用辅助功能读选区、选区在屏幕上的矩形，以及下一行的位置。读不到时才模拟 ⌘C，再读剪贴板。

## 智能命名

从托盘选择「智能命名…」，或按 **⌥⌘N**（Linux 上为 **Alt+Super+N**）。Linux 需要手动输入或粘贴。重复打开会保留当前草稿。用 Tab 切换控件，回车生成候选，再按回车或点击「复制」复制名称。Silta 不会自动粘贴或修改编辑器内容。详见[使用流程与命名规则](NAMING.md)。

## 划词翻译

默认快捷键是 **⌥⌘T**（`Option+Cmd+T`）。设置里可以改。只有这一个翻译快捷键。

1. 在任意应用里选中英文。
2. 按下快捷键。
3. 英文原文留在剪贴板，可以直接贴进 Google 或 GitHub 搜索。
4. 浮层出现在选区旁边。默认紧挨着选区的下沿，左缘对齐。如果这样会挡住下一行，或者超出屏幕，就改到上面或旁边，仍然贴着选区，不会跳到屏幕角落。
5. 按 Esc，或点「关闭」。当前应用的光标还在原来的地方。

一个词或短术语（例如 `context deadline exceeded`、`nil pointer dereference`、`ReadAll`、`kubectl rollout`）只给一句中文解释。更长的选区在同一个浮层里放完整原文和完整译文，不省略、不加省略号。函数名、命令和错误关键字留在英文里，其余用中文说明。

浮层跟随系统的浅色或深色。深色下正文和小标签都是浅色字，对比度按 WCAG AA 留过。

## 本地和在线

菜单栏图标旁边的字，和浮层右上角的标记，来自同一处，所以不会一个写「在线」、另一个写「本地 Ollama」。

- **本地**：Ollama 的 OpenAI 兼容接口。默认地址 `http://127.0.0.1:11434/v1`。模型名在设置里填，例如 `qwen2.5:7b`。本机找不到 `ollama` 时，设置和浮层给出安装步骤（安装、`ollama serve`、`ollama pull`），不会崩溃。
- **在线**：设置里选择供应商并填写 API Key，点击「获取模型」后从供应商的 `/models` 接口读取模型列表。当前内置 OpenAI、DeepSeek、Kimi、智谱 GLM、通义千问、硅基流动和 OpenRouter，也保留自定义 OpenAI 兼容接口。

如果安装并运行了 Magpie，可以选择「Magpie（本机网关）」。Silta 会从默认的 `http://127.0.0.1:3425/v1` 获取 Magpie 已配置的模型，不需要再次填写各供应商的 Key。Magpie 仍负责供应商协议和密钥管理，Silta 只调用它的本机 OpenAI 兼容网关。

选了本地就留在本地。Ollama 没启动，或模型加载失败，浮层显示错误，**不会**改去调在线接口。内部日志因此不会在本地失败时被送出这台机器。

密钥只写在本机配置里，文件权限是 `0600`：

`~/Library/Application Support/Silta/config.json`

不要把密钥写进地址栏。请求正文不会写进日志。

## 剪贴板

带 `org.nspasteboard.ConcealedType` 标记的内容（1Password 等密码管理器会打这个标记）不会被翻译，也不会记下来。模拟 ⌘C 时如果剪贴板变成这种隐藏内容，会把按下快捷键之前的剪贴板放回去。

翻译成功时不恢复旧剪贴板：刚选中的英文要留在剪贴板上。

没有常驻轮询。只有快捷键已经按下、而且辅助功能没有直接给出选区时，才会在大约三分之一秒内看几次 `NSPasteboard` 的 `changeCount`，确认 ⌘C 已经落地。

## 在 Linux 上运行

这一包用来核对浮层、短选区和长选区的版式、菜单栏和浮层上的模式标记，以及本地模式失败时不会改走在线接口。它不从其他应用里取选区，不模拟按键，也不识别 macOS 的隐藏剪贴板标记。

需要 GTK 3。托盘图标还需要 Ayatana AppIndicator。不需要 WebKit。Debian / Ubuntu：

```bash
sudo apt install libgtk-3-0 libayatana-appindicator3-1
```

在 `desktop/` 里打包（MyGo 默认 `CGO_ENABLED=0`）：

```bash
CGO_ENABLED=0 go tool mygo build -platform linux/amd64
cd build/linux-amd64
```

产物在 `build/linux-amd64/`：

- `silta-0.3.1-linux-amd64.tar.gz`：程序、桌面项和图标，附带 `install.sh`
- `silta_0.3.2_amd64.deb`：用系统包安装

不安装、直接跑压缩包里的程序：

```bash
tar -xzf silta-0.3.1-linux-amd64.tar.gz
./silta
```

装到当前用户（不需要 root），命令在 `~/.local/bin/silta`：

```bash
sh install.sh silta-0.3.1-linux-amd64.tar.gz
silta
```

或者：

```bash
sudo apt install ./silta_0.3.2_amd64.deb
silta
```

配置文件在 `$XDG_CONFIG_HOME/Silta/config.json`，没设 `XDG_CONFIG_HOME` 时就是 `~/.config/Silta/config.json`。权限 `0600`。和 macOS 是同一个格式。

用法：先在别的程序里复制英文（Ctrl+C），再按快捷键。默认 `Option+Cmd+T`，在 Linux 上是 **Alt+Super+T**。桌面如果占用了这个组合，用托盘菜单打开「设置…」，改成例如 `Ctrl+Shift+T`，保存。X11 下快捷键由程序自己抓住。Wayland 下往往要先装好桌面项，并由桌面确认快捷键，抓不到时用托盘菜单。

本地模式仍是默认。没填模型、本机没有 Ollama，或模型加载失败时，浮层显示错误，不会请求在线地址。在线模式要在设置里自己填地址、模型和密钥。

托盘上的「本地 / 在线」和浮层右上角是同一个标记。

## 这一版没有的

截图和 OCR、插件、PopClip、Raycast、历史和收藏。Linux 上没有辅助功能取词，也没有 macOS 那种不抢焦点的保证。
