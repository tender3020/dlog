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
	appMethodRE      = regexp.MustCompile(`Calling method for ([A-Za-z0-9_]+), params: (.*)$`)
	appStartRE       = regexp.MustCompile(`cleanCommandSource (\d+) \[fanpower=(\d+) waterboxmode=(\d+) mopmode=(\d+)\]`)
	segmentNumRE     = regexp.MustCompile(`segment num (\d+)`)
	cleanModeCheckRE = regexp.MustCompile(`CheckCleanMotorModeData: fanPower: (\d+), waterboxMode: (\d+), mopMode: (\d+)`)
	cleanModeEnterRE = regexp.MustCompile(`CleanModeInfo enter Fanpower = (\d+)`)
	worryFreeRE      = regexp.MustCompile(`WorryFree Info: segId = (\d+), repeat = (\d+), fanPower = (\d+), waterBoxMode = (\d+), mopMode = (\d+), priority = (\d+)`)
	roomTagRE        = regexp.MustCompile(`Get \d+: \((\d+)->(\d+)\)`)
	segmentIDRE      = regexp.MustCompile(`segmentID:(\d+)`)
	fanCmdRE         = regexp.MustCompile(`fan_run_cmd\((-?\d+)\)`)
	waterBoxModeRE   = regexp.MustCompile(`UpdateWaterBoxMode:.*\[(\d+) => (\d+)\]\s+(\d+)\s+(\d+)\s+(\d+)`)
	cleanRecordRE    = regexp.MustCompile(`begin=(\d+), end=(\d+), name=([^,]+), data=(.+)`)
	unixStampRE      = regexp.MustCompile(`^\d{10}$`)
)

type cleanEvent struct {
	When    time.Time
	Boot    int64
	Seq     int
	Session string
	Kind    string
	Text    string
}

type roomCleanMode struct {
	Fan      string
	Water    string
	Mop      string
	Repeat   string
	Priority string
}

type cleanPlan struct {
	Fan       string
	Water     string
	Mop       string
	WorryFree bool
	Rooms     map[int]roomCleanMode
}

type segVisit struct {
	When time.Time
	Seg  int
}

type cleanContext struct {
	Tags   map[int]int
	Plans  map[string]*cleanPlan
	Visits map[string][]segVisit
}

func printClean(root string) error {
	files := collectCleanFiles(root)
	if len(files) == 0 {
		return fmt.Errorf("在 %s 里没有找到清洁任务相关日志", root)
	}

	ctx := cleanContext{
		Tags:   loadRoomTags(files),
		Plans:  loadCleanPlans(files),
		Visits: loadSegmentVisits(files),
	}
	events := make([]cleanEvent, 0, 512)
	seq := 0
	for _, path := range files {
		events = append(events, parseCleanFile(path, ctx, &seq)...)
	}
	if len(events) == 0 {
		return fmt.Errorf("找到了日志文件，但没有解析到清洁任务记录")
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
	events = collapseCleanEvents(events)

	fmt.Printf("%s\n", paint(ansiBold, "清洁任务记录"))
	fmt.Printf("日志目录: %s\n", root)
	fmt.Printf("事件条数: %d\n", len(events))
	if legend := cleanColorLegend(); legend != "" {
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
		fmt.Println(paint(colorForClean(e), line))
	}
	return nil
}

func loadRoomTags(files []string) map[int]int {
	tags := map[int]int{}
	for _, path := range files {
		base := strings.ToLower(filepath.Base(path))
		if !strings.HasPrefix(base, "app_persist") {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		inTag := false
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if strings.Contains(line, "GetRoomTagMapping") {
				inTag = true
			}
			if inTag {
				if m := roomTagRE.FindStringSubmatch(line); m != nil {
					tags[atoi(m[1])] = atoi(m[2])
					continue
				}
				if strings.Contains(line, "SHAREDMAPHELPER::") && !strings.Contains(line, "GetRoomTagMapping") {
					inTag = false
				}
				if strings.Contains(line, "SharedTemporary::") {
					inTag = false
				}
			}
		}
		f.Close()
	}
	return tags
}

func loadCleanPlans(files []string) map[string]*cleanPlan {
	plans := map[string]*cleanPlan{}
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
			plan := plans[session]
			if m := appStartRE.FindStringSubmatch(line); m != nil {
				plan = &cleanPlan{
					Fan:   m[2],
					Water: m[3],
					Mop:   m[4],
					Rooms: map[int]roomCleanMode{},
				}
				plans[session] = plan
				continue
			}
			if plan == nil {
				continue
			}
			if m := worryFreeRE.FindStringSubmatch(line); m != nil {
				plan.WorryFree = true
				plan.Rooms[atoi(m[1])] = roomCleanMode{
					Fan:      m[3],
					Water:    m[4],
					Mop:      m[5],
					Repeat:   m[2],
					Priority: m[6],
				}
			}
		}
		f.Close()
	}
	return plans
}

