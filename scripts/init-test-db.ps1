# Create only the private files required by the local Compose test database.
param([string]$dir = (Join-Path (Split-Path $PSScriptRoot -Parent) '.secrets'))
$ErrorActionPreference = 'Stop'
[void][IO.Directory]::CreateDirectory($dir)
$root = Join-Path $dir 'mysql-root'
$config = Join-Path $dir 'mysql-client.cnf'
if ((Test-Path $root) -and (Test-Path $config)) { return }
if ((Test-Path $root) -or (Test-Path $config)) { throw 'Incomplete MySQL secret pair. Restore the original files before continuing.' }
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
$password = [Convert]::ToBase64String($bytes)
[IO.File]::WriteAllText($root, $password)
[IO.File]::WriteAllText($config, "[client]`nuser=root`npassword=$password`nprotocol=socket`n")
