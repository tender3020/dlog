package main

import "fmt"

const helpText = `dlog - 扫地机日志查看工具

用法:
  dlog f <类型> [路径]
  dlog f -h
  dlog -h

命令:
  f              过滤并打印日志数据

过滤类型:
  ba, battery    打印电池数据到终端

示例:
  dlog f ba
  dlog f ba .
  dlog f ba E:\文档\log\_merged\R89TDR41102615_2026-12-03
  dlog f -h

说明:
  不写路径时，会自动在当前目录、上级目录和程序所在目录中查找日志。
  优先读取合并后的 _merged/*/logs，也支持原始会话目录。
  支持 Windows 终端和 Ubuntu 终端。

电池字段:
  时间 / 会话 / 电量SOC / 电压 / 电流 / 充电状态
  数据主要来自 RRLDR_SERVER 日志中的 ProcessBatteryInfo。
`

func printHelp() {
	fmt.Print(helpText)
}

func printFilterHelp() {
	fmt.Print(`dlog f - 过滤日志

用法:
  dlog f <类型> [路径]
  dlog f -h

可用类型:
  ba, battery    打印电池数据

示例:
  dlog f ba
  dlog f ba E:\文档\log
  dlog f battery .

电池输出列:
  时间        日志时间
  会话        来源日志包
  SOC         电量百分比
  电压        电池电压
  电流        电池电流
  充电        充电状态

未指定路径时自动查找当前目录附近的日志文件。
`)
}
