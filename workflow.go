package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	navHeaderRE   = regexp.MustCompile(`::\s+(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2})\s+(\d+)`)
	flowBootRE    = regexp.MustCompile(`^\s*(\d+),\s*(\d+)\s+`)
	stateChangeRE = regexp.MustCompile(`offlinemap old state = (\d+),\s+new state = (\d+)`)
	washPhaseRE   = regexp.MustCompile(`WashPhase=(\d+)`)
	dryStatusRE   = regexp.MustCompile(`DryStatus=(\d+)`)
	dockErrorRE   = regexp.MustCompile(`DockError=(\d+)`)
	pumpRE        = regexp.MustCompile(`MCU LOG: \d+:Pump:\s*(-?\d+)`)
	waterPumpEnRE = regexp.MustCompile(`Waterpump (Enable|Disable)`)
	washPearlRE   = regexp.MustCompile(`pearl phase:\s*(-?\d+)`)
	dryTowelRE    = regexp.MustCompile(`drying towel:\s*(-?\d+)`)
	dryMotorRE    = regexp.MustCompile(`dry motor abnormal:\s*(-?\d+)`)
	chargeCmdRE   = regexp.MustCompile(`Send (start|stop) charging cmd to MCU`)
	chgStartRE    = regexp.MustCompile(`bms:stam CHG start`)
	navChangeRE   = regexp.MustCompile(`NavCore::ChangeState:.*current: ([^,]+), next: ([^.]+)\. new: (.+)$`)
	navResultRE   = regexp.MustCompile(`ProcessResult:.*Type:\s*([^,]+),\s*Error code:\s*(\S+)`)
	navCleanRE    = regexp.MustCompile(`NavCore::Main:.*Clean start`)
	chargeNavRE   = regexp.MustCompile(`Charging status is changed from (0x[0-9a-fA-F]+) to (0x[0-9a-fA-F]+)`)
	dropCliffRE   = regexp.MustCompile(`Drop: Left: (\d+), Right: (\d+), Cliff: BackLeft: (\d+), Left: (\d+), FrontLeft: (\d+), FrontRight: (\d+), Right: (\d+), BackRight: (\d+), BackMid: (\d+)`)
)

type flowEvent struct {
	When    time.Time
	Boot    int64
	Session string
	Kind    string
	Text    string
}

type flowClock struct {
	wall    time.Time
	bootMS  int64
	ready   bool
	session string
}

func printWorkflow(root string) error {
	files := collectWorkflowFiles(root)
	if len(files) == 0 {
		return fmt.Errorf("在 %s 里没有找到工作流相关日志", root)
	}

	events := make([]flowEvent, 0, 1024)
	for _, path := range files {
		events = append(events, parseWorkflowFile(path)...)
	}
	if len(events) == 0 {
		return fmt.Errorf("找到了日志文件，但没有解析到工作流事件")
	}

	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].When.Equal(events[j].When) {
			return events[i].When.Before(events[j].When)
		}
		if events[i].Boot != events[j].Boot {
			return events[i].Boot < events[j].Boot
		}
		return events[i].Kind < events[j].Kind
	})
	events = collapseFlowEvents(events)

	fmt.Printf("%s\n", paint(ansiBold, "工作流日志"))
	fmt.Printf("日志目录: %s\n", root)
	fmt.Printf("事件条数: %d\n", len(events))
	if legend := colorLegend(); legend != "" {
		fmt.Println(legend)
	}
	fmt.Println()
	fmt.Printf("%-19s  %-6s  %-8s  %s\n", "时间", "会话", "类型", "内容")
	fmt.Printf("%s\n", strings.Repeat("-", 96))
	for _, e := range events {
		ts := "-"
		if !e.When.IsZero() {
			ts = e.When.Format("2006-01-02 15:04:05")
		}
		line := fmt.Sprintf("%-19s  %-6s  %-8s  %s", ts, e.Session, e.Kind, e.Text)
		fmt.Println(paint(colorForEvent(e), line))
	}
	return nil
}

