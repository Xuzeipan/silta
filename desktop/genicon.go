//go:build ignore

package main

import "os"

func main() {
	if err := os.MkdirAll("resources", 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile("resources/icon.png", appIconPNG(), 0o644); err != nil {
		panic(err)
	}
}
