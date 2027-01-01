package main

import "fmt"

const helpText = `dlog - 扫地机日志查看工具

用法:
  dlog f [路径]
  dlog f <类型> [路径]
  dlog f -h
  dlog -h

命令:
  f              过滤并打印日志数据

过滤类型:
  (默认)         按时间戳打印工作流日志
  ba, battery    打印电池数据，并统计每次任务耗电和满电续航
  st, sta, station  按时间戳打印基站洗布器件状态
  wlan, wifi     按时间戳打印网络连接状态
  clean          按时间戳打印清洁任务方式和记录

示例:
  dlog f
  dlog f E:\文档\log\_merged\R89TDR41102615_2026-12-03
  dlog f ba
  dlog f st
  dlog f wlan
  dlog f clean
  dlog f -h

说明:
  不写路径时，会自动在当前目录、上级目录和程序所在目录中查找日志。
  优先读取合并后的 _merged/*/logs，也支持原始会话目录。
  支持 Windows 终端和 Ubuntu 终端。
`

func printHelp() {
	fmt.Print(helpText)
}

func printFilterHelp() {
	fmt.Print(`dlog f - 过滤日志

用法:
  dlog f [路径]
  dlog f <类型> [路径]
  dlog f -h

可用类型:
  默认           按时间戳顺序打印工作流
  ba, battery    打印电池数据，并统计每次任务耗电和满电续航
  st, sta, station  按时间戳打印基站洗布器件状态
  wlan, wifi     按时间戳打印网络连接状态
  clean          按时间戳打印清洁任务方式和记录

工作流会打印:
  空闲/充电/洗布/清扫/回洗/回基站/烘干/休眠 等状态变化
  开始接触充电、断开充电
  洗布阶段和泵体工作数据
  导航过程、回基站结果
  传感器和导航报错
  烘干开始、烘干结束，回到空闲

颜色:
  报错红色，传感器黄色，洗布绿色，泵体亮绿
  充电蓝色，断开充电黄色，清扫青色，导航亮青
  烘干紫色，空闲白色，休眠灰色，暂停亮黄

基站洗布会打印:
  洗布开始/结束、洗布阶段、基站任务状态
  清水箱、污水箱、尘袋、刮板、清洁液、上下水
  进水、加热、自清洁、基站清水泵、洗布泵
  污水检测和基站红外指令变化

网络会打印:
  WiFi 关联、wpa 状态、RSSI
  DHCP 获取/续租 IP
  DNS 服务器和解析失败
  MQTT TCP 连接、CONNACK、心跳

电池会打印:
  时间、SOC、电压、电流、充电状态
  每次任务的清洁时间、起止电量、耗电量
  当时清洁参数下的满电续航估算
  高电量绿色，中电量黄色，低电量红色，充电蓝色，耗电亮黄，满电续航紫色

清洁会打印:
  任务触发方式和来源
  清洁方式、风力、出水量、拖布模式
  清洁房间和各房间参数
  风机实际运行和拖地出水量
  清洁开始/结束记录

示例:
  dlog f
  dlog f E:\文档\log
  dlog f ba
  dlog f st
  dlog f wlan
  dlog f clean
  dlog f clean E:\文档\log
  dlog f battery .

未指定路径时自动查找当前目录附近的日志文件。
`)
}
