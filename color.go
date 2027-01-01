package main

import (
	"os"
	"strings"
)

const (
	ansiReset        = "\033[0m"
	ansiBold         = "\033[1m"
	ansiDim          = "\033[2m"
	ansiRed          = "\033[31m"
	ansiGreen        = "\033[32m"
	ansiYellow       = "\033[33m"
	ansiBlue         = "\033[34m"
	ansiMagenta      = "\033[35m"
	ansiCyan         = "\033[36m"
	ansiWhite        = "\033[37m"
	ansiBrightRed    = "\033[91m"
	ansiBrightGreen  = "\033[92m"
	ansiBrightYellow = "\033[93m"
	ansiBrightBlue   = "\033[94m"
	ansiBrightCyan   = "\033[96m"
	ansiBrightWhite  = "\033[97m"
)

func colorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if force := os.Getenv("FORCE_COLOR"); force != "" && force != "0" {
		return true
	}
	if os.Getenv("CLICOLOR_FORCE") != "" && os.Getenv("CLICOLOR_FORCE") != "0" {
		return true
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func paint(code, text string) string {
	if !colorEnabled() || code == "" {
		return text
	}
	return code + text + ansiReset
}

func colorForEvent(e flowEvent) string {
	switch e.Kind {
	case "报错":
		return ansiBrightRed
	case "传感器":
		return ansiBrightYellow
	case "洗布":
		return ansiGreen
	case "泵体":
		return ansiBrightGreen
	case "充电":
		return ansiBrightBlue
	case "断开充电":
		return ansiYellow
	case "清扫":
		return ansiCyan
	case "导航":
		return ansiBrightCyan
	case "烘干":
		return ansiMagenta
	case "状态":
		return colorForStateText(e.Text)
	default:
		return ansiWhite
	}
}

func colorForStateText(text string) string {
	dest := text
	if i := strings.LastIndex(text, "->"); i >= 0 {
		dest = strings.TrimSpace(text[i+2:])
	}
	switch {
	case strings.Contains(dest, "故障"):
		return ansiBrightRed
	case strings.Contains(dest, "暂停"):
		return ansiBrightYellow
	case strings.Contains(dest, "休眠"):
		return ansiDim
	case strings.Contains(dest, "洗布"), strings.Contains(dest, "基站工作"):
		return ansiGreen
	case strings.Contains(dest, "清扫"):
		return ansiCyan
	case strings.Contains(dest, "充电"):
		return ansiBrightBlue
	case strings.Contains(dest, "回洗"), strings.Contains(dest, "回基站"), strings.Contains(dest, "对桩"):
		return ansiBlue
	case strings.Contains(dest, "空闲"):
		return ansiWhite
	case strings.Contains(dest, "开机"):
		return ansiBrightWhite
	default:
		return ansiWhite
	}
}

func colorForSOC(soc int) string {
	switch {
	case soc <= 20:
		return ansiBrightRed
	case soc <= 40:
		return ansiBrightYellow
	case soc <= 70:
		return ansiYellow
	default:
		return ansiBrightGreen
	}
}

func batteryColorLegend() string {
	if !colorEnabled() {
		return ""
	}
	parts := []string{
		paint(ansiBrightCyan, "任务"),
		paint(ansiCyan, "参数"),
		paint(ansiGreen, "清洁时间"),
		paint(ansiBrightYellow, "耗电"),
		paint(ansiBrightGreen, "高电量"),
		paint(ansiYellow, "中电量"),
		paint(ansiBrightRed, "低电量"),
		paint(ansiBrightBlue, "充电"),
		paint(ansiMagenta, "满电续航"),
	}
	return "颜色: " + strings.Join(parts, "  ")
}

func colorLegend() string {
	if !colorEnabled() {
		return ""
	}
	parts := []string{
		paint(ansiBrightRed, "报错"),
		paint(ansiBrightYellow, "传感器"),
		paint(ansiGreen, "洗布"),
		paint(ansiBrightGreen, "泵体"),
		paint(ansiBrightBlue, "充电"),
		paint(ansiYellow, "断开充电"),
		paint(ansiCyan, "清扫"),
		paint(ansiBrightCyan, "导航"),
		paint(ansiMagenta, "烘干"),
		paint(ansiWhite, "空闲"),
		paint(ansiDim, "休眠"),
	}
	return "颜色: " + strings.Join(parts, "  ")
}
