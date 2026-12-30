@echo off
chcp 65001 >nul
cd /d "%~dp0"
set PATH=C:\Users\admin\AppData\Local\Programs\Go\bin;%PATH%
go build -o dlog.exe .
if errorlevel 1 exit /b 1
set GOOS=linux
set GOARCH=amd64
go build -o dlog-linux-amd64 .
set GOOS=
set GOARCH=
echo 已生成:
echo   %~dp0dlog.exe
echo   %~dp0dlog-linux-amd64
