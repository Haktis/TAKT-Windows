# Run against an extracted copy of the exact release archive.
$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ("TAKT clean " + [guid]::NewGuid().ToString("N"))
$folder = Join-Path $root 'TAKT'
$exe = Join-Path $folder 'TAKT.exe'
$base = 'http://127.0.0.1:7470'
$process = $null
Add-Type -Namespace Native -Name Desktop -MemberDefinition @'
[System.Runtime.InteropServices.DllImport("user32.dll",CharSet=System.Runtime.InteropServices.CharSet.Unicode)]
public static extern System.IntPtr FindWindow(string cls, string name);
[System.Runtime.InteropServices.DllImport("user32.dll")]
public static extern bool PostMessage(System.IntPtr hwnd, uint msg, System.IntPtr w, System.IntPtr l);
[System.Runtime.InteropServices.DllImport("user32.dll")]
public static extern uint GetWindowThreadProcessId(System.IntPtr hwnd, out uint pid);
'@

function Start-Desktop {
    $script:process = Start-Process -PassThru -FilePath $exe -ArgumentList '--no-open'
    for ($i = 0; $i -lt 100; $i++) {
        if ($process.HasExited) { throw "Tray exited early, code $($process.ExitCode)" }
        $window = [Native.Desktop]::FindWindow('TAKT.Desktop','TAKT')
        [uint32]$owner = 0
        [void][Native.Desktop]::GetWindowThreadProcessId($window, [ref]$owner)
        if ($window -and $owner -eq $process.Id) {
            $script:handle = $window
            return Invoke-RestMethod "$base/api/portable" -NoProxy -TimeoutSec 6
        }
        Start-Sleep -Milliseconds 250
    }
    throw "Tray window did not appear"
}

function Close-Desktop {
    if (![Native.Desktop]::PostMessage($handle,0x10,[IntPtr]::Zero,[IntPtr]::Zero)) { throw "Cannot close tray" }
    if (!$process.WaitForExit(20000) -or $process.ExitCode -ne 0) { throw "Tray shutdown failed" }
    Start-Sleep -Seconds 1
    $left = Get-Process -Name JackettConsole,TorrServer,mpv,python -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -and $_.Path.StartsWith($folder) }
    if ($left) { throw "A helper is still running" }
}

function Set-Network($url) {
    $json = @{proxy=$url} | ConvertTo-Json
    return Invoke-RestMethod "$base/api/portable" -NoProxy -TimeoutSec 20 -Method Post -Body $json -ContentType 'application/json' -Headers @{Origin=$base}
}

function Wait-Services($route) {
    $end = (Get-Date).AddSeconds(90)
    do {
        $state = Invoke-RestMethod "$base/api/status" -NoProxy -TimeoutSec 9
        $shared = @($state.indexers | Where-Object { $_.automatic }).Count
        if ($state.engine -and $state.mpv -and $state.probe -and $state.indexers.Count -ge 10 -and
            $state.network.catalogue -eq $route -and $state.network.engine -eq 'direct' -and
            (($route -eq 'proxy' -and $shared -ge 10) -or ($route -eq 'direct' -and $shared -eq 0))) {
            Write-Host "Engine and bundled tools ready, $($state.indexers.Count) indexers, $shared paired, catalogue $route"
            return
        }
        Start-Sleep -Seconds 1
    } while ((Get-Date) -lt $end)
    throw "Services unavailable, engine $($state.engine), indexers $($state.indexers.Count), paired $shared"
}

try {
    if ([Native.Desktop]::FindWindow('TAKT.Desktop','TAKT') -ne [IntPtr]::Zero) { throw 'Close the existing copy before running this test' }
    New-Item -ItemType Directory -Path $root | Out-Null
    tar.exe -xf TAKT-Windows-x64.zip -C $root
    if ($LASTEXITCODE -ne 0 -or !(Test-Path $exe) -or (Test-Path "$folder\data")) { throw 'Bad archive layout' }
    if (Test-Path .\TAKT-check.exe) {
        $env:TAKT_BUNDLE_TEST = $folder
        & .\TAKT-check.exe '-test.run' '^Test(WindowsBundle|Portable.*|RouteFallbackAndHistory|AccountAndChallengePinning|AutoFetchAndOfflinePin|SeparateDownloadTicket)$' '-test.v' '-test.timeout' 100s
        if ($LASTEXITCODE -ne 0) { throw 'Playback or routing test failed' }
    }
    & "$folder\runtime\sampler\python.exe" -I -B "$PSScriptRoot\peer_check.py" $folder
    if ($LASTEXITCODE -ne 0) { throw 'Loopback peer test failed' }
    $fresh = Start-Desktop
    if (!$fresh.portable -or !$fresh.setup) { throw 'Expected initial network setup' }
    $notes = Invoke-WebRequest "$base/changelog" -NoProxy -TimeoutSec 5
    if (!$notes.Content.Contains('Ballistic')) { throw 'Missing changelog' }
    $initial = Invoke-RestMethod "$base/api/preferences" -NoProxy -TimeoutSec 5
    if ($initial.uiMode -ne '') { throw 'Fresh installs must prompt for an interface' }
    $page = Invoke-WebRequest "$base/" -NoProxy -TimeoutSec 5
    if ($page.StatusCode -ne 200 -or $page.Content -notmatch 'TAKT') { throw 'Missing embedded interface' }
    $second = Start-Process -PassThru -FilePath $exe -ArgumentList '--no-open'
    if (!$second.WaitForExit(10000) -or $second.ExitCode -ne 0) { throw 'Duplicate launch did not exit' }
    $saved = Set-Network 'http://test:demo@127.0.0.1:19998'
    if ($saved.address -ne 'http://127.0.0.1:19998' -or $saved.setup) { throw 'Proxy redaction failed' }
    Wait-Services 'proxy'
    $profiles = @('direct','proxy') | ForEach-Object {
        Get-Content "$folder\data\services\$_\ServerConfig.json" -Raw | ConvertFrom-Json
    }
    if ($profiles[0].APIKey -eq $profiles[1].APIKey -or $profiles[0].AllowExternal -or $profiles[1].AllowExternal) {
        throw 'Invalid service isolation'
    }
    Close-Desktop
    $reopened = Start-Desktop
    if ($reopened.setup -or $reopened.address -ne $saved.address) { throw 'Saved proxy was lost' }
    $cleared = Set-Network ''
    if ($cleared.address -or $cleared.setup) { throw 'Clearing the proxy failed' }
    Wait-Services 'direct'
    Close-Desktop
    Write-Host 'Tray, duplicate launch, proxy, settings persistence, direct mode and helper shutdown passed'
    if (Test-Path .\TAKT-check.exe) {
        & .\TAKT-check.exe '-test.run' '^TestWindowsUpgrade$' '-test.v' '-test.timeout' 200s
        if ($LASTEXITCODE -ne 0) { throw 'Upgrade or recovery test failed' }
    }
} finally {
    if ($process -and !$process.HasExited) { $process.Kill($true); $process.WaitForExit(5000) | Out-Null }
    if (Test-Path $root) { Remove-Item -Recurse -Force -LiteralPath $root }
}
