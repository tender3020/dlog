# dlog

扫地机日志查看工具。支持 Windows 终端和 Ubuntu 终端。

## 用法

```bash
dlog -h
dlog f -h
dlog f ba
dlog f ba /path/to/logs
```

- `dlog f -h`：打印过滤命令帮助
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

## 电池输出

`dlog f ba` 会输出时间、会话、SOC、电压、电流和充电状态。数据主要来自 `RRLDR_SERVER` 日志中的 `ProcessBatteryInfo`。
