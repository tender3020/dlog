package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type socSample struct {
	When    time.Time
	SOC     int
	Session string
}

type cleanTaskWindow struct {
	Start   time.Time
	End     time.Time
	Session string
	Source  string
	Fan     string
	Water   string
	Mop     string
}

type appStartMark struct {
	When    time.Time
	Session string
	Source  string
	Fan     string
	Water   string
	Mop     string
}

func printTaskBatteryStats(root string, battery []batterySample) {
	tasks := loadCleanTaskWindows(root)
	if len(tasks) == 0 {
		return
	}
	socs := loadSOCTimeline(root, battery)
	fmt.Printf("%s\n", paint(ansiBold, "任务耗电与满电续航"))
	fmt.Printf("%s\n", paint(ansiDim, "按每次清洁任务开始到结束统计清洁时间、耗电量和当时参数下的满电续航。"))
	if legend := batteryColorLegend(); legend != "" {
		fmt.Println(legend)
	}
	fmt.Println()
	for i, task := range tasks {
		printOneTaskBattery(i+1, task, socs, battery)
	}
	fmt.Println()
}

func printOneTaskBattery(idx int, task cleanTaskWindow, socs []socSample, battery []batterySample) {
	dur := task.End.Sub(task.Start)
	startSOC, startOK := nearestSOC(socs, task.Start)
	endSOC, endOK := nearestSOC(socs, task.End)
	mah, wh, hasEnergy := integrateTaskEnergy(battery, task.Start, task.End)

	fmt.Printf("%s  %s -> %s\n",
		paint(ansiBrightCyan, fmt.Sprintf("任务%d", idx)),
		paint(ansiWhite, formatWhen(task.Start)),
		paint(ansiWhite, formatWhen(task.End)),
	)
	if task.Session != "" {
		fmt.Printf("  %s %s\n", paint(ansiDim, "会话:"), paint(ansiCyan, task.Session))
	}
	if task.Source != "" {
		fmt.Printf("  %s %s\n", paint(ansiDim, "触发:"), paint(ansiBrightCyan, task.Source))
	}
	if task.Fan != "" || task.Water != "" || task.Mop != "" {
		fmt.Printf("  %s %s  %s  %s\n",
			paint(ansiDim, "清洁参数:"),
			paint(ansiYellow, "风力="+fanPowerName(task.Fan)),
			paint(ansiBrightGreen, "出水量="+waterModeName(task.Water)),
			paint(ansiCyan, "拖布="+mopModeName(task.Mop)),
		)
	}
	fmt.Printf("  %s %s\n", paint(ansiDim, "清洁时间:"), paint(ansiGreen, formatDurationCN(dur)))
	if startOK && endOK {
		drop := startSOC - endSOC
		fmt.Printf("  %s %s -> %s\n",
			paint(ansiDim, "电量:"),
			paint(colorForSOC(startSOC), fmt.Sprintf("%d%%", startSOC)),
			paint(colorForSOC(endSOC), fmt.Sprintf("%d%%", endSOC)),
		)
		if drop > 0 {
			energy := fmt.Sprintf("%d%%", drop)
			if hasEnergy {
				energy += fmt.Sprintf("  %.0fmAh  %.2fWh", mah, wh)
			}
			fmt.Printf("  %s %s\n", paint(ansiDim, "耗电量:"), paint(ansiBrightYellow, energy))
			full := time.Duration(float64(dur) * 100.0 / float64(drop))
			fmt.Printf("  %s %s  %s\n",
				paint(ansiDim, "满电续航:"),
				paint(ansiMagenta, formatDurationCN(full)),
				paint(ansiDim, "(按本次清洁参数和耗电速率，从100%估算到0%)"),
			)
		} else {
			fmt.Printf("  %s\n", paint(ansiBrightYellow, "耗电量: 本次任务电量没有下降，无法估算满电续航"))
		}
	} else {
		fmt.Printf("  %s\n", paint(ansiBrightYellow, "耗电量: 任务起止附近没有找到电量采样"))
	}
	fmt.Println()
}

func loadCleanTaskWindows(root string) []cleanTaskWindow {
	files := collectCleanFiles(root)
	begins := loadFlagTimes(files, "flag_cleanbegin.log")
	ends := loadFlagTimes(files, "flag_cleanend.log")
	starts := loadAppStarts(files)
	records := loadCleanRecordWindows(files)

	windows := pairTaskWindows(begins, ends)
	if len(windows) == 0 {
		windows = records
	}
	for i := range windows {
		attachTaskParams(&windows[i], starts)
	}
	sort.Slice(windows, func(i, j int) bool { return windows[i].Start.Before(windows[j].Start) })
	return windows
}

