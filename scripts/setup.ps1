[CmdletBinding()]
param(
    [switch] $ShowSetupToken
)

$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
$envPath = Join-Path $projectRoot '.env'

function Read-Setting([string] $Name) {
    if (Test-Path -LiteralPath $envPath -PathType Leaf) {
        $match = Select-String -LiteralPath $envPath -Pattern ('^\s*' + [regex]::Escape($Name) + '\s*=\s*(.*)$') | Select-Object -Last 1
        if ($match) { return $match.Matches[0].Groups[1].Value.Trim().Trim('"', "'") }
    }
}

function New-Secret {
    $bytes = New-Object byte[] 32
    $random = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    return [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
}

function Install-ReleaseImages([string] $Tag) {
    $arch = docker info --format '{{.OSType}}/{{.Architecture}}'
    if ($LASTEXITCODE -ne 0 -or $arch -notin 'linux/x86_64', 'linux/amd64') {
        throw 'GitHub Release images require a Linux x86_64 Docker engine.'
    }
    $asset = "information-hub-$Tag-linux-amd64.tar.gz"
    $url = "https://github.com/tomoya-asdf/information-hub/releases/download/$Tag/$asset"
    $dir = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString()))
    $archive = Join-Path $dir.FullName $asset
    $checksum = "$archive.sha256"
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $archive
        Invoke-WebRequest -UseBasicParsing -Uri "$url.sha256" -OutFile $checksum
        $expected = ((Get-Content -LiteralPath $checksum -TotalCount 1) -split '\s+')[0]
        if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ine $expected) {
            throw 'The release image checksum does not match.'
        }
        docker image load -i $archive
        if ($LASTEXITCODE -ne 0) { throw 'The release images could not be loaded.' }
    } finally {
        foreach ($file in @($archive, $checksum)) {
            if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file }
        }
        Remove-Item -LiteralPath $dir.FullName
    }
}

Push-Location -LiteralPath $projectRoot
try {
    if ($ShowSetupToken) {
        $token = if ($env:HUB_BOOTSTRAP_TOKEN) { $env:HUB_BOOTSTRAP_TOKEN } else { Read-Setting 'HUB_BOOTSTRAP_TOKEN' }
        if ($token) { $token } else {
            docker compose -f compose.yaml exec -T api cat /run/information-hub/setup-token
            if ($LASTEXITCODE -ne 0) { throw 'No initial setup token could be read from the running API.' }
        }
        return
    }

    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw 'Install and start Docker Desktop first.' }
    docker compose version | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Docker Compose is required.' }
    docker info --format '{{.ServerVersion}}' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Start Docker Desktop and run scripts/setup.ps1 again.' }

    if (-not (Test-Path -LiteralPath $envPath)) {
        $settings = @(
            "HUB_DB_PASSWORD=$(New-Secret)"
            "HUB_BOOTSTRAP_TOKEN=$(New-Secret)"
        )
        $stream = [IO.File]::Open($envPath, [IO.FileMode]::CreateNew)
        try {
            $data = [Text.Encoding]::UTF8.GetBytes(($settings -join "`n") + "`n")
            $stream.Write($data, 0, $data.Length)
        } finally { $stream.Dispose() }
    }

    $compose = @('-f', 'compose.yaml')
    $tag = if ($env:HUB_IMAGE_TAG) { $env:HUB_IMAGE_TAG } else { Read-Setting 'HUB_IMAGE_TAG' }
    $prefix = if ($env:HUB_IMAGE_PREFIX) { $env:HUB_IMAGE_PREFIX } else { Read-Setting 'HUB_IMAGE_PREFIX' }
    if (-not $tag) { $tag = 'local' }
    if (-not $prefix) { $prefix = 'information-hub' }
    $up = @('up', '-d', '--wait')
    if ($tag -eq 'local' -and $prefix -notlike 'ghcr.io/*') {
        $compose += @('-f', 'infra/compose/build.yaml')
        $up += '--build'
    } elseif ($prefix -eq 'information-hub' -and $tag -match '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$') {
        $available = @(docker image ls --format '{{.Repository}}:{{.Tag}}')
        if ($LASTEXITCODE -ne 0) { throw 'Docker images could not be listed.' }
        if ("information-hub-api:$tag" -notin $available -or "information-hub-gateway:$tag" -notin $available) {
            Install-ReleaseImages $tag
        }
        $up += '--no-build'
    } else {
        $up += @('--pull', 'always')
    }
    docker compose @compose @up
    if ($LASTEXITCODE -ne 0) { throw 'Startup failed. Review the Docker Compose output above and run scripts/setup.ps1 again.' }

    $port = if ($env:HUB_PORT) { $env:HUB_PORT } else { Read-Setting 'HUB_PORT' }
    if (-not $port) { $port = '8080' }
    $url = if ($env:HUB_PUBLIC_ORIGIN) { $env:HUB_PUBLIC_ORIGIN } else { Read-Setting 'HUB_PUBLIC_ORIGIN' }
    if (-not $url) { $url = "http://localhost:$port" }
    Write-Host "Open $url"
    Write-Host 'Display the first setup token in PowerShell.'
    Write-Host '  powershell -ExecutionPolicy Bypass -File .\scripts\setup.ps1 -ShowSetupToken'
} finally {
    Pop-Location
}
