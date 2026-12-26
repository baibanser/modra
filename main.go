package main

import (
	"log/slog"
	"os"

	"github.com/baibanser/modra/bootstrap"
)

func main() {
	if err := bootstrap.Execute(); err != nil {
		slog.Error("应用执行失败", "err", err)
		os.Exit(1)
	}
}
