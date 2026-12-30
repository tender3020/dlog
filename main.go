package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	enableUTF8Console()
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 || isHelp(args[0]) {
		printHelp()
		return 0
	}

	switch args[0] {
	case "f", "filter":
		return runFilter(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", args[0])
		printHelp()
		return 2
	}
}

func runFilter(args []string) int {
	if len(args) == 0 || isHelp(args[0]) {
		printFilterHelp()
		return 0
	}

	kind := strings.ToLower(args[0])
	path := ""
	for _, a := range args[1:] {
		if isHelp(a) {
			printFilterHelp()
			return 0
		}
		if path == "" {
			path = a
		}
	}

	switch kind {
	case "ba", "battery", "bat":
		root, err := findLogRoot(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "找不到日志目录。请在日志目录运行，或执行: dlog f ba <路径>\n")
			return 1
		}
		if err := printBattery(root); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintf(os.Stderr, "未知过滤类型: %s\n\n", args[0])
		printFilterHelp()
		return 2
	}
}

func isHelp(s string) bool {
	switch s {
	case "-h", "--help", "-help", "help":
		return true
	default:
		return false
	}
}
