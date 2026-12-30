package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	mergeRE   = regexp.MustCompile(`========== MERGE ([^\s|]+)`)
	headerRE  = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2})\s+(\d+)\s+`)
	lineRE    = regexp.MustCompile(`^(\d+),\s*(\d+)\s+`)
	decodedRE = regexp.MustCompile(`bat soc:(-?\d+),\s*vol:(-?\d+),\s*I:(-?\d+),\s*chrg status:(-?\d+)`)
	encodedRE = regexp.MustCompile(`#27831` + "`" + `(-?\d+)` + "`" + `(-?\d+)` + "`" + `(-?\d+)` + "`" + `(-?\d+)`)
	riotBatRE = regexp.MustCompile(`"battery"\s*:\s*(\d+)`)
	riotChgRE = regexp.MustCompile(`"charge_status"\s*:\s*(-?\d+)`)
	eventRE   = regexp.MustCompile(`(?:#7730` + "`" + `|battery information \()(\d+)`)
	sessionRE = regexp.MustCompile(`^(\d{6})\.`)
)

type batterySample struct {
	Time    string
	Session string
	SOC     int
	VoltMV  int
	CurrMA  int
	Charge  int
	HasVI   bool
	Source  string
}

type clockState struct {
	wall    time.Time
	bootMS  int64
	ready   bool
	session string
}

func printBattery(root string) error {
	files := collectBatteryFiles(root)
	if len(files) == 0 {
		return fmt.Errorf("在 %s 里没有找到电池相关日志", root)
	}

	primary := filterFiles(files, "rrldr_server")
	samples := parseFiles(primary)
	if len(samples) == 0 {
		samples = parseFiles(filterFiles(files, "rriot_normal"))
	}
	if len(samples) == 0 {
		samples = parseFiles(filterFiles(files, "eventtask"))
	}
	if len(samples) == 0 {
		return fmt.Errorf("找到了日志文件，但没有解析到电池数据")
	}

	samples = collapseSame(samples)
	printBatteryTable(root, samples)
	return nil
}

func filterFiles(files []string, key string) []string {
	out := make([]string, 0)
	for _, f := range files {
		if strings.Contains(strings.ToLower(filepath.Base(f)), key) {
			out = append(out, f)
		}
	}
	return out
}

func parseFiles(files []string) []batterySample {
	var all []batterySample
	for _, path := range files {
		all = append(all, parseBatteryFile(path)...)
	}
	return all
}

func parseBatteryFile(path string) []batterySample {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	base := strings.ToLower(filepath.Base(path))
	session := sessionFromPath(path)
	clk := clockState{session: session}
	out := make([]batterySample, 0, 256)

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := mergeRE.FindStringSubmatch(line); m != nil {
			clk.session = shortSession(m[1])
			clk.ready = false
			continue
		}
		if m := headerRE.FindStringSubmatch(line); m != nil {
			if t, err := time.ParseInLocation("2006/01/02 15:04:05", m[1], time.Local); err == nil {
				boot, _ := strconv.ParseInt(m[2], 10, 64)
				clk.wall = t
				clk.bootMS = boot
				clk.ready = true
			}
			continue
		}

		bootMS, hasBoot := parseBootMS(line)
		sample, ok := parseBatteryLine(base, line)
		if !ok {
			continue
		}
		sample.Session = clk.session
		sample.Source = filepath.Base(path)
		if hasBoot {
			sample.Time = clk.label(bootMS)
		} else if clk.ready {
			sample.Time = clk.wall.Format("2006-01-02 15:04:05")
		} else {
			sample.Time = "-"
		}
		out = append(out, sample)
	}
	return out
}

