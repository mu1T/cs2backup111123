@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

echo ========================================================
echo   CS2 Config Backup ^& Sync - Portable Production Build
echo ========================================================

cd /d "%~dp0"

:: Check Go environment
where go >nul 2>&1
if errorlevel 1 (
    if exist "C:\Program Files\Go\bin\go.exe" (
        set "PATH=%PATH%;C:\Program Files\Go\bin"
    ) else (
        echo [ERROR] Go compiler not found! Please ensure Go is installed and in PATH.
        exit /b 1
    )
)

:: Check pnpm / npm environment
set "PKG_MGR=pnpm"
where pnpm >nul 2>&1
if errorlevel 1 (
    where npm >nul 2>&1
    if errorlevel 1 (
        if exist "C:\Program Files\nodejs\npm.cmd" (
            set "PKG_MGR=C:\Program Files\nodejs\npm.cmd"
        ) else (
            echo [ERROR] Neither pnpm nor npm found! Please ensure Node.js is installed.
            exit /b 1
        )
    ) else (
        set "PKG_MGR=npm"
    )
)

:: Resolve application version: CLI arg -> latest git tag -> wails.json productVersion
set "APP_VERSION=%~1"
if "!APP_VERSION!"=="" (
    for /f "delims=" %%V in ('git describe --tags --abbrev^=0 2^>nul') do set "APP_VERSION=%%V"
)
if "!APP_VERSION!"=="" (
    for /f "delims=" %%V in ('powershell -NoProfile -Command "(Get-Content -Raw 'wails.json' | ConvertFrom-Json).info.productVersion" 2^>nul') do set "APP_VERSION=%%V"
)
if "!APP_VERSION!"=="" set "APP_VERSION=0.0.0"

:: Strip leading v/V prefix if present
if /i "!APP_VERSION:~0,1!"=="v" set "APP_VERSION=!APP_VERSION:~1!"

:: Strip prerelease/build metadata (-... / +...) for Windows numeric --file-version
set "FILE_VERSION="
for /f "tokens=1 delims=-+" %%V in ("!APP_VERSION!") do set "FILE_VERSION=%%V"
if "!FILE_VERSION!"=="" set "FILE_VERSION=0.0.0"

echo   Version: !APP_VERSION! (file-version: !FILE_VERSION!)
echo ========================================================

:: 1. Build frontend bundle
echo [1/3] Building production frontend bundle via Vite...
set "PNPM_UPDATE_NOTIFIER=false"
cd frontend
call !PKG_MGR! run build
if errorlevel 1 (
    echo [ERROR] Frontend build failed!
    cd ..
    exit /b 1
)
cd ..

:: 2. Always regenerate Windows resource syso with current version, icon and manifest
echo [2/3] Generating Windows resources (rsrc_windows_amd64.syso) for version !APP_VERSION!...
where go-winres >nul 2>&1
if errorlevel 1 (
    if exist "%USERPROFILE%\go\bin\go-winres.exe" (
        set "PATH=%PATH%;%USERPROFILE%\go\bin"
    ) else (
        echo Installing go-winres to compile Windows application resources...
        go install github.com/tc-hib/go-winres@latest
        if errorlevel 1 (
            echo [ERROR] Failed to install go-winres!
            exit /b 1
        )
        set "PATH=%PATH%;%USERPROFILE%\go\bin"
    )
)
go-winres simply --arch amd64 --icon img/app_icon.ico --manifest gui --product-version !APP_VERSION! --file-version !FILE_VERSION! --product-name "CS2 Config Backup & Sync" --file-description "CS2 Config Backup & Sync Desktop Application" --copyright "Copyright 2026" --original-filename cs2backup.exe
if errorlevel 1 (
    echo [ERROR] go-winres resource generation failed!
    exit /b 1
)

:: 3. Compile portable Windows executable with injected version
echo [3/3] Compiling portable single-file executable cs2backup.exe...
go build -tags "desktop,production" -ldflags "-s -w -H windowsgui -X cs2backup/internal/version.Version=!APP_VERSION!" -o cs2backup.exe .
if errorlevel 1 (
    echo [ERROR] Go compilation failed!
    exit /b 1
)

if not exist "cs2backup.exe" goto :notfound

for %%F in (cs2backup.exe) do set size=%%~zF
set /a sizeMB=!size! / 1048576
echo ========================================================
echo   BUILD SUCCESSFUL!
echo   Version: !APP_VERSION!
echo   Output:  %~dp0cs2backup.exe
echo   Size:    !size! bytes [~!sizeMB! MB]
echo ========================================================
exit /b 0

:notfound
echo [ERROR] cs2backup.exe not found after build.
exit /b 1
