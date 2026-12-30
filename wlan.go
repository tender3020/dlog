package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	wpaStateRE     = regexp.MustCompile(`\[info\]\s+wpa_state:(\S+)`)
	rssiRE         = regexp.MustCompile(`wifi RSSI:\s*(-?\d+)`)
	wifiTransitRE  = regexp.MustCompile(`state transition from (\S+) to (\S+)`)
	dnsServerRE    = regexp.MustCompile(`Read secondary DNS IP:\s*([0-9.]+)`)
	cloudStatusRE  = regexp.MustCompile(`cloud_status = (-?\d+)`)
	mqttHostRE     = regexp.MustCompile(`connect to ([^:\s]+):(\d+)`)
	lookupFailRE   = regexp.MustCompile(`mosquitto_connect_async\(\) ret: \d+ Lookup error`)
	mqttConnackRE  = regexp.MustCompile(`received CONNACK \((\d+)\)`)
	syslogTimeRE   = regexp.MustCompile(`^([A-Z][a-z]{2})\s+(\d{1,2})\s+(\d{2}:\d{2}:\d{2})`)
	dhcpLeaseRE    = regexp.MustCompile(`lease of ([0-9.]+) obtained, lease time (\d+)`)
	dhcpSelectRE   = regexp.MustCompile(`sending select for ([0-9.]+)`)
	dhcpRenewRE    = regexp.MustCompile(`sending renew to ([0-9.]+)`)
	sessionYearRE  = regexp.MustCompile(`\.(\d{4})\d{10}_`)
)

type wlanEvent struct {
	When    time.Time
	Boot    int64
	Seq     int
	Session string
	Layer   string
	Text    string
}

