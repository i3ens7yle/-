@echo off
rem One-time setup for the QR ordering system. Safe to run again (also restarts the system).
cd /d "%~dp0"
echo Starting setup... Windows will ask for permission: press Yes.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0install-shop.ps1"
