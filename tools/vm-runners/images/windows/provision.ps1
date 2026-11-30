$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

foreach ($name in 'NODE_VERSION', 'PLAYWRIGHT_VERSION', 'RUNNER_VERSION', 'RUNNER_SHA256') {
  if (-not (Get-Item "env:$name" -ErrorAction SilentlyContinue)) { throw "$name is not set" }
}

$nodeVersion = $env:NODE_VERSION
$agentClis = if ($env:AGENT_CLIS) { $env:AGENT_CLIS -split ' ' } else { @('@anthropic-ai/claude-code', '@openai/codex', '@google/gemini-cli') }
$browsersPath = 'C:\playwright'
$nodeHome = "C:\node\node-v$nodeVersion-win-arm64"
$runnerHome = 'C:\actions-runner'
$work = Join-Path $env:TEMP 'numen-provision'

function Write-Log($message) { Write-Host ("{0} provision.ps1: {1}" -f (Get-Date -Format 'HH:mm:ss'), $message) }

function Get-File($url, $target) {
  Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $target
}

function Test-Hash($file, $expected) {
  $actual = (Get-FileHash -Algorithm SHA256 $file).Hash
  if ($actual -ne $expected.ToUpper()) { throw "checksum of $file is $actual, not $expected" }
}

function Add-MachinePath($folder) {
  $current = [Environment]::GetEnvironmentVariable('Path', 'Machine')
  if (($current -split ';') -notcontains $folder) {
    [Environment]::SetEnvironmentVariable('Path', "$current;$folder", 'Machine')
  }
  $env:Path = "$env:Path;$folder"
}

function Get-LatestAsset($repository, $pattern) {
  $release = Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$repository/releases/latest"
  $asset = $release.assets | Where-Object { $_.name -match $pattern } | Select-Object -First 1
  if (-not $asset) { throw "no asset of $repository matches $pattern" }
  $asset.browser_download_url
}

New-Item -ItemType Directory -Force -Path $work | Out-Null

Write-Log 'allowing scripts'
Set-ExecutionPolicy -Scope LocalMachine -ExecutionPolicy RemoteSigned -Force

Write-Log "installing node $nodeVersion"
$nodeArchive = "node-v$nodeVersion-win-arm64.zip"
Get-File "https://nodejs.org/dist/v$nodeVersion/$nodeArchive" "$work\$nodeArchive"
Get-File "https://nodejs.org/dist/v$nodeVersion/SHASUMS256.txt" "$work\SHASUMS256.txt"
$line = Select-String -Path "$work\SHASUMS256.txt" -Pattern " $([regex]::Escape($nodeArchive))$" | Select-Object -First 1
Test-Hash "$work\$nodeArchive" ($line.Line -split '\s+')[0]
Remove-Item -Recurse -Force $nodeHome -ErrorAction SilentlyContinue
Expand-Archive -Path "$work\$nodeArchive" -DestinationPath 'C:\node' -Force
Add-MachinePath $nodeHome
& "$nodeHome\node.exe" --version

Write-Log 'installing git'
$gitUrl = Get-LatestAsset 'git-for-windows/git' '^Git-.*-arm64\.exe$'
Get-File $gitUrl "$work\git-installer.exe"
$git = Start-Process -FilePath "$work\git-installer.exe" -ArgumentList '/VERYSILENT', '/NORESTART', '/SUPPRESSMSGBOXES' -Wait -PassThru
if ($git.ExitCode -ne 0) { throw "the git installer ended with $($git.ExitCode)" }
Add-MachinePath 'C:\Program Files\Git\cmd'
Add-MachinePath 'C:\Program Files\Git\bin'
& 'C:\Program Files\Git\cmd\git.exe' config --system core.autocrlf false

Write-Log 'installing the agent command line tools'
& "$nodeHome\npm.cmd" install -g --no-fund --no-audit @agentClis
if ($LASTEXITCODE -ne 0) { throw "npm install ended with $LASTEXITCODE" }
Add-MachinePath (& "$nodeHome\npm.cmd" prefix -g)

Write-Log 'installing yt-dlp'
New-Item -ItemType Directory -Force -Path 'C:\tools' | Out-Null
Get-File 'https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_arm64.exe' 'C:\tools\yt-dlp.exe'
Add-MachinePath 'C:\tools'

Write-Log 'installing ffmpeg'
$ffmpegUrl = 'https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-winarm64-gpl.zip'
Get-File $ffmpegUrl "$work\ffmpeg.zip"
Expand-Archive -Path "$work\ffmpeg.zip" -DestinationPath "$work\ffmpeg" -Force
Copy-Item (Get-ChildItem -Recurse "$work\ffmpeg" -Filter ffmpeg.exe | Select-Object -First 1).FullName 'C:\tools\ffmpeg.exe' -Force

Write-Log 'installing playwright browsers'
[Environment]::SetEnvironmentVariable('PLAYWRIGHT_BROWSERS_PATH', $browsersPath, 'Machine')
$env:PLAYWRIGHT_BROWSERS_PATH = $browsersPath
& "$nodeHome\npx.cmd" --yes "playwright@$($env:PLAYWRIGHT_VERSION)" install chromium
if ($LASTEXITCODE -ne 0) { throw "playwright install ended with $LASTEXITCODE" }

Write-Log "installing the actions runner $($env:RUNNER_VERSION)"
$runnerArchive = "actions-runner-win-arm64-$($env:RUNNER_VERSION).zip"
Get-File "https://github.com/actions/runner/releases/download/v$($env:RUNNER_VERSION)/$runnerArchive" "$work\$runnerArchive"
Test-Hash "$work\$runnerArchive" $env:RUNNER_SHA256
Remove-Item -Recurse -Force $runnerHome -ErrorAction SilentlyContinue
Expand-Archive -Path "$work\$runnerArchive" -DestinationPath $runnerHome -Force
if (-not (Test-Path "$runnerHome\run.cmd")) { throw 'the runner has no run.cmd' }

Write-Log 'tidying the image'
powercfg /h off
Set-NetFirewallRule -Name OpenSSH-Server-In-TCP -Profile Any -ErrorAction SilentlyContinue
$folders = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders'
Set-ItemProperty $folders Desktop '%USERPROFILE%\Desktop'
Set-ItemProperty $folders Personal '%USERPROFILE%\Documents'
Set-ItemProperty $folders '{374DE290-123F-4565-9164-39C4925E467B}' '%USERPROFILE%\Downloads'
Remove-Item -Recurse -Force "$env:APPDATA\Microsoft\Windows\Recent\*" -ErrorAction SilentlyContinue

Remove-Item -Recurse -Force $work
Write-Log 'done'
