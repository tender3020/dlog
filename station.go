package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	startWashRE     = regexp.MustCompile(`Start Pearl Wash Mop Task\. WashMode = (\d+)\. Complete Task Duration = (\d+)\. NeedSupplyWater = (\d+), RemainWaterPercentage = (\d+), IsError48Triggered = (\d+), heater = (\d+), isSmartMode = (\d+), cleanser = (\d+)`)
	firstInfoRE     = regexp.MustCompile(`Need Inlet = (\d+), AM Error = (\d+), Scrap Board In = (\d+), dynamic outlet = (\d+), self clean motor = (\d+), heater reported = (\d+), selfCleanMotor reported = (\d+)`)
	pearlPhaseStRE  = regexp.MustCompile(`onyx pearl phase: (-?\d+)`)
	curStatusRE     = regexp.MustCompile(`Normal duration = (\d+), curStatus = (-?\d+)`)
	cleanPumpTrigRE = regexp.MustCompile(`CleanWaterPump triggered, trigger times = (\d+)`)
	sewageModeRE    = regexp.MustCompile(`Change mode by sewage detect, new mode = (\d+)`)
	washStatusRE    = regexp.MustCompile(`Dock Onyx status = (-?\d+), dirtyLevel = (-?\d+), dirtyValue = (-?\d+)`)
	stationInfoRE   = regexp.MustCompile(`cleanWaterBox: ([^,]+), DirtyWaterBox: ([^,]+), electricMismatch \? ([^,]+), DustBag Status\? ([^ ]+) Wind Pressure Abnormal \?([^,]+), Firmware Version: ([^,]+), drying towel: (-?\d+), dry motor abnormal: (-?\d+), amStatus: (-?\d+), AM working: (-?\d+), AM Error: (-?\d+), scrap board ([^,]+), isCleaningFluidShortage: (-?\d+)`)
	irTxRE          = regexp.MustCompile(`IrTx:\[OK\]\[FA,F0,06\]\[([^\]]+)\]`)
	pumpOnRE        = regexp.MustCompile(`Pump ON: (-?\d+)`)
	pumpOffRE       = regexp.MustCompile(`Pump OFF: (-?\d+)`)
	pumpValStRE     = regexp.MustCompile(`MCU LOG: \d+:Pump:\s*(-?\d+)`)
	waterPumpStRE   = regexp.MustCompile(`Waterpump (Enable|Disable)`)
	endWashRE       = regexp.MustCompile(`End Pearl Wash Mop Task for (.+)`)
	controlDryRE    = regexp.MustCompile(`ControlDry: dockType: (\d+)\. dryTowel = (\d+)\. dryFilter = (\d+)\. pearlDryMopTask = (\d+), ntc = (\d+), isDryingMop=(\d+)`)
)

type stationEvent struct {
	When    time.Time
	Boot    int64
	Seq     int
	Session string
	Kind    string
	Text    string
}

type stationSnap struct {
	cleanBox  string
	dirtyBox  string
	dustBag   string
	wind      string
	dryTowel  string
	dryMotor  string
	amStatus  string
	amWorking string
	amError   string
	scrap     string
	cleanser  string
	ready     bool
}