func parseWorkflowFile(path string) []flowEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	base := strings.ToLower(filepath.Base(path))
	clk := flowClock{session: sessionFromPath(path)}
	out := make([]flowEvent, 0, 256)

	var lastState = -1
	var lastWash = -1
	var lastDry = -1
	var lastDockErr = -1
	var lastPump = -9999
	var lastPearl = -1
	var lastDryTowel = -1
	var lastPumpPrint time.Time
	var lastPumpWork time.Time
	var pumpOn bool
	lastSensorAt := map[string]time.Time{}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := mergeRE.FindStringSubmatch(line); m != nil {
			clk.session = shortSession(m[1])
			clk.ready = false
			lastState, lastWash, lastDry, lastDockErr = -1, -1, -1, -1
			lastPump, lastPearl, lastDryTowel = -9999, -1, -1
			lastPumpPrint, lastPumpWork = time.Time{}, time.Time{}
			pumpOn = false
			lastSensorAt = map[string]time.Time{}
			continue
		}
		if wall, boot, ok := parseLogHeader(line); ok {
			clk.wall = wall
			clk.bootMS = boot
			clk.ready = true
			continue
		}

		boot, hasBoot := parseFlowBootMS(line)
		when := clk.timeOf(boot, hasBoot)
		add := func(kind, text string) {
			out = append(out, flowEvent{
				When:    when,
				Boot:    boot,
				Session: clk.session,
				Kind:    kind,
				Text:    text,
			})
		}

		switch {
		case strings.Contains(base, "app_proxy"):
			if m := stateChangeRE.FindStringSubmatch(line); m != nil {
				old := atoi(m[1])
				neu := atoi(m[2])
				if lastState < 0 {
					add("状态", "当前 "+stateName(neu))
					lastState = neu
				} else if neu != lastState {
					add("状态", fmt.Sprintf("%s -> %s", stateName(old), stateName(neu)))
					if neu == 12 {
						add("报错", "进入故障状态")
					}
					lastState = neu
				}
			}
			if m := washPhaseRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if lastWash < 0 {
					lastWash = v
					if v != 0 {
						add("洗布", fmt.Sprintf("WashPhase=%d (%s)", v, washPhaseName(v)))
					}
				} else if v != lastWash {
					add("洗布", fmt.Sprintf("WashPhase %d -> %d (%s)", lastWash, v, washPhaseName(v)))
					lastWash = v
				}
			}
			if m := dryStatusRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if lastDry >= 0 && v != lastDry {
					if v == 0 {
						add("烘干", "烘干结束")
					} else {
						add("烘干", fmt.Sprintf("开始烘干 DryStatus=%d", v))
					}
				}
				lastDry = v
			}
			if m := dockErrorRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if lastDockErr >= 0 && v != lastDockErr && v != 0 {
					add("报错", fmt.Sprintf("DockError=%d", v))
				}
				lastDockErr = v
			}

		case strings.Contains(base, "rrldr_server"):
			if m := chargeCmdRE.FindStringSubmatch(line); m != nil {
				if m[1] == "start" {
					add("充电", "开始接触充电")
				} else {
					add("断开充电", "停止充电 / 离开充电触点")
				}
			}
			if chgStartRE.MatchString(line) {
				add("充电", "BMS 开始充电")
			}
			if m := waterPumpEnRE.FindStringSubmatch(line); m != nil {
				if m[1] == "Enable" {
					add("泵体", "水泵开启 Waterpump Enable")
				} else {
					add("泵体", "水泵关闭 Waterpump Disable")
				}
			}
			if m := pumpRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if v > 0 {
					lastPumpWork = when
					periodic := v == 100 && !when.IsZero() && (lastPumpPrint.IsZero() || when.Sub(lastPumpPrint) >= 10*time.Second)
					valueChanged := lastPump > 0 && v != lastPump
					if !pumpOn || valueChanged || periodic {
						add("泵体", fmt.Sprintf("Pump=%d", v))
						lastPumpPrint = when
					}
					pumpOn = true
				} else if pumpOn && !when.IsZero() && !lastPumpWork.IsZero() && when.Sub(lastPumpWork) >= 5*time.Second {
					add("泵体", "Pump=0")
					pumpOn = false
					lastPumpPrint = when
				}
				lastPump = v
			}
			if m := washPearlRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if lastPearl < 0 {
					lastPearl = v
					if v != 0 {
						add("洗布", fmt.Sprintf("基站洗布阶段 %d (%s)", v, washPhaseName(v)))
					}
				} else if v != lastPearl {
					add("洗布", fmt.Sprintf("基站洗布阶段 %d -> %d (%s)", lastPearl, v, washPhaseName(v)))
					lastPearl = v
				}
			}
			if m := dryTowelRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if lastDryTowel >= 0 && v != lastDryTowel {
					if v == 0 {
						add("烘干", "基站烘干结束 drying towel=0")
					} else {
						add("烘干", "基站开始烘干 drying towel=1")
					}
				}
				lastDryTowel = v
			}
			if m := dryMotorRE.FindStringSubmatch(line); m != nil && m[1] != "0" {
				add("报错", "烘干电机异常")
			}
			if strings.Contains(line, "[error]") {
				add("报错", compactLog(line))
			}

		case strings.Contains(base, "nav_normal"):
			if navCleanRE.MatchString(line) {
				add("清扫", "开始清洁")
			}
			if m := navChangeRE.FindStringSubmatch(line); m != nil {
				cur := strings.TrimSpace(m[1])
				neu := strings.TrimSpace(m[3])
				if keepNavChange(neu) {
					add("导航", fmt.Sprintf("%s -> %s", cur, neu))
				}
			}
			if m := navResultRE.FindStringSubmatch(line); m != nil {
				typ := strings.TrimSpace(m[1])
				code := strings.TrimSpace(m[2])
				if typ == "Idle" && code == "UserCancalled" {
					break
				}
				kind := "导航"
				if code != "S_OK" && code != "UserCancalled" {
					kind = "报错"
				}
				add(kind, fmt.Sprintf("%s 结果 %s", typ, code))
			}
			if m := chargeNavRE.FindStringSubmatch(line); m != nil {
				add("充电", fmt.Sprintf("导航检测到充电状态 %s -> %s", m[1], m[2]))
			}
			if text, ok := sensorErrorText(line); ok {
				kindKey := sensorKindKey(text)
				if prev, ok := lastSensorAt[kindKey]; ok && !when.IsZero() && when.Sub(prev) < 30*time.Second {
					break
				}
				add("传感器", text)
				lastSensorAt[kindKey] = when
			}
		}
	}
	return out
}

