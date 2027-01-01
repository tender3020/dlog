# dlog

扫地机日志查看工具。支持 Windows 终端和 Ubuntu 终端。

## 用法

```bash
dlog -h
dlog f -h
dlog f
dlog f /path/to/logs
dlog f ba
dlog f ba /path/to/logs
dlog f st
dlog f st /path/to/logs
dlog f wlan
dlog f wlan /path/to/logs
dlog f clean
dlog f clean /path/to/logs
```

- `dlog f -h`：打印过滤命令帮助
- `dlog f`：按时间戳顺序打印工作流日志
- `dlog f ba`：打印电池数据，并统计每次清洁任务的时长、耗电量和满电续航
- `dlog f st`：按时间戳打印基站洗布时各器件状态变化，也可写 `dlog f sta`
- `dlog f wlan`：按时间戳打印 WiFi、DHCP、DNS、MQTT 网络连接情况
- `dlog f clean`：按时间戳打印清洁任务触发方式、清洁模式、房间、风力和出水量

不写路径时，会自动在当前目录、上级目录和程序所在目录中查找日志，并优先读取 `_merged/*/logs`。

## 编译

Windows:

```bat
build.bat
```

Ubuntu:

```bash
chmod +x build.sh
./build.sh
```

## 工作流输出

`dlog f` 会按时间戳打印从空闲、充电、洗布、清扫、回基站、烘干到结束空闲的关键日志，包括接触充电、断开充电、泵体数据、导航过程和传感器报错。

终端里会按类型着色：报错红色，传感器黄色，洗布绿色，泵体亮绿，充电蓝色，断开充电黄色，清扫青色，导航亮青，烘干紫色。输出重定向到文件时自动关闭颜色。设置 `NO_COLOR=1` 可关闭颜色，设置 `FORCE_COLOR=1` 可强制开启。

## 基站洗布输出

`dlog f st` 会按时间戳打印机器人在基站洗布期间的器件状态变化，数据主要来自 `RRLDR_SERVER`。包括洗布阶段、清水箱/污水箱、进水、加热、刮板、基站清水泵、洗布泵、污水检测和基站红外指令。

## 网络输出

`dlog f wlan` 会按时间戳打印网络连接过程，覆盖 WiFi 链路、DHCP/IP、DNS 解析和 MQTT 四层连接。数据主要来自 `WIFI_MANAGER`、`RRIOT`、`APP_PROXY` 和 `varlog/messages`。

## 清洁任务输出

`dlog f clean` 会按时间戳打印清洁任务记录，包括 App/场景触发、随心清洁或指定模式、各房间风力与出水量、实际进入的房间、风机运行和拖地出水量。数据主要来自 `APP_PROXY`、`APP_PERSIST`、`EVENTTASK_PERSIST`、`NAV` 和 `RRLDR_SERVER`。

## 电池输出

`dlog f ba` 会输出时间、会话、SOC、电压、电流和充电状态。数据主要来自 `RRLDR_SERVER` 日志中的 `ProcessBatteryInfo`。每次清洁任务还会按开始到结束统计清洁时间、耗电量，并结合当时风力、出水量和拖布模式估算满电续航。终端里会按电量和项目着色：高电量绿色，中电量黄色，低电量红色，充电蓝色，耗电亮黄，满电续航紫色。
