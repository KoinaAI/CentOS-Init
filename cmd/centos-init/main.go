// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/KoinaAI/CentOS-Init/internal/engine"
	"github.com/KoinaAI/CentOS-Init/internal/ui"
	"github.com/charmbracelet/x/term"
)

var version = "dev"
var commit = "local"

func main() {
	dry := flag.Bool("dry-run", false, "预演初始化计划，仅检查参数")
	info := flag.Bool("version", false, "显示版本、架构和提交")
	flag.Parse()
	if *info {
		fmt.Printf("CentOS Init %s  %s/%s  %s\n", version, runtime.GOOS, runtime.GOARCH, commit)
		return
	}
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if !*dry {
		if err := engine.CheckHost(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		fmt.Fprintln(os.Stderr, "请在交互终端中运行，远程连接可使用 ssh -t")
		os.Exit(1)
	}
	if err := ui.Run(version, *dry); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
