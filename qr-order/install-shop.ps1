# ติดตั้งระบบสั่งอาหาร QR แบบครั้งเดียวจบ (Windows)
# ทำให้: ลง Node.js + Tailscale, ล็อกอิน, เปิดลิงก์อินเทอร์เน็ต (Funnel),
# ตั้งให้ระบบเปิดเองทุกครั้งที่เปิดคอม (ไม่มีหน้าต่างดำ), ปิดโหมด Sleep, สร้างไอคอนบน Desktop
# รันซ้ำได้ทุกเมื่อ (เช่น หลังอัปเดตไฟล์) จะข้ามขั้นที่ทำแล้วและรีสตาร์ทระบบให้
$ErrorActionPreference = 'Continue'
$Dir = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location -LiteralPath $Dir
$TaskName = 'AmaCamp QR Order'
$Port = 3000

function Test-Admin {
  $id = [Security.Principal.WindowsIdentity]::GetCurrent()
  return ([Security.Principal.WindowsPrincipal]$id).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}
if (-not (Test-Admin)) {
  Start-Process -FilePath 'powershell.exe' -Verb RunAs -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', ('"' + $PSCommandPath + '"'))
  exit
}

Add-Type -AssemblyName PresentationFramework
function Say([string]$text, [string]$icon = 'Information') {
  [void][System.Windows.MessageBox]::Show($text, 'ติดตั้งระบบสั่งอาหาร QR', 'OK', $icon)
}
function Step([string]$text) { Write-Host ''; Write-Host ('==> ' + $text) -ForegroundColor Cyan }
function Done-Exit([int]$code) { Write-Host ''; Read-Host 'Press Enter to close'; exit $code }
function Fail([string]$text) { Write-Host ('FAILED: ' + $text) -ForegroundColor Red; Say $text 'Error'; Done-Exit 1 }
function Refresh-Path { $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User') }
function Has-Winget { return [bool](Get-Command winget -ErrorAction SilentlyContinue) }
function Winget-Install([string]$id) {
  & winget install --id $id -e --silent --accept-package-agreements --accept-source-agreements
  Refresh-Path
}
function Read-Out([string]$file) {
  $t = ''
  foreach ($f in @($file, ($file + '.err'))) { if (Test-Path -LiteralPath $f) { $t += (Get-Content -LiteralPath $f -Raw -ErrorAction SilentlyContinue) } }
  return $t
}

Write-Host 'QR ordering system - one-time setup' -ForegroundColor Green
Write-Host ('Folder: ' + $Dir)

# ไฟล์ที่โหลดจากเน็ต Windows จะติดป้าย "มาจากอินเทอร์เน็ต" ถอดออกเพื่อไม่ให้มีหน้าต่างเตือนทุกครั้งที่เปิดคอม
Get-ChildItem -LiteralPath $Dir -Recurse -File -ErrorAction SilentlyContinue | Unblock-File -ErrorAction SilentlyContinue

# ---------- 1) Node.js ----------
Step 'Step 1/6: Node.js'
Refresh-Path
if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
  if (Has-Winget) { Write-Host 'Installing Node.js, please wait a few minutes...'; Winget-Install 'OpenJS.NodeJS.LTS' }
  if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
    Start-Process 'https://nodejs.org'
    Fail ("ติดตั้ง Node.js อัตโนมัติไม่สำเร็จ`n`nเปิดหน้าเว็บ nodejs.org ให้แล้ว: กดดาวน์โหลดตัว LTS แล้วติดตั้ง (กด Next ไปเรื่อย ๆ ไม่ต้องติ๊กช่อง tools)`n`nเสร็จแล้วดับเบิลคลิก INSTALL-SHOP-WINDOWS.bat อีกครั้ง")
  }
}
Write-Host ('Node.js OK: ' + (& node --version))

# ---------- 2) ไฟล์ระบบ (npm install) ----------
Step 'Step 2/6: System files'
if (-not (Test-Path -LiteralPath (Join-Path $Dir 'node_modules\express'))) {
  Write-Host 'Installing (needs internet)...'
  & npm.cmd install --omit=dev --no-audit --no-fund
  if (-not (Test-Path -LiteralPath (Join-Path $Dir 'node_modules\express'))) { Fail 'ติดตั้งไฟล์ระบบไม่สำเร็จ กรุณาเช็กว่าคอมต่ออินเทอร์เน็ตอยู่ แล้วดับเบิลคลิก INSTALL-SHOP-WINDOWS.bat อีกครั้ง' }
}
Write-Host 'System files OK'

