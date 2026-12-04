[CmdletBinding(DefaultParameterSetName = 'Start')]
param(
    [Parameter(ParameterSetName = 'Start')]
    [switch] $WithN8n,

    [Parameter(Mandatory = $true, ParameterSetName = 'Token')]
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

if ($ShowSetupToken) {
    $token = Read-Setting 'HUB_BOOTSTRAP_TOKEN'
    if (-not $token) { throw 'No setup token found in .env. Run scripts/setup.ps1 first if this is a new installation.' }
    $token
    return
}

Push-Location -LiteralPath $projectRoot
try {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw 'Install and start Docker Desktop first.' }
    docker compose version | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Docker Compose is required.' }
    docker info --format '{{.ServerVersion}}' | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Start Docker Desktop and run scripts/setup.ps1 again.' }

    if (-not (Test-Path -LiteralPath $envPath)) {
        $settings = @(
            "HUB_DB_PASSWORD=$(New-Secret)"
            "HUB_BOOTSTRAP_TOKEN=$(New-Secret)"
            "N8N_ENCRYPTION_KEY=$(New-Secret)"
        )
        if ($WithN8n) { $settings += 'COMPOSE_PROFILES=n8n' }
        $stream = [IO.File]::Open($envPath, [IO.FileMode]::CreateNew)
        try {
            $data = [Text.Encoding]::UTF8.GetBytes(($settings -join "`n") + "`n")
            $stream.Write($data, 0, $data.Length)
        } finally { $stream.Dispose() }
    }

    $compose = @('-f', 'compose.yaml')
    $tag = if ($env:HUB_IMAGE_TAG) { $env:HUB_IMAGE_TAG } else { Read-Setting 'HUB_IMAGE_TAG' }
    $up = @('up', '-d', '--wait')
    if (-not $tag -or $tag -eq 'local') {
        $compose += @('-f', 'infra/compose/build.yaml')
        $up += '--build'
    } else {
        $up += @('--pull', 'always')
    }
    if ($WithN8n) { $compose += @('--profile', 'n8n') }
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
