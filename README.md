# Silta

macOS 菜单栏翻译。名字在芬兰语里是「桥」。这一版给徐泽鹏在自己的 Mac 上试。

应用在 [`desktop/`](desktop/)。用 [MyGo](https://github.com/egoist/mygo) 写，纯 Go，`CGO_ENABLED=0` 可以编译。网页原型在另一个 pull request 里，这个分支没有改它。

云端环境能交叉编译 Darwin 的 arm64 和 amd64，但没有 macOS 界面，所以浮层需要你在本机点一遍。安装、运行和配置写在 [desktop/README.md](desktop/README.md)。