func parseLogHeader(line string) (time.Time, int64, bool) {
	if m := headerRE.FindStringSubmatch(line); m != nil {
		t, err := time.ParseInLocation("2006/01/02 15:04:05", m[1], time.Local)
		if err != nil {
			return time.Time{}, 0, false
		}
		boot, _ := strconv.ParseInt(m[2], 10, 64)
		return t, boot, true
	}
	if m := navHeaderRE.FindStringSubmatch(line); m != nil {
		t, err := time.ParseInLocation("2006/01/02 15:04:05", m[1], time.Local)
		if err != nil {
			return time.Time{}, 0, false
		}
		boot, _ := strconv.ParseInt(m[2], 10, 64)
		return t, boot, true
	}
	return time.Time{}, 0, false
}

func parseFlowBootMS(line string) (int64, bool) {
	m := flowBootRE.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseInt(m[2], 10, 64)
	return v, err == nil
}

func (c flowClock) timeOf(boot int64, hasBoot bool) time.Time {
	if !c.ready {
		return time.Time{}
	}
	if !hasBoot {
		return c.wall
	}
	return c.wall.Add(time.Duration(boot-c.bootMS) * time.Millisecond)
}

func keepNavChange(neu string) bool {
	keys := []string{
		"Clean(",
		"BackToWash(",
		"BackToDock(",
		"HandleTrapError(",
		"HandleBumperError(",
		"HandleSelfTrapError(",
		"HandleDropError(",
		"HandleObjectDetectAction(",
		"ReconnectToDock(",
		"ReplenishClean(",
	}
	for _, k := range keys {
		if strings.Contains(neu, k) {
			return true
		}
	}
	return false
}

