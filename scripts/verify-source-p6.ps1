# PowerShell 7, Windows. Playwright manages local processes and refuses occupied ports.
$ErrorActionPreference='Stop'
$prior=$env:W7_PORTAL_RUN
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    [void][IO.Directory]::CreateDirectory((Join-Path (Get-Location) '.tools/p6'))
    go build -o ./.tools/p6/logic.exe ./logic-service/cmd/logic
    if($LASTEXITCODE){throw 'Local Logic build failed'}
    go build -o ./.tools/p6/web.exe ./web/cmd/web
    if($LASTEXITCODE){throw 'Local Web build failed'}
    $env:W7_PORTAL_RUN='source'
    npm.cmd --prefix frontend run test:e2e -- --config playwright.portal.config.ts --grep T14
    if($LASTEXITCODE){throw 'Windows source workflow failed'}
} finally {
    $env:W7_PORTAL_RUN=$prior
    Pop-Location
}
