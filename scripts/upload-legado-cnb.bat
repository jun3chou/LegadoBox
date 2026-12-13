@echo off
chcp 65001 >nul
set "PYTHONUTF8=1"
where python >nul 2>nul
if errorlevel 1 (
  py -3 "%~dp0upload-legado-cnb.py" %*
) else (
  python "%~dp0upload-legado-cnb.py" %*
)
echo.
pause
