# Generate secrets for the W7 stack without printing them or changing existing files.
[CmdletBinding(DefaultParameterSetName='Development')]
param(
    [Parameter(ParameterSetName='Verify')][switch]$Verify,
    [Parameter(ParameterSetName='Cloud')][ValidateSet('obs','aliyun')][string]$Cloud
)
$ErrorActionPreference = 'Stop'
$dir = Join-Path (Split-Path $PSScriptRoot -Parent) '.secrets'
if ($Cloud) { $dir = Join-Path $dir $Cloud }
elseif (-not $Verify) { $dir = Join-Path $dir 'dev' }
& "$PSScriptRoot/init-test-db.ps1" -dir $dir
foreach ($name in @('mysql-app', 'jwt', 'store-id', 'store-key')) {
    $path = Join-Path $dir $name
    if (Test-Path -LiteralPath $path) { continue }
    $bytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    $value = [Convert]::ToBase64String($bytes)
    if ($name -eq 'store-id') { $value = [Convert]::ToHexString($bytes).Substring(0,32) }
    [IO.File]::WriteAllText($path, $value)
}