func loadFlagTimes(files []string, name string) []cleanTaskWindow {
	out := make([]cleanTaskWindow, 0)
	for _, path := range files {
		if strings.ToLower(filepath.Base(path)) != name {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		session := sessionFromPath(path)
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if m := mergeRE.FindStringSubmatch(line); m != nil {
				session = shortSession(m[1])
				continue
			}
			if !unixStampRE.MatchString(line) {
				continue
			}
			ts, err := strconv.ParseInt(line, 10, 64)
			if err != nil {
				continue
			}
			out = append(out, cleanTaskWindow{Start: unixLogTime(ts), Session: session})
		}
		f.Close()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out
}

func pairTaskWindows(begins, ends []cleanTaskWindow) []cleanTaskWindow {
	out := make([]cleanTaskWindow, 0, len(begins))
	used := make([]bool, len(ends))
	for _, begin := range begins {
		best := -1
		for i, end := range ends {
			if used[i] || !end.Start.After(begin.Start) {
				continue
			}
			if best < 0 || end.Start.Before(ends[best].Start) {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		used[best] = true
		session := begin.Session
		if session == "" {
			session = ends[best].Session
		}
		out = append(out, cleanTaskWindow{
			Start:   begin.Start,
			End:     ends[best].Start,
			Session: session,
		})
	}
	return out
}

func loadAppStarts(files []string) []appStartMark {
	out := make([]appStartMark, 0)
	for _, path := range files {
		base := strings.ToLower(filepath.Base(path))
		if !strings.HasPrefix(base, "app_proxy") {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		clk := clockState{session: sessionFromPath(path)}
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
			m := appStartRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			boot, hasBoot := parseBootMS(line)
			out = append(out, appStartMark{
				When:    clk.when(boot, hasBoot),
				Session: clk.session,
				Source:  cleanSourceName(m[1]),
				Fan:     m[2],
				Water:   m[3],
				Mop:     m[4],
			})
		}
		f.Close()
	}
	return out
}

func loadCleanRecordWindows(files []string) []cleanTaskWindow {
	out := make([]cleanTaskWindow, 0)
	seen := map[string]bool{}
	for _, path := range files {
		base := strings.ToLower(filepath.Base(path))
		if !strings.HasPrefix(base, "app_proxy") {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		session := sessionFromPath(path)
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if m := mergeRE.FindStringSubmatch(line); m != nil {
				session = shortSession(m[1])
				continue
			}
			m := cleanRecordRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			begin, err1 := strconv.ParseInt(m[1], 10, 64)
			end, err2 := strconv.ParseInt(m[2], 10, 64)
			if err1 != nil || err2 != nil || end <= begin {
				continue
			}
			key := m[1] + "|" + m[2]
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, cleanTaskWindow{
				Start:   unixLogTime(begin),
				End:     unixLogTime(end),
				Session: session,
			})
		}
		f.Close()
	}
	return out
}

func attachTaskParams(task *cleanTaskWindow, starts []appStartMark) {
	best := -1
	for i, start := range starts {
		if start.When.IsZero() {
			continue
		}
		delta := task.Start.Sub(start.When)
		if delta < -2*time.Minute || delta > 10*time.Minute {
			continue
		}
		if best < 0 || start.When.After(starts[best].When) {
			best = i
		}
	}
	if best < 0 {
		return
	}
	task.Source = starts[best].Source
	task.Fan = starts[best].Fan
	task.Water = starts[best].Water
	task.Mop = starts[best].Mop
	if task.Session == "" {
		task.Session = starts[best].Session
	}
}

func loadSOCTimeline(root string, battery []batterySample) []socSample {
	files := collectBatteryFiles(root)
	riot := parseSOCFiles(filterFiles(files, "rriot_normal"))
	if len(riot) > 0 {
		return riot
	}
	out := make([]socSample, 0, len(battery))
	for _, s := range battery {
		if s.When.IsZero() {
			continue
		}
		out = append(out, socSample{When: s.When, SOC: s.SOC, Session: s.Session})
	}
	return out
}

func parseSOCFiles(files []string) []socSample {
	out := make([]socSample, 0, 256)
	for _, path := range files {
		out = append(out, parseSOCFile(path)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].When.Before(out[j].When) })
	return out
}

func parseSOCFile(path string) []socSample {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	clk := clockState{session: sessionFromPath(path)}
	out := make([]socSample, 0, 128)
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
		m := riotBatRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		boot, hasBoot := parseBootMS(line)
		when := clk.when(boot, hasBoot)
		if when.IsZero() {
			continue
		}
		out = append(out, socSample{When: when, SOC: atoi(m[1]), Session: clk.session})
	}
	return out
}

func nearestSOC(samples []socSample, when time.Time) (int, bool) {
	if len(samples) == 0 || when.IsZero() {
		return 0, false
	}
	best := -1
	var bestDelta time.Duration
	for i, s := range samples {
		if s.When.IsZero() {
			continue
		}
		delta := s.When.Sub(when)
		if delta < 0 {
			delta = -delta
		}
		if best < 0 || delta < bestDelta {
			best = i
			bestDelta = delta
		}
	}
	if best < 0 || bestDelta > 15*time.Minute {
		return 0, false
	}
	return samples[best].SOC, true
}

func integrateTaskEnergy(samples []batterySample, start, end time.Time) (float64, float64, bool) {
	in := make([]batterySample, 0)
	for _, s := range samples {
		if !s.HasVI || s.When.IsZero() {
			continue
		}
		if s.When.Before(start) || s.When.After(end) {
			continue
		}
		in = append(in, s)
	}
	if len(in) < 2 {
		return 0, 0, false
	}
	var mah, wh float64
	for i := 1; i < len(in); i++ {
		dt := in[i].When.Sub(in[i-1].When).Seconds()
		if dt <= 0 || dt > 600 {
			continue
		}
		curr := float64(in[i-1].CurrMA)
		if curr < 0 {
			curr = -curr
		}
		volt := float64(in[i-1].VoltMV) / 1000.0
		mah += curr * dt / 3600.0
		wh += volt * curr / 1000.0 * dt / 3600.0
	}
	return mah, wh, mah > 0
}

func formatWhen(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02 15:04:05")
}

func formatDurationCN(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	sec := int(d.Round(time.Second).Seconds())
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case h > 0:
		return fmt.Sprintf("%d小时%d分%d秒", h, m, s)
	case m > 0:
		return fmt.Sprintf("%d分%d秒", m, s)
	default:
		return fmt.Sprintf("%d秒", s)
	}
}