func loadSegmentVisits(files []string) map[string][]segVisit {
	visits := map[string][]segVisit{}
	for _, path := range files {
		base := strings.ToLower(filepath.Base(path))
		if !strings.HasPrefix(base, "nav_normal") {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		clk := flowClock{session: sessionFromPath(path)}
		lastSeg := -1
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			if m := mergeRE.FindStringSubmatch(line); m != nil {
				clk.session = shortSession(m[1])
				clk.ready = false
				lastSeg = -1
				continue
			}
			if wall, boot, ok := parseLogHeader(line); ok {
				clk.wall = wall
				clk.bootMS = boot
				clk.ready = true
				continue
			}
			m := segmentIDRE.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			seg := atoi(m[1])
			if seg == lastSeg {
				continue
			}
			boot, hasBoot := parseFlowBootMS(line)
			when := clk.timeOf(boot, hasBoot)
			visits[clk.session] = append(visits[clk.session], segVisit{When: when, Seg: seg})
			lastSeg = seg
		}
		f.Close()
	}
	for session, list := range visits {
		sort.SliceStable(list, func(i, j int) bool {
			if !list[i].When.Equal(list[j].When) {
				return list[i].When.Before(list[j].When)
			}
			return list[i].Seg < list[j].Seg
		})
		visits[session] = list
	}
	return visits
}

func currentSegAt(session string, when time.Time, visits map[string][]segVisit) int {
	seg := -1
	for _, v := range visits[session] {
		if !when.IsZero() && !v.When.IsZero() && v.When.After(when) {
			break
		}
		seg = v.Seg
	}
	return seg
}

