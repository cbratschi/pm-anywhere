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

if not exist "%root%\apps\pmvos2e_323.exe" (
    echo Place the PMView Pro trial installer in apps\pmvos2e_323.exe.

    pause

    exit /b 1
)

if "%~1"=="" (
    "%bin%\PMAnywhere.exe" -launch "%root%\apps\pmvos2e_323.exe" "%root%\apps\SPIRAL.BMP" "%root%\apps\JULIA.BMP"
) else (
    "%bin%\PMAnywhere.exe" -launch "%root%\apps\pmvos2e_323.exe" %*
)
