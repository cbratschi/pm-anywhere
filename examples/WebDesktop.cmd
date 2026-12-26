@echo off
setlocal

set "root=%~dp0.."
set "bin=%root%"

if exist "%root%\go.mod" (
    set "bin=%root%\release"
)

if not exist "%bin%\PMAnywhereWeb.exe" (
    echo PMAnywhereWeb.exe is missing. In a source checkout, run scripts\build-web.ps1 first.

    pause

    exit /b 1
)

if not exist "%root%\web\vendor\pm.wasm" (
    echo web\vendor\pm.wasm is missing. In a source checkout, run scripts\build-web.ps1 -Demo first.

    pause

    exit /b 1
)

start "" "%bin%\PMAnywhereWeb.exe" %*
