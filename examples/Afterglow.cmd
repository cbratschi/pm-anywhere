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

set "program=%root%\web\demos\pascal\COAST.EXE"

if not exist "%program%" (
    echo Could not find the bundled Afterglow demo.

    pause

    exit /b 1
)

"%bin%\PMAnywhere.exe" -launch %* "%program%"