# หยุดระบบตัวเก่า (ถ้าเปิดอยู่) เพื่อเริ่มใหม่ด้วยไฟล์ล่าสุด
Stop-ScheduledTask -TaskName $TaskName -ErrorAction SilentlyContinue
Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object { $_.CommandLine -and ($_.CommandLine -like '*run-server.ps1*') } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
Get-CimInstance Win32_Process -Filter "Name='node.exe'" -ErrorAction SilentlyContinue | Where-Object { $_.CommandLine -and ($_.CommandLine -like '*server.js*') } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }

# ---------- 3) Tailscale ----------
Step 'Step 3/6: Tailscale (public link)'
$ts = Join-Path $env:ProgramFiles 'Tailscale\tailscale.exe'
if (-not (Test-Path -LiteralPath $ts)) {
  if (Has-Winget) { Write-Host 'Installing Tailscale...'; Winget-Install 'tailscale.tailscale' }
  if (-not (Test-Path -LiteralPath $ts)) {
    Start-Process 'https://tailscale.com/download/windows'
    Fail ("ติดตั้ง Tailscale อัตโนมัติไม่สำเร็จ`n`nเปิดหน้าดาวน์โหลดให้แล้ว: กด Download แล้วติดตั้ง`n`nเสร็จแล้วดับเบิลคลิก INSTALL-SHOP-WINDOWS.bat อีกครั้ง")
  }
}
function TS-State {
  try { return ((& $ts status --json 2>$null | Out-String) | ConvertFrom-Json).BackendState } catch { return '' }
}
for ($i = 0; $i -lt 30 -and -not (TS-State); $i++) { Start-Sleep -Seconds 1 }

if ((TS-State) -ne 'Running') {
  Write-Host 'Logging in to Tailscale...'
  $lo = Join-Path $env:TEMP 'qr-ts-login.txt'
  Remove-Item -LiteralPath $lo, ($lo + '.err') -ErrorAction SilentlyContinue
  $null = Start-Process -FilePath $ts -ArgumentList @('up', '--unattended') -RedirectStandardOutput $lo -RedirectStandardError ($lo + '.err') -NoNewWindow -PassThru
  $url = $null
  for ($i = 0; $i -lt 40 -and -not $url; $i++) {
    Start-Sleep -Seconds 1
    if ((TS-State) -eq 'Running') { break }
    if ((Read-Out $lo) -match 'https://login\.tailscale\.com/\S+') { $url = $Matches[0] }
  }
  if ($url) {
    Start-Process $url
    Say ("หน้าเว็บล็อกอิน Tailscale เปิดขึ้นแล้ว`n`n1) กด Sign in with Google แล้วเลือกบัญชีของร้าน`n2) กด Connect / Continue จนขึ้นว่าสำเร็จ`n3) กลับมากด OK ที่หน้าต่างนี้")
  }
  for ($i = 0; $i -lt 180 -and (TS-State) -ne 'Running'; $i++) { Start-Sleep -Seconds 1 }
  if ((TS-State) -ne 'Running') { Fail 'ยังล็อกอิน Tailscale ไม่สำเร็จ ดับเบิลคลิก INSTALL-SHOP-WINDOWS.bat อีกครั้งแล้วล็อกอินในหน้าเว็บที่เปิดขึ้น' }
} else {
  & $ts set --unattended 2>$null | Out-Null
}
Write-Host 'Tailscale OK'

