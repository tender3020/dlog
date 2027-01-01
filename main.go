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
	if len(args) > 0 && isHelp(args[0]) {
		printFilterHelp()
		return 0
	}

	kind := ""
	path := ""
	if len(args) > 0 {
		kind = strings.ToLower(args[0])
	}
	rest := args
	if kind == "ba" || kind == "battery" || kind == "bat" || kind == "wf" || kind == "flow" || kind == "st" || kind == "sta" || kind == "station" || kind == "wlan" || kind == "wifi" || kind == "clean" {
		rest = args[1:]
	} else if kind != "" && looksLikePath(args[0]) {
		kind = "wf"
		rest = args
	} else if kind == "" {
		kind = "wf"
	}

	for _, a := range rest {
		if isHelp(a) {
			printFilterHelp()
			return 0
		}
		if path == "" {
			path = a
		}
	}

	switch kind {
	case "wf", "flow":
		root, err := findLogRoot(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "找不到日志目录。请在日志目录运行，或执行: dlog f <路径>\n")
			return 1
		}
		if err := printWorkflow(root); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		return 0
	case "st", "sta", "station":
		root, err := findLogRoot(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "找不到日志目录。请在日志目录运行，或执行: dlog f st <路径>\n")
			return 1
		}
		if err := printStation(root); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		return 0
	case "wlan", "wifi":
		root, err := findLogRoot(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "找不到日志目录。请在日志目录运行，或执行: dlog f wlan <路径>\n")
			return 1
		}
		if err := printWlan(root); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		return 0
	case "clean":
		root, err := findLogRoot(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "找不到日志目录。请在日志目录运行，或执行: dlog f clean <路径>\n")
			return 1
		}
		if err := printClean(root); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		return 0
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

func looksLikePath(s string) bool {
	if s == "." || s == ".." {
		return true
	}
	if strings.ContainsAny(s, `/\`) {
		return true
	}
	_, err := os.Stat(s)
	return err == nil
}

func isHelp(s string) bool {
	switch s {
	case "-h", "--help", "-help", "help":
		return true
	default:
		return false
	}
}
