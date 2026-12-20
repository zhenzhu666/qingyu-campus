# Local, interactive setup. Never put the key in a command line.
[CmdletBinding()]
param([switch]$Replace)
$ErrorActionPreference = 'Stop'
$dir = Join-Path (Split-Path $PSScriptRoot -Parent) '.secrets'
[void][IO.Directory]::CreateDirectory($dir)
$path = Join-Path $dir 'deepseek-key'
$exists = Test-Path -LiteralPath $path
if ($exists -and -not $Replace) { throw 'Key file exists. Use -Replace only for intentional rotation.' }
if ($exists -and ((Get-Item -LiteralPath $path -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) { throw 'Expected a regular file.' }
$secret = Read-Host 'Paste the DeepSeek API key here and press Enter (hidden)' -AsSecureString
$ptr = [IntPtr]::Zero
try {
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secret)
    $value = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr).Trim()
    if ($value -notmatch '^sk-[a-zA-Z0-9_-]{12,200}$') { throw 'Unexpected key format. Nothing saved.' }
    $mode = if ($exists) { 'Open' } else { 'CreateNew' }
    $stream = [IO.File]::Open($path, $mode, 'Write', 'None')
    try {
        if ($env:OS -eq 'Windows_NT') {
            $uid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
            & icacls.exe $path /inheritance:r /grant:r "*${uid}:(F)" | Out-Null
            if ($LASTEXITCODE) { throw 'File protection failed. Nothing saved.' }
        }
        $bytes = [Text.Encoding]::UTF8.GetBytes($value)
        $stream.Write($bytes, 0, $bytes.Length)
        $stream.SetLength($bytes.Length)
    } finally { $stream.Dispose() }
    Write-Output 'Saved locally. No API call made.'
} finally {
    if ($ptr -ne [IntPtr]::Zero) { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
    $secret.Dispose()
    $value = $null
    if ($bytes) { [Array]::Clear($bytes, 0, $bytes.Length) }
}
