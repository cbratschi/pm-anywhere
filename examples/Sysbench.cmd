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

if not exist "%root%\apps\sysb095d.zip" (
    echo apps\sysb095d.zip is missing. In a source checkout, run scripts\get-apps.ps1 -Sysbench first.

    pause

    exit /b 1
)

"%bin%\PMAnywhere.exe" -launch %* -member SYSBENCH.EXE "%root%\apps\sysb095d.zip"
