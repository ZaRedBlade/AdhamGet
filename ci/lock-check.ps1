#requires -Version 5
<#
  بيتأكد إن قفل التفعيل بيمسك فعلاً على النسخة المبنية، على ويندوز حقيقي.
  بيتنفذ بعد بناء الـinstaller في CI، وأي فشل بيوقف النسخة.
#>
param(
  [string]$Installer     = 'ci/Output/AdhamGet-Setup.exe',
  [string]$ExpectVersion = '1.4.1',
  [int]$Port             = 8099,
  [int]$TestSize         = 3145728
)

$ErrorActionPreference = 'Continue'
$script:failed = 0
function Ok([string]$m)  { Write-Host "PASS: $m" }
function Bad([string]$m) { Write-Host "FAIL: $m"; $script:failed++ }
function Must([bool]$cond, [string]$m) { if ($cond) { Ok $m } else { Bad $m } }

$work = Join-Path $env:RUNNER_TEMP 'aglock'
New-Item -ItemType Directory -Force -Path $work | Out-Null
$appDir = Join-Path $env:LOCALAPPDATA 'Programs\AdhamGet'
$appExe = Join-Path $appDir 'AdhamGet.exe'
$api = 'http://127.0.0.1:6412'
$testUrl = "http://127.0.0.1:$Port/test.bin"

function Port-Open([int]$p, [int]$ms = 400) {
  $c = New-Object System.Net.Sockets.TcpClient
  try {
    $iar = $c.BeginConnect('127.0.0.1', $p, $null, $null)
    if (-not $iar.AsyncWaitHandle.WaitOne($ms)) { return $false }
    $c.EndConnect($iar); return $true
  } catch { return $false } finally { $c.Close() }
}
function Call([string]$method, [string]$uri, [string]$body = '') {
  $r = [pscustomobject]@{ Status = 0; Body = '' }
  try {
    $p = @{ Uri = $uri; Method = $method; UseBasicParsing = $true; TimeoutSec = 20; Headers = @{ 'X-AdhamGet' = '1' } }
    if ($body) { $p['Body'] = $body; $p['ContentType'] = 'application/json' }
    $resp = Invoke-WebRequest @p
    $r.Status = [int]$resp.StatusCode; $r.Body = "$($resp.Content)"
  } catch {
    if ($_.Exception.Response) {
      $r.Status = [int]$_.Exception.Response.StatusCode
      $r.Body = "$($_.ErrorDetails.Message)"
    }
  }
  return $r
}
function Wait-Up([int]$seconds = 60) {
  for ($i = 0; $i -lt $seconds; $i++) { if (Port-Open 6412) { return $true }; Start-Sleep -Seconds 1 }
  return $false
}
function Run-Cli([string]$dataDir, [string]$outDir) {
  New-Item -ItemType Directory -Force -Path $outDir | Out-Null
  $so = Join-Path $work 'cli-out.txt'; $se = Join-Path $work 'cli-err.txt'
  $env:ADHAMGET_DATA = $dataDir
  try {
    $p = Start-Process -FilePath $appExe -ArgumentList @('-cli', $testUrl, '-o', $outDir, '-n', '4') -PassThru -RedirectStandardOutput $so -RedirectStandardError $se
    if (-not $p.WaitForExit(180000)) { throw 'the download did not finish in 180s' }
  } finally { Remove-Item Env:ADHAMGET_DATA -ErrorAction SilentlyContinue }
  return [pscustomobject]@{
    Exit   = $p.ExitCode
    Stdout = ((Get-Content $so -Raw -ErrorAction SilentlyContinue) -replace "`r", ' ')
    Stderr = ((Get-Content $se -Raw -ErrorAction SilentlyContinue) -replace "`r", ' ')
    File   = (Join-Path $outDir 'test.bin')
  }
}

Write-Host '== a local test page, with Range support so the multi-connection engine runs'
$python = (Get-Command python -ErrorAction SilentlyContinue).Source
if (-not $python) { $python = (Get-Command python3 -ErrorAction SilentlyContinue).Source }
if (-not $python) { Bad 'no python on the runner for the test page'; exit 1 }
$srv = Start-Process -FilePath $python -ArgumentList @('ci/testserver.py', '--port', "$Port", '--size', "$TestSize", '--out', (Join-Path $work 'served\test.bin')) -PassThru -WindowStyle Hidden -RedirectStandardOutput (Join-Path $work 'srv.log') -RedirectStandardError (Join-Path $work 'srv.err')
for ($i = 0; $i -lt 60 -and -not (Port-Open $Port); $i++) { Start-Sleep -Milliseconds 500 }
$health = Call 'GET' "http://127.0.0.1:$Port/health"
if ($health.Status -ne 200) { Bad "test page not up: $($health.Status)"; exit 1 }
$served = $health.Body | ConvertFrom-Json
Write-Host "serving $($served.name) size=$($served.size) sha256=$($served.sha256)"

