@echo off
setlocal

set "root=%~dp0.."
set "bin=%root%"

if exist "%root%\go.mod" (
    set "bin=%root%\release"
)

if not exist "%bin%\PMAnywhere.exe" (
    echo PMAnywhere.exe is missing. In a source checkout, run scripts\build.ps1 first.

    pause

    exit /b 1
)

if not exist "%root%\apps\bitmap.zip" (
    echo apps\bitmap.zip is missing. In a source checkout, run scripts\get-apps.ps1 -More first.

    pause

    exit /b 1
)

"%bin%\PMAnywhere.exe" -launch -bitmap %*
