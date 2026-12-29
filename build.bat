@echo off
setlocal

echo "Cleaning up previous build..."
if exist dist (
    rmdir /s /q dist
)

echo "Building web frontend..."
pushd web
bun install --frozen-lockfile --ignore-scripts
if errorlevel 1 exit /b %errorlevel%
bun run build
if errorlevel 1 exit /b %errorlevel%
popd

mkdir dist\web_dist
xcopy /s /e /i /y web\dist\* dist\web_dist\

echo "Building Go backend..."
set VERSION=%NAVISERVER_VERSION%
if "%VERSION%"=="" (
    set VERSION=dev
)
echo "Building version: v%VERSION%"
set LDFLAGS=-X "naviserver/internal/updater.CurrentVersion=v%VERSION%"

echo "Building server..."
call go build -ldflags "-H=windowsgui %LDFLAGS%" -v -o dist\naviserver-server.exe .\cmd\server

echo "Fetching official plugins..."
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\fetch-official-plugins.ps1 -Os windows -Arch amd64 -OutDir dist\plugins
if errorlevel 1 exit /b %errorlevel%

echo "Building CLI..."
call go build -ldflags "%LDFLAGS%" -v -o dist\naviserver-cli.exe .\cmd\cli

echo "Build finished successfully!"
endlocal