func printStation(root string) error {
	files := collectStationFiles(root)
	if len(files) == 0 {
		return fmt.Errorf("在 %s 里没有找到基站洗布相关日志", root)
	}

	events := make([]stationEvent, 0, 512)
	for _, path := range files {
		events = append(events, parseStationFile(path)...)
	}
	if len(events) == 0 {
		return fmt.Errorf("找到了日志文件，但没有解析到基站洗布器件状态")
	}

	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].When.Equal(events[j].When) {
			return events[i].When.Before(events[j].When)
		}
		if events[i].Boot != events[j].Boot {
			return events[i].Boot < events[j].Boot
		}
		return events[i].Seq < events[j].Seq
	})
	events = collapseStationEvents(events)

	fmt.Printf("%s\n", paint(ansiBold, "基站洗布器件状态"))
	fmt.Printf("日志目录: %s\n", root)
	fmt.Printf("事件条数: %d\n", len(events))
	if legend := stationColorLegend(); legend != "" {
		fmt.Println(legend)
	}
	fmt.Println()
	fmt.Printf("%-19s  %-6s  %-8s  %s\n", "时间", "会话", "器件", "状态变化")
	fmt.Printf("%s\n", strings.Repeat("-", 96))
	for _, e := range events {
		ts := "-"
		if !e.When.IsZero() {
			ts = e.When.Format("2006-01-02 15:04:05")
		}
		line := fmt.Sprintf("%-19s  %-6s  %-8s  %s", ts, e.Session, e.Kind, e.Text)
		fmt.Println(paint(colorForStation(e), line))
	}
	return nil
}

