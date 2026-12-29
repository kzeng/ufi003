@echo off
setlocal
pushd "%~dp0" || exit /b 1
chcp 65001 >nul
set "PYTHONUTF8=1"
python.exe -B deploy.py install
if errorlevel 1 (echo Setup did not finish. Check the message above.) else (echo Check WiFi status with python.exe deploy.py status in about one minute. The setup hotspot closes when connected.)
popd
pause