# ---------- 4) เปิดลิงก์อินเทอร์เน็ต (Funnel) ----------
Step 'Step 4/6: Public link'
$fo = Join-Path $env:TEMP 'qr-ts-funnel.txt'
Remove-Item -LiteralPath $fo, ($fo + '.err') -ErrorAction SilentlyContinue
$fp = Start-Process -FilePath $ts -ArgumentList @('funnel', '--bg', "$Port") -RedirectStandardOutput $fo -RedirectStandardError ($fo + '.err') -NoNewWindow -PassThru
$asked = $false
for ($i = 0; $i -lt 300 -and -not $fp.HasExited; $i++) {
  Start-Sleep -Seconds 1
  if (-not $asked -and ((Read-Out $fo) -match 'https://login\.tailscale\.com/f/\S+')) {
    $asked = $true
    Start-Process $Matches[0]
    Say ("ต้องกดอนุญาตลิงก์อินเทอร์เน็ต 1 ครั้ง`n`nหน้าเว็บเปิดขึ้นแล้ว: กดปุ่ม Enable (ถ้ามีหลายปุ่ม กดทุกปุ่ม) จนขึ้นว่า Funnel is ready to use`n`nแล้วกลับมากด OK")
  }
}
if (-not $fp.HasExited) { try { $fp.Kill() } catch {} }
$fstat = (& $ts funnel status 2>&1 | Out-String)
if ($fstat -notmatch 'Funnel on') {
  Write-Host (Read-Out $fo)
  Fail 'เปิดลิงก์อินเทอร์เน็ตไม่สำเร็จ ดับเบิลคลิก INSTALL-SHOP-WINDOWS.bat อีกครั้ง ถ้ามีหน้าเว็บเปิดขึ้น ให้กด Enable'
}
$dns = (((& $ts status --json | Out-String) | ConvertFrom-Json).Self.DNSName).TrimEnd('.')
$public = 'https://' + $dns
[IO.File]::WriteAllText((Join-Path $Dir 'public-url.txt'), $public)
Write-Host ('Public link: ' + $public) -ForegroundColor Green

# ---------- 5) ให้ระบบเปิดเองทุกครั้งที่เปิดคอม ----------
Step 'Step 5/6: Auto start'
$runner = Join-Path $Dir 'run-server.ps1'
$action = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument ('-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File "' + $runner + '"') -WorkingDirectory $Dir
$user = $env:USERDOMAIN + '\' + $env:USERNAME
$trigger = New-ScheduledTaskTrigger -AtLogOn -User $user
$principal = New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Force | Out-Null
Start-ScheduledTask -TaskName $TaskName
$ok = $false
for ($i = 0; $i -lt 60; $i++) {
  try { Invoke-WebRequest -Uri ('http://localhost:' + $Port + '/api/menu') -UseBasicParsing -TimeoutSec 3 | Out-Null; $ok = $true; break } catch { Start-Sleep -Seconds 1 }
}
if (-not $ok) { Fail ("ระบบเปิดไม่ขึ้น`n`nเปิดไฟล์ data\server.log ในโฟลเดอร์ระบบ แล้วถ่ายรูปส่งมาให้ช่วยดู") }
Write-Host 'System is running' -ForegroundColor Green

# ---------- 6) ไม่ให้คอมหลับ + ไอคอนบน Desktop ----------
Step 'Step 6/6: Power and shortcuts'
& powercfg /change standby-timeout-ac 0 | Out-Null
& powercfg /change hibernate-timeout-ac 0 | Out-Null
$desk = [Environment]::GetFolderPath('Desktop')
$links = [ordered]@{
  'หน้าจอพนักงาน' = '/staff'
  'พิมพ์ QR โต๊ะ' = '/qr'
  'รายงานยอดขาย' = '/report'
}
foreach ($k in $links.Keys) {
  $body = "[InternetShortcut]`r`nURL=http://localhost:$Port" + $links[$k] + "`r`n"
  [IO.File]::WriteAllText((Join-Path $desk ($k + '.url')), $body)
}
Write-Host 'Done' -ForegroundColor Green

Start-Process ('http://localhost:' + $Port + '/staff')
Say ("ติดตั้งเสร็จแล้ว`n`nลิงก์ร้าน (ลูกค้าใช้เน็ตมือถือได้):`n" + $public + "`n`nต่อไปแค่เปิดคอมแล้วล็อกอิน Windows ระบบจะทำงานเองทุกครั้ง ไม่ต้องกดอะไร`n`nบน Desktop มีไอคอนให้แล้ว:`n- หน้าจอพนักงาน`n- พิมพ์ QR โต๊ะ`n- รายงานยอดขาย`n`nอย่าลืมตั้ง PIN ใหม่ในหน้าจอพนักงาน")
Done-Exit 0
