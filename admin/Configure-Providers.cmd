@echo off
setlocal
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy RemoteSigned -File "%~dp0Initialize-Admin.ps1" -Providers
set "RC=%ERRORLEVEL%"
pause
exit /b %RC%
