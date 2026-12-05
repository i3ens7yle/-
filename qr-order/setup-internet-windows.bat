@echo off
rem One-time setup: give the shop a public link with Tailscale Funnel (free),
rem so customers can scan the QR codes using any internet connection.
rem Run it again any time to show the link.
cd /d "%~dp0"
net session >nul 2>&1
if errorlevel 1 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
cd /d "%~dp0"
set "TS=%ProgramFiles%\Tailscale\tailscale.exe"
if not exist "%TS%" (
  echo [1/3] Tailscale is not installed yet.
  echo       The download page will open. Install it, log in with your Google account,
  echo       then double-click this file again.
  start "" https://tailscale.com/download/windows
  echo.
  pause
  exit /b
)
"%TS%" status >nul 2>&1
if errorlevel 1 (
  echo [2/3] Tailscale is installed but not logged in.
  echo       Click the Tailscale icon near the clock, choose "Log in",
  echo       log in with your Google account, then double-click this file again.
  echo.
  pause
  exit /b
)
echo [3/3] Turning on the public link...
echo       If a link appears below, hold Ctrl and click it, press "Enable", then come back here.
echo.
"%TS%" funnel --bg 3000
if errorlevel 1 (
  echo.
  echo The public link could not be turned on yet.
  echo If you opened a link and pressed Enable, double-click this file again.
  echo.
  pause
  exit /b
)
powershell -NoProfile -Command "$s = & '%TS%' status --json | ConvertFrom-Json; $u = 'https://' + $s.Self.DNSName.TrimEnd('.'); [IO.File]::WriteAllText('%~dp0public-url.txt', $u); Write-Host ''; Write-Host 'Your shop link:' $u -ForegroundColor Green"
echo.
echo Done. Open the staff screen and press "print QR". The QR codes now use this link.
echo Keep start-windows.bat running while the shop is open.
echo.
pause
