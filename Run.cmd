@echo off
setlocal
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoLogo -NoProfile -File "%~dp0tools\Run.ps1" %*
set "result=%errorlevel%"
if "%~1"=="" pause
exit /b %result%
