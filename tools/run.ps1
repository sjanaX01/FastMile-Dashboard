param()
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $root
$src = Join-Path $root 'src'
$dist = Join-Path $root 'dist'
$record = Join-Path $dist 'files.sha256'
$exe = Join-Path $dist 'FastMile-One.exe'
$package = Join-Path $dist 'fastmile-one.sh'
$provided = $env:AOD_SSH_PASSWORD
$env:AOD_SSH_PASSWORD = $null
$env:FASTMILE_ASKPASS = $null
$env:GOTELEMETRY = 'off'
$env:GOTOOLCHAIN = 'local'
$env:GOENV = 'off'
$env:GOPROXY = 'off'
try { $env:FM_WIDTH = [string][Console]::WindowWidth } catch { $env:FM_WIDTH = '80' }

function Write-KitLine([string]$Text, [string]$Color='Cyan') {
    if ($env:NO_COLOR -or [Console]::IsOutputRedirected) { Write-Output $Text }
    else { Write-Host $Text -ForegroundColor $Color }
}

function Get-FileDigest([string]$Path) {
    $algorithm = [Security.Cryptography.SHA256]::Create()
    $stream = [IO.File]::OpenRead($Path)
    try { return [BitConverter]::ToString($algorithm.ComputeHash($stream)).Replace('-','') }
    finally { $stream.Dispose(); $algorithm.Dispose() }
}