func printWlan(root string) error {
	files := collectWlanFiles(root)
	if len(files) == 0 {
		return fmt.Errorf("在 %s 里没有找到网络相关日志", root)
	}

	events := make([]wlanEvent, 0, 512)
	seq := 0
	for _, path := range files {
		parsed := parseWlanFile(path, &seq)
		events = append(events, parsed...)
	}
	if len(events) == 0 {
		return fmt.Errorf("找到了日志文件，但没有解析到网络连接事件")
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
	events = collapseWlanEvents(events)

	fmt.Printf("%s\n", paint(ansiBold, "网络连接状态"))
	fmt.Printf("日志目录: %s\n", root)
	fmt.Printf("事件条数: %d\n", len(events))
	if legend := wlanColorLegend(); legend != "" {
		fmt.Println(legend)
	}
	fmt.Println()
	fmt.Printf("%-19s  %-6s  %-6s  %s\n", "时间", "会话", "层面", "内容")
	fmt.Printf("%s\n", strings.Repeat("-", 96))
	for _, e := range events {
		ts := "-"
		if !e.When.IsZero() {
			ts = e.When.Format("2006-01-02 15:04:05")
		}
		line := fmt.Sprintf("%-19s  %-6s  %-6s  %s", ts, e.Session, e.Layer, e.Text)
		fmt.Println(paint(colorForWlan(e), line))
	}
	return nil
}

func parseWlanFile(path string, seq *int) []wlanEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	base := strings.ToLower(filepath.Base(path))
	clk := flowClock{session: sessionFromPath(path)}
	syslogYear := 2026
	out := make([]wlanEvent, 0, 128)

	lastWPA := ""
	lastRSSI := 999
	var lastRSSIAt time.Time
	lastCloud := -999
	lookupFails := 0
	mqttHost := ""
	lastPingAt := time.Time{}
	var lastSignalFail time.Time

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if m := mergeRE.FindStringSubmatch(line); m != nil {
			clk.session = shortSession(m[1])
			clk.ready = false
			lastWPA = ""
			lastRSSI = 999
			lastRSSIAt = time.Time{}
			lastPingAt = time.Time{}
			lastSignalFail = time.Time{}
			lookupFails = 0
			if y := sessionYearRE.FindStringSubmatch(m[1]); y != nil {
				syslogYear = atoi(y[1])
			}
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
		if when.IsZero() {
			if t, ok := parseSyslogTime(line, syslogYear); ok {
				when = t
			}
		}
		add := func(layer, text string) {
			*seq++
			out = append(out, wlanEvent{
				When:    when,
				Boot:    boot,
				Seq:     *seq,
				Session: clk.session,
				Layer:   layer,
				Text:    text,
			})
		}

		switch {
		case strings.Contains(base, "wifi_manager"):
			if m := wifiTransitRE.FindStringSubmatch(line); m != nil {
				add("WiFi", fmt.Sprintf("状态 %s -> %s", m[1], m[2]))
			}
			if m := wpaStateRE.FindStringSubmatch(line); m != nil {
				if m[1] != lastWPA {
					add("WiFi", "wpa_state="+m[1])
					lastWPA = m[1]
				}
			}
			if strings.Contains(line, "connecting to wpa_supplicant") {
				add("WiFi", "正在连接 wpa_supplicant")
			}
			if strings.Contains(line, "connected to wpa_supplicant") {
				add("WiFi", "已连接 wpa_supplicant")
			}
			if strings.Contains(line, "wpa_supplicant terminated") {
				add("报错", "wpa_supplicant 连接断开")
			}
			if strings.Contains(line, "SIGNAL_POLL timed out") || strings.Contains(line, "SIGNAL_POLL fail") || strings.Contains(line, "SIGNAL_POLL dropped") {
				if lastSignalFail.IsZero() || when.IsZero() || when.Sub(lastSignalFail) >= 5*time.Second {
					add("告警", "WiFi 信号查询失败 SIGNAL_POLL")
					lastSignalFail = when
				}
			}
			if strings.Contains(line, "fail to parse signal info") {
				if lastSignalFail.IsZero() || when.IsZero() || when.Sub(lastSignalFail) >= 10*time.Minute {
					add("告警", "无法解析 WiFi 信号")
					lastSignalFail = when
				}
			}
			if strings.Contains(line, "PING without response") || strings.Contains(line, "PING fail") {
				add("告警", "wpa_supplicant PING 无响应")
			}
			if m := rssiRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				changed := lastRSSI == 999 || absInt(v-lastRSSI) >= 8 || v <= -70
				periodic := lastRSSIAt.IsZero() || (!when.IsZero() && when.Sub(lastRSSIAt) >= 15*time.Minute)
				if changed || periodic {
					add("WiFi", fmt.Sprintf("RSSI=%d dBm", v))
					lastRSSIAt = when
				}
				lastRSSI = v
			}
			if strings.Contains(line, "refresh ip") && !strings.Contains(line, "refresh ip done") {
				add("L3", "开始刷新 IP")
			}
			if strings.Contains(line, "release ip") {
				add("L3", "释放 IP")
			}
			if strings.Contains(line, "request new lease") {
				add("L3", "申请 DHCP 租约")
			}
			if strings.Contains(line, "refresh ip done") {
				add("L3", "DHCP 客户端已启动")
			}

		case strings.Contains(base, "app_proxy"):
			if m := dnsServerRE.FindStringSubmatch(line); m != nil && !strings.Contains(line, "rrcheck:") {
				add("DNS", "DNS 服务器 "+m[1])
			}
			if m := cloudStatusRE.FindStringSubmatch(line); m != nil {
				v := atoi(m[1])
				if v != lastCloud {
					if lastCloud == -999 {
						add("云端", fmt.Sprintf("cloud_status=%d", v))
					} else {
						add("云端", fmt.Sprintf("cloud_status %d -> %d", lastCloud, v))
					}
					lastCloud = v
				}
			}

		case strings.Contains(base, "rriot"):
			if m := mqttHostRE.FindStringSubmatch(line); m != nil {
				mqttHost = m[1] + ":" + m[2]
				add("L4", "开始连接 MQTT "+mqttHost)
			}
			if lookupFailRE.MatchString(line) {
				lookupFails++
				if lookupFails == 1 {
					host := mqttHost
					if host == "" {
						host = "mqtt"
					}
					add("DNS", "解析失败 Lookup error "+host)
				}
			}
			if strings.Contains(line, "sending CONNECT") {
				if lookupFails > 0 {
					add("DNS", fmt.Sprintf("解析恢复，此前失败 %d 次", lookupFails))
					lookupFails = 0
				}
				add("L4", "MQTT 发送 CONNECT")
			}
			if m := mqttConnackRE.FindStringSubmatch(line); m != nil {
				if m[1] == "0" {
					add("L4", "MQTT CONNACK 成功")
				} else {
					add("报错", "MQTT CONNACK 失败 rc="+m[1])
				}
			}
			if strings.Contains(line, "subscribe OK") {
				add("L4", "MQTT 订阅成功")
			}
			if strings.Contains(line, "received PINGRESP") {
				if lastPingAt.IsZero() || (!when.IsZero() && when.Sub(lastPingAt) >= 30*time.Minute) {
					add("L4", "MQTT 心跳正常 PINGRESP")
					lastPingAt = when
				}
			}
			if strings.Contains(line, "socket error") || strings.Contains(line, "connection lost") || strings.Contains(line, "disconnected") {
				add("报错", compactLog(line))
			}

		case strings.Contains(base, "messages"):
			if strings.Contains(line, "wlan0: link is not ready") {
				add("WiFi", "wlan0 链路未就绪")
			}
			if strings.Contains(line, "wlan0: link becomes ready") {
				add("WiFi", "wlan0 链路就绪")
			}
			if strings.Contains(line, "rtw_set_802_11_connect") {
				add("WiFi", "wlan0 开始关联 AP")
			}
			if strings.Contains(line, "no servers found in /etc/resolv.conf") {
				add("DNS", "resolv.conf 暂无 DNS 服务器")
			}
			if strings.Contains(line, "sending discover") {
				add("L3", "DHCP Discover")
			}
			if m := dhcpSelectRE.FindStringSubmatch(line); m != nil {
				add("L3", "DHCP 选择 IP "+m[1])
			}
			if m := dhcpRenewRE.FindStringSubmatch(line); m != nil {
				add("L3", "DHCP 续租，网关 "+m[1])
			}
			if m := dhcpLeaseRE.FindStringSubmatch(line); m != nil {
				add("L3", fmt.Sprintf("DHCP 获得 IP %s 租期 %ss", m[1], m[2]))
			}
		}
	}
	return out
}

