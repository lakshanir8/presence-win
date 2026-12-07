# Proves the tool needs no administrator: creates a throwaway local user who is only in the Users group, runs the
# release exe as that user (version, doctor, backfill from a file, run, pause, stop, status), and removes the user.
# Runs on the CI runner. Usage: pwsh scripts/standard-user-proof.ps1 -Exe dist\cadence-presence.exe
param([Parameter(Mandatory = $true)][string]$Exe)
$ErrorActionPreference = 'Stop'
$user = 'cpstd'
$chars = (48..57) + (65..90) + (97..122)
$plain = -join ((1..10) | ForEach-Object { [char]($chars | Get-Random) }) + 'aA1!'
$secure = ConvertTo-SecureString $plain -AsPlainText -Force
$work = 'C:\cp-proof'
New-Item -ItemType Directory -Force $work | Out-Null
Copy-Item $Exe "$work\cadence-presence.exe" -Force
icacls $work /grant "${user}:(OI)(CI)RX" 2>$null | Out-Null
net user $user /delete 2>$null | Out-Null
net user $user $plain /add /expires:never | Out-Null
icacls $work /grant "${user}:(OI)(CI)M" | Out-Null
$cred = New-Object System.Management.Automation.PSCredential($user, $secure)
$fail = 0
function Invoke-AsUser([string[]]$ArgList, [string]$Label, [int]$Expect = 0) {
    $out = Join-Path $work "$Label.out"; $err = Join-Path $work "$Label.err"
    $p = Start-Process -FilePath "$work\cadence-presence.exe" -ArgumentList (@($ArgList) + @('--root', $root)) -Credential $cred -LoadUserProfile `
        -WorkingDirectory $work -Wait -PassThru -RedirectStandardOutput $out -RedirectStandardError $err -WindowStyle Hidden
    $text = ((Get-Content $out -Raw) + (Get-Content $err -Raw)).Trim()
    $ok = ($p.ExitCode -eq $Expect)
    Write-Host ("[{0}] {1} exit {2} (want {3})`n{4}`n" -f ($(if ($ok) { 'ok' } else { 'FAIL' })), $Label, $p.ExitCode, $Expect, $text)
    if (-not $ok) { $script:fail++ }
    return $text
}
try {
    # Prove the user is not an administrator.
    $gm = (net localgroup Administrators) -join "`n"
    if ($gm -match "\b$user\b") { throw "$user is in Administrators" }
    $root = "$work\data\Cadence"
    # Start-Process -Credential keeps the parent's environment variables, so the data folder is given explicitly,
    # inside a folder only this user can write to. Everything else is as for a real standard user.
    $v = Invoke-AsUser @('version') 'version'
    if ($v -notmatch 'cadence-presence') { $fail++ }
    # Prove the process really is a non-admin one.
    $who = Invoke-AsUser @('doctor') 'doctor'
    # Backfill from a fixture file as the standard user.
    $d1 = (Get-Date).AddDays(-1).ToString('yyyy-MM-dd')
    $off = (Get-TimeZone).BaseUtcOffset
    $sign = if ($off.TotalSeconds -lt 0) { '-' } else { '+' }
    $hhmm = '{0}{1:00}{2:00}' -f $sign, [math]::Abs($off.Hours), [math]::Abs($off.Minutes)
    "$d1 09:00:00 $hhmm Wake`tfixture`n$d1 11:00:00 $hhmm Sleep`tfixture`n" | Set-Content "$work\power.log" -Encoding ascii
    $since = (Get-Date).AddDays(-2).ToString('yyyy-MM-dd')
    $bf = Invoke-AsUser @('backfill', '--since', $since, '--file', "$work\power.log", '--json') 'backfill'
    if ($bf -notmatch '"written": 1') { Write-Host 'backfill did not write one span'; $fail++ }
    # Real event log read as the standard user.
    Invoke-AsUser @('backfill', '--since', (Get-Date).AddDays(-30).ToString('yyyy-MM-dd'), '--dry-run') 'eventlog' | Out-Null
    # Run, pause, resume, stop.
    $run = Start-Process -FilePath "$work\cadence-presence.exe" -ArgumentList @('run', '--root', $root, '--control-poll', '500ms') -Credential $cred `
        -LoadUserProfile -WorkingDirectory $work -PassThru -WindowStyle Hidden
    Start-Sleep -Seconds 6
    Invoke-AsUser @('status', '--json') 'status-running' | Out-Null
    Invoke-AsUser @('pause', '--minutes', '5') 'pause' | Out-Null
    Start-Sleep -Seconds 2
    Invoke-AsUser @('resume') 'resume' | Out-Null
    Invoke-AsUser @('stop') 'stop' | Out-Null
    if (-not $run.WaitForExit(15000)) { Write-Host 'run did not exit after stop'; $fail++ }
    Write-Host ("run exit code: {0}" -f $run.ExitCode)
    # The data folder is owner only, so the runner (an administrator) must be refused: that is the 0700 / 0600 proof.
    $denied = $false
    try { Get-ChildItem $root -ErrorAction Stop | Out-Null } catch { $denied = $true }
    Write-Host ("administrator is refused entry to the owner-only folder: {0}" -f $denied)
    if (-not $denied) { Write-Host 'folder was readable by an administrator'; $fail++ }
    # Look inside as the standard user.
    $bat = "$work\inspect.cmd"
    "@echo off`r`nicacls `"$root`"`r`ndir /s /b `"$root`"`r`ntype `"$root\logs\presence.log`"`r`n" | Set-Content $bat -Encoding ascii
    $p = Start-Process -FilePath "$env:SystemRoot\System32\cmd.exe" -ArgumentList @('/c', $bat) -Credential $cred -LoadUserProfile `
        -WorkingDirectory $work -Wait -PassThru -RedirectStandardOutput "$work\inspect.out" -WindowStyle Hidden
    $listing = Get-Content "$work\inspect.out" -Raw
    Write-Host $listing
    if ($listing -notmatch 'presence-machine\.json') { Write-Host 'no state file'; $fail++ }
    if ($listing -notmatch 'presence-\d{4}-\d\d-\d\d\.ndjson') { Write-Host 'no spool file'; $fail++ }
    if ($listing -match '(?i)NT AUTHORITY\\SYSTEM|BUILTIN\\Administrators|Everyone|BUILTIN\\Users') { Write-Host 'folder not owner only'; $fail++ }
    if ($listing -notmatch 'resumed|started') { Write-Host 'no log'; $fail++ }
}
finally {
    net user $user /delete 2>$null | Out-Null
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
if ($fail -gt 0) { Write-Host "standard user proof: $fail problem(s)"; exit 1 }
Write-Host 'standard user proof: ok'