Write-Host '== silent install'
$inst = Start-Process -FilePath $Installer -ArgumentList '/s' -PassThru
if (-not $inst.WaitForExit(300000)) { Bad 'installer did not exit'; exit 1 }
Must ($inst.ExitCode -eq 0) "installer exit code 0 (got $($inst.ExitCode))"
Must (Test-Path $appExe) "AdhamGet.exe is installed at $appExe"
if (-not (Test-Path $appExe)) { exit 1 }
$vi = (Get-Item $appExe).VersionInfo
Write-Host "exe version: file=$($vi.FileVersion) product=$($vi.ProductVersion)"
Must ($vi.FileVersion -eq $ExpectVersion) "exe FileVersion is $ExpectVersion"
Must ($vi.ProductVersion -eq $ExpectVersion) "exe ProductVersion is $ExpectVersion"
$reg = Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\AdhamGet' -ErrorAction SilentlyContinue
Must ($reg -and $reg.DisplayVersion -eq $ExpectVersion) "registry DisplayVersion is $ExpectVersion (got $($reg.DisplayVersion))"
Must ($reg -and $reg.InstallLocation -eq $appDir) 'registry InstallLocation points at the install folder'

Write-Host '== first launch: locked'
if (-not (Wait-Up 90)) { Bad 'the app never listened on 6412'; exit 1 }
$lic = Call 'GET' "$api/api/licence"
Write-Host "GET /api/licence -> $($lic.Status) $($lic.Body)"
$j = $lic.Body | ConvertFrom-Json
Must ($j.ok -eq $false) 'a fresh install is not licensed'
Must ($j.machine_code -match '^MHL(-[A-Z2-7]{4}){4}$') "device code looks right ($($j.machine_code))"
Must ((Call 'GET' "$api/api/list").Status -eq 403) '/api/list is refused before activation'
Must ((Call 'GET' "$api/api/ping").Status -eq 403) '/api/ping is refused before activation'

Write-Host '== close it and open it again: still locked (the check that has to hold)'
Get-Process AdhamGet -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 2
$app = Start-Process -FilePath $appExe -PassThru
if (-not (Wait-Up 90)) { Bad 'the app did not come back up'; exit 1 }
Start-Sleep -Seconds 8   # وقت كافي إنه يكتب ملفاته لوحده زي أول تشغيل حقيقي
$lic2 = Call 'GET' "$api/api/licence"
Write-Host "GET /api/licence -> $($lic2.Status) $($lic2.Body)"
$j2 = $lic2.Body | ConvertFrom-Json
Must ($j2.ok -eq $false) 'still not licensed after a restart'
Must ($j2.licence.code -eq 'missing') "licence code is missing (got $($j2.licence.code))"
$list = (Call 'GET' "$api/api/list").Status
Must ($list -eq 403) '/api/list is still refused after a restart'
Write-Host "data folder: $((Get-ChildItem (Join-Path $env:LOCALAPPDATA 'AdhamGet\data') -File -ErrorAction SilentlyContinue | ForEach-Object { $_.Name }) -join ', ')"

Write-Host '== a download is refused on a data folder the app never used'
$fresh = Join-Path $work 'fresh'; New-Item -ItemType Directory -Force -Path $fresh | Out-Null
$r = Run-Cli $fresh (Join-Path $work 'fresh-out')
Write-Host "exit=$($r.Exit) stderr=$($r.Stderr.Trim())"
Must ($r.Exit -eq 3) 'the command line refuses with exit code 3'
Must (-not (Test-Path $r.File)) 'no download file was written'

Write-Host '== an existing pre-licence user keeps access and can still download'
$legacy = Join-Path $work 'legacy'; New-Item -ItemType Directory -Force -Path $legacy | Out-Null
Set-Content -Path (Join-Path $legacy 'settings.json') -Value '{"dir":"","connections":8,"maxConcurrent":3,"lang":"ar"}' -Encoding utf8
$r2 = Run-Cli $legacy (Join-Path $work 'legacy-out')
Write-Host "exit=$($r2.Exit) stdout=$($r2.Stdout.Trim()) stderr=$($r2.Stderr.Trim())"
Must ($r2.Exit -eq 0) 'the old-version exemption still lets an existing user download'
if (Test-Path $r2.File) {
  $size = (Get-Item $r2.File).Length
  $hash = (Get-FileHash $r2.File -Algorithm SHA256).Hash.ToLower()
  Write-Host "file size=$size sha256=$hash"
  Must ($size -eq $served.size) "downloaded size matches ($size)"
  Must ($hash -eq $served.sha256) 'downloaded content matches the served file'
} else { Bad 'the old-version exemption wrote no file' }

Get-Process AdhamGet -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
if ($srv) { Stop-Process -Id $srv.Id -Force -ErrorAction SilentlyContinue }

Write-Host ''
if ($script:failed -gt 0) { Write-Host "RESULT: $($script:failed) check(s) failed"; exit 1 }
Write-Host 'RESULT: every check passed'
exit 0
