@echo off
setlocal
pushd "%~dp0"
where go.exe >nul 2>&1
if errorlevel 1 (
 echo Install Go 1.24.2 or later for Windows x64, then run this file again.
 echo https://go.dev/dl/
 goto :fail
)
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
set "GOTOOLCHAIN=local"
set "GOWORK=off"
set "GOPROXY=off"
echo [1/2] Testing Orbit Rush...
go test -mod=vendor -count=1 ./...
if errorlevel 1 goto :fail
echo [2/2] Compiling the offline Windows x64 game...
if not exist dist mkdir dist
go build -mod=vendor -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o dist\OrbitRush-1.1.exe .
if errorlevel 1 goto :fail
echo Ready: "%CD%\dist\OrbitRush-1.1.exe"
popd
if /i not "%~1"=="--no-pause" pause
exit /b 0
:fail
echo Build failed. See the diagnostic above.
popd
if /i not "%~1"=="--no-pause" pause
exit /b 1
