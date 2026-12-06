@echo off
setlocal
chcp 65001 >nul
title LegadoBox v1.0.2 - Windows 一键安装
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\install-windows.ps1" %*
set "EXIT_CODE=%ERRORLEVEL%"
echo.
if "%EXIT_CODE%" NEQ "0" (
  echo [提示] 安装未完成（退出码 %EXIT_CODE%），请检查上方输出信息。
)
echo 按任意键关闭窗口...
pause >nul
exit /b %EXIT_CODE%