func parseCleanFile(path string, ctx cleanContext, seq *int) []cleanEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	base := strings.ToLower(filepath.Base(path))
	clk := flowClock{session: sessionFromPath(path)}
	out := make([]cleanEvent, 0, 128)

	lastSeg := -1
	lastFan := -9999
	lastWaterMode := ""
	lastWaterParam := ""
	lastPumpSeg := -2
	var lastWorryAt time.Time
	lastState := -1
	lastWorryFree := -1

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := mergeRE.FindStringSubmatch(line); m != nil {
			clk.session = shortSession(m[1])
			clk.ready = false
			lastSeg = -1
			lastFan = -9999
			lastWaterMode = ""
			lastWaterParam = ""
			lastPumpSeg = -2
			lastWorryAt = time.Time{}
			lastState = -1
			lastWorryFree = -1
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
		if when.IsZero() && (strings.Contains(base, "flag_cleanbegin") || strings.Contains(base, "flag_cleanend")) {
			if unixStampRE.MatchString(strings.TrimSpace(line)) {
				if ts, err := strconv.ParseInt(strings.TrimSpace(line), 10, 64); err == nil {
					when = unixLogTime(ts)
				}
			}
		}
		add := func(kind, text string) {
			*seq++
			out = append(out, cleanEvent{
				When:    when,
				Boot:    boot,
				Seq:     *seq,
				Session: clk.session,
				Kind:    kind,
				Text:    text,
			})
		}

		switch {
		case strings.Contains(base, "flag_cleanbegin"):
			if unixStampRE.MatchString(strings.TrimSpace(line)) {
				add("记录", "清洁任务开始记录 "+formatUnixLog(strings.TrimSpace(line)))
			}
		case strings.Contains(base, "flag_cleanend"):
			if unixStampRE.MatchString(strings.TrimSpace(line)) {
				add("记录", "清洁任务结束记录 "+formatUnixLog(strings.TrimSpace(line)))
			}

		case strings.HasPrefix(base, "app_proxy"):
			if m := appMethodRE.FindStringSubmatch(line); m != nil {
				if text, ok := cleanTriggerText(m[1], strings.TrimSpace(m[2])); ok {
					add("触发", text)
				}
			}
			if m := cleanModeCheckRE.FindStringSubmatch(line); m != nil {
				add("方式", fmt.Sprintf("清洁模式 风力=%s 出水量=%s 拖布=%s",
					fanPowerName(m[1]), waterModeName(m[2]), mopModeName(m[3])))
			}
			if m := appStartRE.FindStringSubmatch(line); m != nil {
				add("触发", fmt.Sprintf("%s 启动任务", cleanSourceName(m[1])))
				add("方式", fmt.Sprintf("任务参数 风力=%s 出水量=%s 拖布=%s",
					fanPowerName(m[2]), waterModeName(m[3]), mopModeName(m[4])))
			}
			if m := segmentNumRE.FindStringSubmatch(line); m != nil {
				if m[1] == "0" {
					add("房间", "全屋清洁 segment num=0")
				} else {
					add("房间", "选区清洁 房间数="+m[1])
				}
			}
			if m := cleanModeEnterRE.FindStringSubmatch(line); m != nil {
				add("方式", "进入清洁模式 风力="+fanPowerName(m[1]))
			}
			if m := worryFreeRE.FindStringSubmatch(line); m != nil {
				if lastWorryAt.IsZero() || when.IsZero() || when.Sub(lastWorryAt) > 2*time.Second {
					add("方式", "进入随心清洁模式")
					add("房间", "下发各房间清洁参数")
				}
				lastWorryAt = when
				add("房间", fmt.Sprintf("%s 重复=%s 风力=%s 出水量=%s 拖布=%s 优先级=%s",
					roomLabel(atoi(m[1]), ctx.Tags), m[2], fanPowerName(m[3]), waterModeName(m[4]), mopModeName(m[5]), m[6]))
			}
			if m := stateChangeRE.FindStringSubmatch(line); m != nil {
				neu := atoi(m[2])
				if neu != lastState {
					switch neu {
					case 5:
						add("任务", "开始清扫")
					case 6:
						add("任务", "回基站")
					case 10:
						add("任务", "暂停")
					case 15:
						add("任务", "回充对桩")
					case 23:
						add("任务", "洗布")
					case 26:
						add("任务", "回洗")
					}
					lastState = neu
				}
			}
			if strings.Contains(line, "AppMessageInsertCleanRecord::ProcessMsg enter") {
				add("记录", "写入清洁记录")
			}
			if m := cleanRecordRE.FindStringSubmatch(line); m != nil {
				add("记录", fmt.Sprintf("清洁记录 %s=%s 开始=%s 结束=%s",
					m[3], strings.TrimSpace(m[4]), formatUnixLog(m[1]), formatUnixLog(m[2])))
			}
			if strings.Contains(line, "HandleCleanRecord from Robot: clear scenes ud because of uncomplete task") {
				add("记录", "任务未完成，清理场景状态")
			}

		case strings.Contains(base, "eventtask") && strings.Contains(base, "persist"):
			if strings.Contains(line, "InWorryFreeCleanMode 1") && lastWorryFree != 1 {
				add("方式", "随心清洁模式开启")
				lastWorryFree = 1
			}
			if strings.Contains(line, "InWorryFreeCleanMode 0") && lastWorryFree != 0 {
				add("方式", "随心清洁模式关闭")
				lastWorryFree = 0
			}

		case strings.HasPrefix(base, "nav_normal"):
			if strings.Contains(line, "ReplenishClean start") {
				add("任务", "补扫开始")
			}
			if m := waterBoxModeRE.FindStringSubmatch(line); m != nil {
				mode := m[2]
				param := m[3] + "/" + m[4] + "/" + m[5]
				if mode != lastWaterMode || param != lastWaterParam {
					add("出水", fmt.Sprintf("拖地出水量 %s 出水参数 %s", waterModeName(mode), param))
					lastWaterMode = mode
					lastWaterParam = param
				}
			}
			if m := segmentIDRE.FindStringSubmatch(line); m != nil {
				seg := atoi(m[1])
				if seg != lastSeg {
					add("房间", "进入 "+roomCleanText(seg, clk.session, ctx))
					lastSeg = seg
				}
			}

		case strings.HasPrefix(base, "rrldr_server"):
			if m := fanCmdRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if v != lastFan {
					if v == 0 {
						add("风力", "风机停止")
					} else {
						text := fmt.Sprintf("风机运行 fan_run_cmd=%d", v)
						seg := currentSegAt(clk.session, when, ctx.Visits)
						if fan := currentFanName(seg, clk.session, ctx); fan != "" {
							text += " 当前风力=" + fan
						}
						add("风力", text)
					}
					lastFan = v
				}
			}
			if m := pumpValStRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if v == 110 {
					seg := currentSegAt(clk.session, when, ctx.Visits)
					if seg != lastPumpSeg {
						text := "拖地出水泵开始工作 Pump=110"
						if water := currentWaterName(seg, clk.session, ctx); water != "" {
							text += " 当前出水量=" + water
						}
						add("出水", text)
						lastPumpSeg = seg
					}
				}
			}
		}
	}
	return out
}

func roomCleanText(seg int, session string, ctx cleanContext) string {
	label := roomLabel(seg, ctx.Tags)
	plan := ctx.Plans[session]
	if plan == nil {
		return label
	}
	if mode, ok := plan.Rooms[seg]; ok {
		return fmt.Sprintf("%s 风力=%s 出水量=%s 拖布=%s",
			label, fanPowerName(mode.Fan), waterModeName(mode.Water), mopModeName(mode.Mop))
	}
	if plan.Fan != "" {
		return fmt.Sprintf("%s 风力=%s 出水量=%s 拖布=%s",
			label, fanPowerName(plan.Fan), waterModeName(plan.Water), mopModeName(plan.Mop))
	}
	return label
}

