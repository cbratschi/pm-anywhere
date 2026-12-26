@echo off
setlocal

set "root=%~dp0.."
set "bin=%root%"

if exist "%root%\go.mod" (
    set "bin=%root%\release"
)

if not exist "%bin%\VPIDE.exe" (
    echo VPIDE.exe is missing. In a source checkout, run scripts\build.ps1 first.

    pause

    exit /b 1
)

"%bin%\VPIDE.exe" -launch %* -ide "%root%\web\demos\pascal\COAST.PAS"