function Test-CurrentBuild {
    if (-not (Test-Path -LiteralPath $record -PathType Leaf)) { return $false }
    $expected = @{}
    foreach ($entry in (Get-Content -LiteralPath $record -Encoding UTF8)) {
        if ($entry -notmatch '^([0-9a-f]{64})  (.+)$') { return $false }
        $expected[$Matches[2]] = $Matches[1]
    }
    $files = @(Get-ChildItem -LiteralPath $src -File -Recurse -Force | Where-Object { $_.Name -notin '.DS_Store','Thumbs.db' })
    if (($files.Count + 2) -ne $expected.Count) { return $false }
    foreach ($path in @($exe, $package) + $files.FullName) {
        $name = $path.Substring($root.Length + 1).Replace('\','/')
        if (-not $expected.ContainsKey($name) -or -not (Test-Path -LiteralPath $path -PathType Leaf)) { return $false }
        if ((Get-FileDigest $path) -ne $expected[$name]) { return $false }
    }
    return $true
}

function Build-FastMile {
    Write-KitLine "`n  FASTMILE ONE   /   BUILD"
    Write-Host '    Rebuilding from src. No connection until checks pass.'
    foreach ($name in 'python.exe','go.exe','node.exe') {
        if (-not (Get-Command $name -ErrorAction SilentlyContinue)) {
            throw "Missing $name. Rebuilds need Python 3.11+, Go 1.25+, Node.js and Git for Windows."
        }
    }
    & python.exe -I -u (Join-Path $src 'pack.py')
    if ($LASTEXITCODE -ne 0) { throw 'Build failed. Deployment cancelled.' }
    if (-not (Test-CurrentBuild)) { throw 'Verification failed. Deployment cancelled.' }
    Write-KitLine '    [OK]   Both installers verified in dist.' Green
}

try {
    $Mode = $target = $port = ''
    for ($i = 0; $i -lt $args.Count; $i++) {
        $token = [string]$args[$i]
        if ($token -cin '--host','-host','-H','--port','-port','-p') {
            $i++
            if ($i -ge $args.Count -or -not $args[$i]) { throw "Missing value for $token" }
            if ($token -cin '--host','-host','-H') {
                if ($target) { throw 'Specify only one SSH address.' }
                $target = [string]$args[$i]
            } else {
                if ($port) { throw 'Specify only one SSH port.' }
                $port = [string]$args[$i]
            }
        } elseif ($token -match '^[0-9]') {
            if (-not $target) { $target = $token }
            elseif (-not $port) { $port = $token }
            else { throw 'Too many SSH parameters.' }
        } elseif ($token -cin 'install','update','check','build','verify','preview','status','doctor','password-reset','save-login','forget-login','help','--help','-h') {
            if ($Mode) { throw 'Only one action is allowed.' }
            $Mode = if ($token.StartsWith('-')) { 'help' } else { $token }
        } else { throw 'Use run.cmd help for available commands.' }
    }
    if (-not $Mode) { $Mode = 'install' }
    if ($Mode -eq 'help') {
        Write-KitLine "`n  FASTMILE ONE   /   HELP"
        Write-Host @'
    Install or update   run.cmd 192.168.0.1 22
    Named arguments     run.cmd --host 192.168.0.1 --port 22
    Usage               run.cmd [action] [IP [PORT]]
'@
        Write-KitLine "`n  LOCAL TOOLS"
        Write-Host @'
    preview             View a sample installation
    build               Rebuild and test both installers
    verify              Check source and build integrity
    save-login          Save the SSH password for this Windows user
    forget-login        Forget the saved login for this IP and port
'@
        Write-KitLine "`n  ROUTER COMMANDS"
        Write-Host @'
    install | update    Install without a final pause
    check               Check compatibility without installing
    status              Show system and network status
    doctor              Diagnose offload and connectivity
    password-reset      Reset the dashboard login and end its sessions
'@
        exit 0
    }
    if ($Mode -eq 'verify') {
        if (-not (Test-CurrentBuild)) { throw 'Source or output differs. Run run.cmd build to rebuild locally.' }
        Write-KitLine "`n  FASTMILE ONE   /   VERIFY"
        Write-KitLine '    [OK]   Source and both installers verified.' Green
        exit 0
    }
    if ($Mode -eq 'build') { Build-FastMile; exit 0 }
    if ($Mode -eq 'preview') {
        if (-not (Test-CurrentBuild)) { Build-FastMile }
        & $exe preview
        exit $LASTEXITCODE
    }
    if (-not $target) { $target = if ($env:AOD_HOST) { $env:AOD_HOST } else { '192.168.0.1' } }
    if (-not $port) { $port = if ($env:AOD_PORT) { $env:AOD_PORT } else { '22' } }
    $ip = $null
    if ($target -notmatch '^(10\.|172\.(1[6-9]|2[0-9]|3[01])\.|192\.168\.)' -or
        -not [Net.IPAddress]::TryParse($target,[ref]$ip) -or $ip.ToString() -cne $target) {
        throw 'Expected a private IPv4 address.'
    }
    if ($port -notmatch '^[1-9][0-9]{0,4}\z' -or [int]$port -gt 65535) { throw 'Invalid SSH port.' }
    $env:AOD_HOST = $target
    $env:AOD_PORT = $port
    $vault = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'FastMile-One'
    $login = Join-Path $vault "root-$target-$port.dpapi"
    if ($Mode -eq 'save-login') {
        $password = Read-Host "Existing SSH password for root@$target port $port" -AsSecureString
        try {
            if ($password.Length -eq 0) { throw 'No password entered.' }
            [void][IO.Directory]::CreateDirectory($vault)
            $password | ConvertFrom-SecureString | Set-Content -LiteralPath $login -Encoding Ascii
        } finally { $password.Dispose() }
        Write-Host 'Saved with Windows user protection outside the project. Run again after changing the SSH password.'
        exit 0
    }
    if ($Mode -eq 'forget-login') {
        if (Test-Path -LiteralPath $login -PathType Leaf) { Remove-Item -LiteralPath $login }
        Write-Host "No saved login remains for root@$target port $port. Router settings unchanged."
        exit 0
    }
    if (-not (Test-CurrentBuild)) { Build-FastMile }
    $env:FM_VERIFIED = '1'
    if ($Mode -eq 'update') { $Mode = 'install' }
    if ($provided) { $env:AOD_SSH_PASSWORD = $provided }
    elseif (Test-Path -LiteralPath $login -PathType Leaf) {
        $password = Get-Content -LiteralPath $login | ConvertTo-SecureString
        try { $env:AOD_SSH_PASSWORD = [Net.NetworkCredential]::new('', $password).Password }
        finally { $password.Dispose() }
    }
    & $exe $Mode
    $code = $LASTEXITCODE
    if ($Mode -eq 'install' -and $code -in -1,255) {
        Write-Host "If SSH closed during offload activation, wait for startup and check with .\run.cmd status $target $port before reinstalling."
    }
    if ($code -eq 255 -and $env:AOD_SSH_PASSWORD) {
        Write-Host "If the saved password is outdated, clear AOD_SSH_PASSWORD and run run.cmd forget-login $target $port to use the terminal prompt."
    }
    exit $code
} catch {
    [Console]::Error.WriteLine("  [ERROR]  " + $_.Exception.Message)
    exit 1
} finally {
    $env:AOD_SSH_PASSWORD = $null
    $provided = $null
}