func parseStationFile(path string) []stationEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	clk := flowClock{session: sessionFromPath(path)}
	out := make([]stationEvent, 0, 256)
	snap := stationSnap{}
	washing := false
	lastPhase := -1
	lastStatus := -999
	lastIr := ""
	lastPump := -9999
	lastPumpOn := -1
	lastDirty := -999
	lastCleanPump := 0
	var lastCleanPumpPrint time.Time
	seq := 0

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := mergeRE.FindStringSubmatch(line); m != nil {
			clk.session = shortSession(m[1])
			clk.ready = false
			washing = false
			lastPhase, lastStatus, lastPump, lastPumpOn, lastDirty = -1, -999, -9999, -1, -999
			lastIr = ""
			lastCleanPump = 0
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
			seq++
			out = append(out, stationEvent{
				When:    when,
				Boot:    boot,
				Seq:     seq,
				Session: clk.session,
				Kind:    kind,
				Text:    text,
			})
		}

		if m := stationInfoRE.FindStringSubmatch(line); m != nil {
			next := stationSnap{
				cleanBox:  m[1],
				dirtyBox:  m[2],
				dustBag:   m[4],
				wind:      m[5],
				dryTowel:  m[7],
				dryMotor:  m[8],
				amStatus:  m[9],
				amWorking: m[10],
				amError:   m[11],
				scrap:     strings.TrimSpace(m[12]),
				cleanser:  m[13],
				ready:     true,
			}
			if snap.ready {
				emitStationSnapChanges(add, snap, next)
			}
			snap = next
			continue
		}

		if m := controlDryRE.FindStringSubmatch(line); m != nil {
			add("烘干", fmt.Sprintf("dryTowel=%s dryFilter=%s pearlDryMopTask=%s isDryingMop=%s", m[2], m[3], m[4], m[6]))
			continue
		}

		if m := startWashRE.FindStringSubmatch(line); m != nil {
			washing = true
			lastPhase, lastStatus, lastPump, lastPumpOn, lastDirty = -1, -999, -9999, -1, -999
			lastIr = ""
			lastCleanPump = 0
			lastCleanPumpPrint = time.Time{}
			add("洗布", fmt.Sprintf("开始洗布 WashMode=%s 时长=%ss 补水=%s 清水余量=%s%% 加热=%s 智能模式=%s 清洁液=%s",
				m[1], m[2], onOff(m[3]), m[4], m[6], onOff(m[7]), onOff(m[8])))
			if snap.ready {
				add("基站", formatStationSnap(snap))
			}
			continue
		}

		if m := waterPumpStRE.FindStringSubmatch(line); m != nil {
			if m[1] == "Enable" {
				add("水泵", "Waterpump Enable")
			} else {
				add("水泵", "Waterpump Disable")
			}
			continue
		}

		if !washing {
			continue
		}

		if m := firstInfoRE.FindStringSubmatch(line); m != nil {
			add("进水", "Need Inlet="+m[1]+" "+inletName(m[1]))
			if m[2] != "0" {
				add("报错", "AM Error="+m[2])
			}
			add("刮板", "Scrap Board In="+m[3]+" "+inName(m[3]))
			add("出水", "dynamic outlet="+m[4]+" "+onOff(m[4]))
			add("自清洁", "self clean motor="+m[5]+" "+onOff(m[5]))
			add("加热", "heater reported="+m[6]+" selfCleanMotor reported="+m[7])
			continue
		}
		if m := pearlPhaseStRE.FindStringSubmatch(line); m != nil {
			v := atoi(m[1])
			if lastPhase < 0 {
				lastPhase = v
				if v != 0 {
					add("洗布", fmt.Sprintf("洗布阶段 %d (%s)", v, washPhaseName(v)))
				}
			} else if v != lastPhase {
				add("洗布", fmt.Sprintf("洗布阶段 %d -> %d (%s)", lastPhase, v, washPhaseName(v)))
				lastPhase = v
			}
			continue
		}
		if m := curStatusRE.FindStringSubmatch(line); m != nil {
			v := atoi(m[2])
			if lastStatus == -999 {
				add("洗布", fmt.Sprintf("基站任务状态 %d 已运行 %ss", v, m[1]))
				lastStatus = v
			} else if v != lastStatus {
				add("洗布", fmt.Sprintf("基站任务状态 %d -> %d 已运行 %ss", lastStatus, v, m[1]))
				lastStatus = v
			}
			continue
		}
		if m := cleanPumpTrigRE.FindStringSubmatch(line); m != nil {
			v := atoi(m[1])
			periodic := !when.IsZero() && (lastCleanPumpPrint.IsZero() || when.Sub(lastCleanPumpPrint) >= 10*time.Second)
			if lastCleanPump == 0 || periodic {
				add("清水泵", fmt.Sprintf("基站清水泵工作 trigger=%d", v))
				lastCleanPumpPrint = when
			}
			lastCleanPump = v
			continue
		}
		if m := sewageModeRE.FindStringSubmatch(line); m != nil {
			add("污水", "污水检测切换模式 new mode="+m[1])
			continue
		}
		if m := washStatusRE.FindStringSubmatch(line); m != nil {
			v := atoi(m[2])
			if v != lastDirty {
				add("污水", fmt.Sprintf("dirtyLevel=%s dirtyValue=%s status=%s", m[2], m[3], m[1]))
				lastDirty = v
			}
			continue
		}
		if m := pumpOnRE.FindStringSubmatch(line); m != nil {
			v := atoi(m[1])
			if v != lastPumpOn {
				add("洗布泵", fmt.Sprintf("Pump ON %d", v))
				lastPumpOn = v
			}
			continue
		}
		if m := pumpOffRE.FindStringSubmatch(line); m != nil {
			add("洗布泵", "Pump OFF")
			lastPumpOn = 0
			continue
		}
		if m := pumpValStRE.FindStringSubmatch(line); m != nil {
			v := atoi(m[1])
			if v != lastPump && (v == 100 || lastPump == 100) {
				add("洗布泵", fmt.Sprintf("Pump=%d", v))
			}
			lastPump = v
			continue
		}
		if m := irTxRE.FindStringSubmatch(line); m != nil {
			if m[1] != lastIr {
				add("指令", "IrTx "+m[1])
				lastIr = m[1]
			}
			continue
		}
		if m := endWashRE.FindStringSubmatch(line); m != nil {
			if lastCleanPump > 0 {
				add("清水泵", fmt.Sprintf("基站清水泵结束 trigger=%d", lastCleanPump))
			}
			add("洗布", "洗布结束 "+strings.TrimSpace(m[1]))
			washing = false
			continue
		}
		if strings.Contains(line, "Dock Onyx Stop Task") {
			if washing {
				if lastCleanPump > 0 {
					add("清水泵", fmt.Sprintf("基站清水泵结束 trigger=%d", lastCleanPump))
				}
				add("洗布", "基站停止洗布任务")
				washing = false
			}
		}
	}
	return out
}

