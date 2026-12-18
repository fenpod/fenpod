@echo off
REM Enable Remote Desktop (dev VM, NAT :3389). Agent bootstrap already does this;
REM this hook is a native fallback when FirstLogon runs before SetupComplete.
setlocal EnableExtensions
set "TS=HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server"
reg add "%TS%" /v fDenyTSConnections /t REG_DWORD /d 0 /f >nul
reg add "%TS%\WinStations\RDP-Tcp" /v UserAuthentication /t REG_DWORD /d 0 /f >nul
netsh advfirewall firewall set rule group="remote desktop" new enable=Yes >nul 2>nul
if errorlevel 1 netsh advfirewall firewall add rule name="Fenpod RDP" dir=in action=allow protocol=TCP localport=3389 >nul 2>nul
exit /b 0
