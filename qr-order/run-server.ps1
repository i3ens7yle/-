# เปิดระบบเบื้องหลัง (ถูกเรียกอัตโนมัติตอนเปิดคอม) ไม่มีหน้าต่างให้เผลอปิด
# ถ้าระบบหยุดเอง จะเปิดใหม่ให้ใน 5 วินาที / บันทึกการทำงานอยู่ที่ data\server.log
$Dir = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location -LiteralPath $Dir
$data = Join-Path $Dir 'data'
New-Item -ItemType Directory -Force -Path $data | Out-Null
$env:QR_LOG = Join-Path $data 'server.log'
while ($true) {
  if (Get-NetTCPConnection -LocalPort 3000 -State Listen -ErrorAction SilentlyContinue) { Start-Sleep -Seconds 30; continue }
  $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
  $node = (Get-Command node -ErrorAction SilentlyContinue).Source
  if (-not $node) { $node = Join-Path $env:ProgramFiles 'nodejs\node.exe' }
  try {
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $node
    $psi.Arguments = 'server.js'
    $psi.WorkingDirectory = $Dir
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $p = [System.Diagnostics.Process]::Start($psi)
    $p.WaitForExit()
  } catch {
    Add-Content -LiteralPath $env:QR_LOG -Value ('[run-server] ' + $_.Exception.Message)
  }
  Start-Sleep -Seconds 5
}
