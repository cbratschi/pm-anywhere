@echo off
setlocal

set "root=%~dp0.."
set "bin=%root%"
set "source=%root%\web\demos\pascal\CONTROLS.PAS"

if exist "%root%\go.mod" (
    set "bin=%root%\release"
)

if not exist "%bin%\vpc.exe" goto missing
if not exist "%bin%\pm.exe" goto missing
if not exist "%source%" goto missing

rem Wait for the guest to exit before removing its private LX file.
set "work=%TEMP%\pm-controls-%RANDOM%-%RANDOM%"
mkdir "%work%" || exit /b 1

"%bin%\vpc.exe" -o "%work%\CONTROLS.EXE" "%source%"
if errorlevel 1 goto cleanup

"%bin%\pm.exe" %* "%work%\CONTROLS.EXE"

:cleanup
set "result=%errorlevel%"
if exist "%work%\CONTROLS.EXE" del "%work%\CONTROLS.EXE"
rmdir "%work%"

exit /b %result%

:missing
echo PM Controls requires vpc.exe, pm.exe and web\demos\pascal\CONTROLS.PAS.
echo In a source checkout, run scripts\build.ps1 first.

pause

exit /b 1
