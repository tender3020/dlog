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
```

- `dlog f -h`：打印过滤命令帮助
- `dlog f`：按时间戳顺序打印工作流日志
- `dlog f ba`：打印电池数据到终端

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

## 电池输出

`dlog f ba` 会输出时间、会话、SOC、电压、电流和充电状态。数据主要来自 `RRLDR_SERVER` 日志中的 `ProcessBatteryInfo`。
