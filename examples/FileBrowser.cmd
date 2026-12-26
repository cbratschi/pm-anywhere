@echo off
setlocal

set "root=%~dp0.."
set "bin=%root%"

if exist "%root%\go.mod" (
    set "bin=%root%\release"
)

if not exist "%bin%\PMAnywhere.exe" (
    echo PMAnywhere.exe is missing. In a source checkout, run scripts\build.ps1 from the project folder first.

    pause

    exit /b 1
)

if not exist "%root%\apps\fbrowser.zip" (
    echo apps\fbrowser.zip is missing. In a source checkout, run scripts\get-apps.ps1 from the project folder first.

    pause

    exit /b 1
)

"%bin%\PMAnywhere.exe" -launch -file-browser %*
