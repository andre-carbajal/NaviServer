@echo off
setlocal

echo "Cleaning up previous build..."
if exist dist (
    rmdir /s /q dist
)

echo "Building web frontend..."
pushd web
call npm install --ignore-scripts
call npm run build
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

echo "Building default Java plugin..."
mkdir dist\plugins\minecraft-java
call go build -ldflags "%LDFLAGS%" -v -o dist\plugins\minecraft-java\minecraft-java.exe .\cmd\plugins\minecraft-java

call dist\plugins\minecraft-java\minecraft-java.exe --write-ui dist\plugins\minecraft-java
call dist\plugins\minecraft-java\minecraft-java.exe --write-assets dist\plugins\minecraft-java
call dist\plugins\minecraft-java\minecraft-java.exe --manifest > dist\plugins\minecraft-java\manifest.json

for /f "delims=" %%i in ('go env GOARCH') do set TARGET_ARCH=%%i
if "%TARGET_ARCH%"=="amd64" (
    echo "Building default Bedrock plugin (Windows amd64)..."
    mkdir dist\plugins\minecraft-bedrock
    call go build -ldflags "%LDFLAGS%" -v -o dist\plugins\minecraft-bedrock\minecraft-bedrock.exe .\cmd\plugins\minecraft-bedrock
    call dist\plugins\minecraft-bedrock\minecraft-bedrock.exe --write-ui dist\plugins\minecraft-bedrock
    call dist\plugins\minecraft-bedrock\minecraft-bedrock.exe --write-assets dist\plugins\minecraft-bedrock
    call dist\plugins\minecraft-bedrock\minecraft-bedrock.exe --manifest > dist\plugins\minecraft-bedrock\manifest.json
)

echo "Building CLI..."
call go build -ldflags "%LDFLAGS%" -v -o dist\naviserver-cli.exe .\cmd\cli

echo "Build finished successfully!"
endlocal