func parseSyslogTime(line string, year int) (time.Time, bool) {
	m := syslogTimeRE.FindStringSubmatch(line)
	if m == nil {
		return time.Time{}, false
	}
	if year <= 0 {
		year = 2026
	}
	raw := fmt.Sprintf("%d %s %s %s", year, m[1], m[2], m[3])
	t, err := time.ParseInLocation("2006 Jan 2 15:04:05", raw, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func collapseWlanEvents(in []wlanEvent) []wlanEvent {
	if len(in) == 0 {
		return in
	}
	out := make([]wlanEvent, 0, len(in))
	lastSame := map[string]wlanEvent{}
	for _, cur := range in {
		key := cur.Layer + "|" + cur.Text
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

func colorForWlan(e wlanEvent) string {
	switch e.Layer {
	case "报错":
		return ansiBrightRed
	case "告警":
		return ansiBrightYellow
	case "WiFi":
		return ansiBrightCyan
	case "L3":
		return ansiBrightBlue
	case "DNS":
		return ansiYellow
	case "L4":
		return ansiBrightGreen
	case "云端":
		return ansiCyan
	default:
		return ansiWhite
	}
}

func wlanColorLegend() string {
	if !colorEnabled() {
		return ""
	}
	parts := []string{
		paint(ansiBrightCyan, "WiFi"),
		paint(ansiBrightBlue, "L3"),
		paint(ansiYellow, "DNS"),
		paint(ansiBrightGreen, "L4"),
		paint(ansiCyan, "云端"),
		paint(ansiBrightYellow, "告警"),
		paint(ansiBrightRed, "报错"),
	}
	return "颜色: " + strings.Join(parts, "  ")
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
