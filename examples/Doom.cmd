@echo off
setlocal

set "missingExecutable=1"

set "root=%~dp0.."
set "bin=%root%"

if exist "%root%\go.mod" (
    set "bin=%root%\release"
)

if not exist "%bin%\PMAnywhere.exe" (
    echo PMAnywhere.exe is missing. In a source checkout, run scripts\build.ps1 first.

    pause

    exit /b %missingExecutable%
)

"%bin%\PMAnywhere.exe" -launch -example doom %*
