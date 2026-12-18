// Package ollama notices whether the Ollama application is installed.
// A missing install is a setup message, not a crash and not a switch
// to the online API.
package ollama

import (
	"os"
	"os/exec"
	"runtime"
)

// Guide is the short setup note shown when local mode is on and the
// Ollama binary cannot be found.
const Guide = `没有找到本机的 Ollama。
1. 从 https://ollama.com/download 安装
2. 打开 Ollama，或在终端运行 ollama serve
3. 拉取一个模型，例如 ollama pull qwen2.5:7b
4. 在设置里填写这个模型名

Silta 会留在本地模式，不会改用在线接口。`

// Find looks for the ollama binary on PATH and in the usual macOS locations.
func Find() (string, bool) {
	return find(exec.LookPath, fileExists)
}

func find(look func(string) (string, error), exists func(string) bool) (string, bool) {
	if path, err := look("ollama"); err == nil && path != "" {
		return path, true
	}
	for _, path := range candidates() {
		if exists(path) {
			return path, true
		}
	}
	return "", false
}

func candidates() []string {
	list := []string{
		"/opt/homebrew/bin/ollama",
		"/usr/local/bin/ollama",
		"/Applications/Ollama.app/Contents/Resources/ollama",
		"/Applications/Ollama.app/Contents/MacOS/Ollama",
	}
	if runtime.GOOS == "windows" {
		list = append(list, `C:\Users\Public\Ollama\ollama.exe`)
	}
	return list
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
