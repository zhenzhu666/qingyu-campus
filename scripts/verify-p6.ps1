# No cloud credentials or model calls. Run only on the isolated verification stack.
$ErrorActionPreference='Stop'
$oldMode=$env:W7_PORTAL_RUN
try {
    $env:W7_PORTAL_RUN='docker'
    & "$PSScriptRoot/verify-p5.ps1"
    & "$PSScriptRoot/audit-p6.ps1"
    & "$PSScriptRoot/verify-source-p6.ps1"
    Write-Output 'PASS: P6 Docker and Windows source workflows (local storage and mock AI)'
} finally {
    $env:W7_PORTAL_RUN=$oldMode
}