func currentFanName(seg int, session string, ctx cleanContext) string {
	plan := ctx.Plans[session]
	if plan == nil {
		return ""
	}
	if mode, ok := plan.Rooms[seg]; ok {
		return fanPowerName(mode.Fan)
	}
	if plan.Fan != "" {
		return fanPowerName(plan.Fan)
	}
	return ""
}

func currentWaterName(seg int, session string, ctx cleanContext) string {
	plan := ctx.Plans[session]
	if plan == nil {
		return ""
	}
	if mode, ok := plan.Rooms[seg]; ok {
		return waterModeName(mode.Water)
	}
	if plan.Water != "" {
		return waterModeName(plan.Water)
	}
	return ""
}

func cleanTriggerText(method, params string) (string, bool) {
	switch method {
	case "app_start":
		return "App 下发 app_start " + params, true
	case "do_scenes_app_start":
		return "场景下发 do_scenes_app_start " + params, true
	case "app_segment_clean", "app_segment_clean_start":
		return "App 选区清洁 " + params, true
	case "app_zoned_clean":
		return "App 划区清洁 " + params, true
	case "app_spot":
		return "App 局部清洁 " + params, true
	case "app_pause":
		return "App 暂停任务", true
	case "app_resume":
		return "App 继续任务", true
	case "app_stop":
		return "App 停止任务", true
	case "app_charge":
		return "App 召回充电", true
	case "app_start_wash":
		return "App 开始洗布", true
	default:
		return "", false
	}
}

func cleanSourceName(v string) string {
	switch v {
	case "2":
		return "App(source=2)"
	case "101":
		return "场景(source=101)"
	default:
		return "来源码 " + v
	}
}

func fanPowerName(v string) string {
	names := map[string]string{
		"101": "安静",
		"102": "标准",
		"103": "强力",
		"104": "MAX",
		"105": "MAX+",
		"108": "关闭",
		"110": "智能",
	}
	if name, ok := names[v]; ok {
		return v + "(" + name + ")"
	}
	return v
}

func waterModeName(v string) string {
	names := map[string]string{
		"200": "关闭",
		"201": "小",
		"202": "中",
		"203": "大",
		"204": "自定义",
		"209": "智能",
	}
	if name, ok := names[v]; ok {
		return v + "(" + name + ")"
	}
	return v
}

func mopModeName(v string) string {
	names := map[string]string{
		"300": "标准",
		"301": "深度",
		"306": "智能",
	}
	if name, ok := names[v]; ok {
		return v + "(" + name + ")"
	}
	return v
}

func roomLabel(seg int, tags map[int]int) string {
	name := roomTagName(tags[seg])
	if name == "" {
		return fmt.Sprintf("房间%d", seg)
	}
	return fmt.Sprintf("%s(房间%d)", name, seg)
}

func roomTagName(tag int) string {
	names := map[int]string{
		1:  "卧室",
		2:  "主卧",
		3:  "客卧",
		6:  "客厅",
		7:  "阳台",
		8:  "走廊",
		9:  "书房",
		10: "玄关",
		12: "其他",
		13: "餐厅",
		14: "厨房",
		15: "卫生间",
	}
	return names[tag]
}

func unixLogTime(ts int64) time.Time {
	t := time.Unix(ts, 0).UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.Local)
}

func formatUnixLog(v string) string {
	ts, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return v
	}
	return unixLogTime(ts).Format("2006-01-02 15:04:05")
}

func collapseCleanEvents(in []cleanEvent) []cleanEvent {
	if len(in) == 0 {
		return in
	}
	out := make([]cleanEvent, 0, len(in))
	lastSame := map[string]cleanEvent{}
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

func colorForClean(e cleanEvent) string {
	switch e.Kind {
	case "触发":
		return ansiBrightCyan
	case "方式":
		return ansiCyan
	case "房间":
		return ansiBrightBlue
	case "风力":
		return ansiYellow
	case "出水":
		return ansiBrightGreen
	case "任务":
		return ansiGreen
	case "记录":
		return ansiMagenta
	default:
		return ansiWhite
	}
}

func cleanColorLegend() string {
	if !colorEnabled() {
		return ""
	}
	parts := []string{
		paint(ansiBrightCyan, "触发"),
		paint(ansiCyan, "方式"),
		paint(ansiBrightBlue, "房间"),
		paint(ansiYellow, "风力"),
		paint(ansiBrightGreen, "出水"),
		paint(ansiGreen, "任务"),
		paint(ansiMagenta, "记录"),
	}
	return "颜色: " + strings.Join(parts, "  ")
}