func sensorErrorText(line string) (string, bool) {
	if strings.Contains(line, "callback too long") || strings.Contains(line, "run too long") || strings.Contains(line, "delay too long") {
		return "", false
	}
	if strings.Contains(line, "no invalid carpet data") || strings.Contains(line, "Status is not corrected") {
		return "", false
	}
	if m := dropCliffRE.FindStringSubmatch(line); m != nil {
		for _, g := range m[1:] {
			if g != "0" {
				return compactLog(line), true
			}
		}
		return "", false
	}
	if strings.Contains(line, "[error]") {
		return compactLog(line), true
	}
	if !strings.Contains(line, "[warn]") {
		return "", false
	}
	keys := []string{
		"UpdateObs Lost",
		"No shadowLaser",
		"Unmatched shadowLaser",
		"HandleTrapError",
		"HandleBumperError",
		"HandleSelfTrapError",
		"HandleDropError",
		"ReconnectFailed",
		"DockDCOff",
	}
	for _, k := range keys {
		if strings.Contains(line, k) {
			return compactLog(line), true
		}
	}
	return "", false
}

func sensorKindKey(text string) string {
	switch {
	case strings.Contains(text, "No shadowLaser"):
		return "No shadowLaser"
	case strings.Contains(text, "Unmatched shadowLaser"):
		return "Unmatched shadowLaser"
	case strings.Contains(text, "UpdateObs Lost"):
		return "UpdateObs Lost"
	case strings.Contains(text, "Drop:"):
		return "Drop"
	default:
		return text
	}
}

func collapseFlowEvents(in []flowEvent) []flowEvent {
	if len(in) == 0 {
		return in
	}
	out := make([]flowEvent, 0, len(in))
	lastSame := map[string]flowEvent{}
	for _, cur := range in {
		key := cur.Session + "|" + cur.Kind + "|" + cur.Text
		if prev, ok := lastSame[key]; ok {
			closeInTime := !cur.When.IsZero() && !prev.When.IsZero() && cur.When.Sub(prev.When) <= 5*time.Second
			if closeInTime || cur.When.Equal(prev.When) {
				continue
			}
		}
		out = append(out, cur)
		lastSame[key] = cur
	}
	return out
}

func stateName(code int) string {
	names := map[int]string{
		1:  "开机",
		2:  "休眠",
		3:  "空闲",
		5:  "清扫",
		6:  "回基站",
		8:  "充电",
		10: "暂停",
		12: "故障",
		15: "对桩",
		22: "基站处理",
		23: "洗布",
		25: "基站工作",
		26: "回洗",
	}
	if name, ok := names[code]; ok {
		return fmt.Sprintf("%s(%d)", name, code)
	}
	return fmt.Sprintf("状态%d", code)
}

func washPhaseName(v int) string {
	names := map[int]string{
		0:   "未洗布",
		10:  "洗布准备",
		11:  "洗布中",
		12:  "洗布中",
		13:  "洗布收尾",
		16:  "洗布阶段16",
		100: "洗布完成",
	}
	if name, ok := names[v]; ok {
		return name
	}
	return "洗布阶段"
}

func compactLog(line string) string {
	line = strings.TrimSpace(line)
	if i := strings.Index(line, "[info]"); i >= 0 {
		line = strings.TrimSpace(line[i+6:])
	} else if i := strings.Index(line, "[warn]"); i >= 0 {
		line = strings.TrimSpace(line[i+6:])
	} else if i := strings.Index(line, "[error]"); i >= 0 {
		line = strings.TrimSpace(line[i+7:])
	}
	if len(line) > 140 {
		return line[:140]
	}
	return line
}
