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

    exit /b %missingExecutable%
)

rem A batch file waits for the GUI host and returns its exit status to the shell.
"%bin%\PMAnywhere.exe" -console %*

exit /b %errorlevel%
