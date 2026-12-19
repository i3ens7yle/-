@echo off
rem Allow phones on the shop Wi-Fi to reach the ordering system (TCP port 3000).
rem Needs administrator rights: Windows will ask for permission.
net session >nul 2>&1
if errorlevel 1 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
netsh advfirewall firewall delete rule name="QR Order 3000" >nul 2>&1
netsh advfirewall firewall add rule name="QR Order 3000" dir=in action=allow protocol=TCP localport=3000 profile=any
if errorlevel 1 (
  echo Could not add the firewall rule.
) else (
  echo Done. Phones on the shop Wi-Fi can now open the menu.
)
echo.
pause