func emitStationSnapChanges(add func(string, string), prev, next stationSnap) {
	if prev.cleanBox != next.cleanBox {
		add("清水箱", prev.cleanBox+" -> "+next.cleanBox)
	}
	if prev.dirtyBox != next.dirtyBox {
		add("污水箱", prev.dirtyBox+" -> "+next.dirtyBox)
	}
	if prev.dustBag != next.dustBag {
		add("尘袋", prev.dustBag+" -> "+next.dustBag)
	}
	if prev.wind != next.wind {
		add("风压", prev.wind+" -> "+next.wind)
	}
	if prev.dryTowel != next.dryTowel {
		add("烘干", "drying towel "+prev.dryTowel+" -> "+next.dryTowel)
	}
	if prev.dryMotor != next.dryMotor && next.dryMotor != "0" {
		add("报错", "烘干电机异常 "+next.dryMotor)
	}
	if prev.amWorking != next.amWorking {
		add("上下水", "AM working "+prev.amWorking+" -> "+next.amWorking)
	}
	if prev.amError != next.amError && next.amError != "0" {
		add("报错", "AM Error "+next.amError)
	}
	if prev.scrap != next.scrap {
		add("刮板", prev.scrap+" -> "+next.scrap)
	}
	if prev.cleanser != next.cleanser {
		add("清洁液", "shortage "+prev.cleanser+" -> "+next.cleanser)
	}
}

func formatStationSnap(s stationSnap) string {
	return fmt.Sprintf("清水箱=%s 污水箱=%s 尘袋=%s 风压=%s 烘干=%s AM工作=%s 刮板=%s 清洁液短缺=%s",
		s.cleanBox, s.dirtyBox, s.dustBag, s.wind, s.dryTowel, s.amWorking, s.scrap, s.cleanser)
}

func collapseStationEvents(in []stationEvent) []stationEvent {
	if len(in) == 0 {
		return in
	}
	out := make([]stationEvent, 0, len(in))
	lastSame := map[string]stationEvent{}
	for _, cur := range in {
		key := cur.Session + "|" + cur.Kind + "|" + cur.Text
		if prev, ok := lastSame[key]; ok {
			closeInTime := !cur.When.IsZero() && !prev.When.IsZero() && cur.When.Sub(prev.When) <= 3*time.Second
			if closeInTime || cur.When.Equal(prev.When) {
				continue
			}
		}
		out = append(out, cur)
		lastSame[key] = cur
	}
	return out
}

func colorForStation(e stationEvent) string {
	switch e.Kind {
	case "报错":
		return ansiBrightRed
	case "洗布":
		return ansiGreen
	case "清水泵", "洗布泵", "水泵":
		return ansiBrightGreen
	case "基站", "清水箱", "污水箱", "尘袋", "风压", "刮板", "清洁液":
		return ansiBrightBlue
	case "进水", "出水", "上下水":
		return ansiCyan
	case "加热", "自清洁":
		return ansiYellow
	case "污水":
		return ansiBrightYellow
	case "指令":
		return ansiBrightCyan
	case "烘干":
		return ansiMagenta
	default:
		return ansiWhite
	}
}

func stationColorLegend() string {
	if !colorEnabled() {
		return ""
	}
	parts := []string{
		paint(ansiGreen, "洗布"),
		paint(ansiBrightGreen, "泵"),
		paint(ansiBrightBlue, "基站"),
		paint(ansiCyan, "进出水"),
		paint(ansiYellow, "加热"),
		paint(ansiBrightYellow, "污水"),
		paint(ansiBrightCyan, "指令"),
		paint(ansiMagenta, "烘干"),
		paint(ansiBrightRed, "报错"),
	}
	return "颜色: " + strings.Join(parts, "  ")
}

func onOff(v string) string {
	if v == "1" {
		return "开"
	}
	return "关"
}

func inName(v string) string {
	if v == "1" {
		return "在位"
	}
	return "不在位"
}

func inletName(v string) string {
	if v == "1" {
		return "需要进水"
	}
	return "无需进水"
}