func parseBatteryLine(base, line string) (batterySample, bool) {
	if strings.Contains(base, "rrldr_server") || strings.Contains(line, "ProcessBatteryInfo") || strings.Contains(line, "bat soc:") {
		if m := decodedRE.FindStringSubmatch(line); m != nil {
			return batterySample{
				SOC:    atoi(m[1]),
				VoltMV: atoi(m[2]),
				CurrMA: atoi(m[3]),
				Charge: atoi(m[4]),
				HasVI:  true,
			}, true
		}
		if m := encodedRE.FindStringSubmatch(line); m != nil {
			return batterySample{
				SOC:    atoi(m[1]),
				VoltMV: atoi(m[2]),
				CurrMA: atoi(m[3]),
				Charge: atoi(m[4]),
				HasVI:  true,
			}, true
		}
	}
	if strings.Contains(base, "rriot") {
		if m := riotBatRE.FindStringSubmatch(line); m != nil {
			s := batterySample{SOC: atoi(m[1]), Charge: -1}
			if c := riotChgRE.FindStringSubmatch(line); c != nil {
				s.Charge = atoi(c[1])
			}
			return s, true
		}
	}
	if strings.Contains(base, "eventtask") {
		if m := eventRE.FindStringSubmatch(line); m != nil {
			return batterySample{SOC: atoi(m[1]), Charge: -1}, true
		}
	}
	return batterySample{}, false
}

func parseBootMS(line string) (int64, bool) {
	m := lineRE.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseInt(m[2], 10, 64)
	return v, err == nil
}

func (c clockState) label(bootMS int64) string {
	if !c.ready {
		return fmt.Sprintf("T+%dms", bootMS)
	}
	delta := time.Duration(bootMS-c.bootMS) * time.Millisecond
	return c.wall.Add(delta).Format("2006-01-02 15:04:05")
}

func sessionFromPath(path string) string {
	dir := filepath.Base(filepath.Dir(path))
	if dir == "logs" {
		dir = filepath.Base(filepath.Dir(filepath.Dir(path)))
	}
	return shortSession(dir)
}

func shortSession(name string) string {
	if m := sessionRE.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	if len(name) > 18 {
		return name[:18]
	}
	if name == "" {
		return "-"
	}
	return name
}

func collapseSame(in []batterySample) []batterySample {
	if len(in) == 0 {
		return in
	}
	out := make([]batterySample, 0, len(in))
	prev := in[0]
	out = append(out, prev)
	for _, cur := range in[1:] {
		if sameSample(prev, cur) {
			continue
		}
		out = append(out, cur)
		prev = cur
	}
	return out
}

func sameSample(a, b batterySample) bool {
	return a.SOC == b.SOC && a.VoltMV == b.VoltMV && a.CurrMA == b.CurrMA && a.Charge == b.Charge && a.Session == b.Session
}

func printBatteryTable(root string, samples []batterySample) {
	fmt.Printf("电池数据\n")
	fmt.Printf("日志目录: %s\n", root)
	fmt.Printf("采样条数: %d\n\n", len(samples))
	fmt.Printf("%-19s  %-8s  %5s  %8s  %8s  %6s\n", "时间", "会话", "SOC", "电压", "电流", "充电")
	fmt.Printf("%s\n", strings.Repeat("-", 68))

	minSOC, maxSOC := samples[0].SOC, samples[0].SOC
	for _, s := range samples {
		if s.SOC < minSOC {
			minSOC = s.SOC
		}
		if s.SOC > maxSOC {
			maxSOC = s.SOC
		}
		volt := "-"
		curr := "-"
		chg := "-"
		if s.HasVI {
			volt = fmt.Sprintf("%.3fV", float64(s.VoltMV)/1000.0)
			curr = fmt.Sprintf("%dmA", s.CurrMA)
		}
		if s.Charge >= 0 {
			chg = strconv.Itoa(s.Charge)
		}
		fmt.Printf("%-19s  %-8s  %4d%%  %8s  %8s  %6s\n", s.Time, s.Session, s.SOC, volt, curr, chg)
	}

	first, last := samples[0], samples[len(samples)-1]
	fmt.Printf("\n摘要: 起始 %d%%  结束 %d%%  最低 %d%%  最高 %d%%\n", first.SOC, last.SOC, minSOC, maxSOC)
}

func atoi(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}
