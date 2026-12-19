# Silta

macOS 菜单栏翻译与智能命名。名字在芬兰语里是「桥」。这一版给徐泽鹏在自己的 Mac 上试。

[开发计划](PLAN.md) · [智能命名实施与验收](desktop/NAMING.md)

应用在 [`desktop/`](desktop/)。用 [MyGo](https://github.com/egoist/mygo) 写，纯 Go，`CGO_ENABLED=0` 可以编译。网页原型在另一个 pull request 里，这个分支没有改它。

macOS 的安装和运行写在 [desktop/README.md](desktop/README.md)。同一篇里也有 Linux 包：`desktop/build/linux-amd64/silta-0.2.0-linux-amd64.tar.gz`，解压后运行 `./silta`。Linux 上先复制文字再按快捷键，不从其他应用里取选区。
