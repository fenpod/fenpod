@echo off
REM Specialize pass launcher (unattend RunSynchronous Order 2). Keep Path in unattend.xml short.
setlocal EnableExtensions
net session >nul 2>&1
if not %ERRORLEVEL%==0 (
    echo Fenpod staging needs Administrator - approve the UAC prompt.
    powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -Command ^
        "Start-Process -FilePath '%~f0' -Verb RunAs -Wait"
    exit /b %ERRORLEVEL%
)
set "LOGDIR=C:\ProgramData\fenpod\logs"
set "LOG=%LOGDIR%\unattended-install.log"
if not exist "%LOGDIR%" mkdir "%LOGDIR%" 2>nul
>>"%LOG%" echo [%date% %time%] [CMD] fenpod-stage.cmd start root=%~dp0 (elevated)
REM Do not redirect PowerShell to %%LOG%% (sharing violation with Fenpod-SetupLog.ps1).
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0Stage-FenpodProvisioning.ps1"
set "EC=%ERRORLEVEL%"
>>"%LOG%" echo [%date% %time%] [CMD] fenpod-stage.cmd exit %EC%
if not %EC%==0 (
    echo fenpod-stage failed with exit %EC%. See %LOG%
)
exit /b %EC%
