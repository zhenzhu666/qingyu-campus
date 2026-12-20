# PowerShell 7. This is separate from verify-p6.ps1. No paid actions without explicit opt-in.
[CmdletBinding()]
param([switch]$RunBillableDemo)
$ErrorActionPreference='Stop'
if (!$RunBillableDemo) {
    Write-Output 'Offline: no resources started. The opt-in run retains two OBS objects and requests one DeepSeek analysis.'
    return
}
$priorCloud=$env:W7_CLOUD
$priorRun=$env:W7_PORTAL_RUN
$started=$false
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    foreach($name in 'W7_AI_MODE','W7_DB','W7_SECRET_DIR','W7_CLOUD_PORT','W7_CLOUD_SQL_PORT','COMPOSE_FILE','COMPOSE_PROJECT_NAME','COMPOSE_PROFILES','DEBUG','PWDEBUG') {
        if(Test-Path "Env:$name"){ throw "Clear $name before running isolated cloud checks" }
    }
    $env:W7_CLOUD='obs'
    $env:W7_PORTAL_RUN='obs-deepseek-once'
    function Invoke-PortalLive {
        docker compose -p qingyu-obs -f compose.yaml -f compose.cloud.yaml -f compose.ai.yaml @args
        if($LASTEXITCODE){ throw 'Cloud verification compose operation failed' }
    }
    function Read-PortalCounts {
        $query="SELECT (SELECT COUNT(*) FROM applications), (SELECT COUNT(*) FROM analyses), (SELECT COUNT(*) FROM analyses WHERE state='SUCCEEDED' AND model='deepseek-flash')"
        $counts=Invoke-PortalLive exec -T db mysql --defaults-extra-file=/dev/shm/mysql-client.cnf jobportal -Nse $query
        return [int[]]($counts -split '\s+')
    }
    if(Invoke-PortalLive ps -q --status running){ throw 'Cloud stack already in use; no changes made' }
    $cfg=Invoke-PortalLive config --format json | ConvertFrom-Json
    $logic=$cfg.services.logic
    if ($logic.environment.OBS_REGION -ne 'cn-east-3' -or $logic.environment.STORAGE_DRIVER -ne 'obs' -or
        $logic.environment.AI_MODE -ne 'deepseek' -or $logic.environment.DB_NAME -ne 'jobportal' -or
        $cfg.services.frontend.ports.published -ne 18082 -or $cfg.services.frontend.ports.host_ip -ne '127.0.0.1' -or
        $cfg.services.db.ports.published -ne 13308 -or $cfg.services.objects -or
        ($logic.secrets.source|Sort-Object) -join ',' -ne 'deepseek-key,jwt,mysql-app') { throw 'Unexpected OBS or AI configuration' }
    foreach($name in 'frontend','web'){
        $svc=$cfg.services.$name
        if(($svc.environment.PSObject.Properties.Name -match '^(DB_|OBS_|OSS_|DEEPSEEK_|AI_)') -or
           ($svc.secrets.source | Where-Object { $_ -ne 'jwt' })){throw 'Unexpected application credentials'}
    }
    foreach($f in 'resume.pdf','resume-alt.docx'){
        if((Get-Item -LiteralPath "scripts/fixtures/$f").Length -gt 65536){throw 'Unexpected sample size'}
    }
    $started=$true
    Invoke-PortalLive up --no-build -d --wait --wait-timeout 90 db
    Invoke-PortalLive exec -T db mysql --defaults-extra-file=/dev/shm/mysql-client.cnf jobportal -e 'source /work/migrations/001_init.sql'
    $before=Read-PortalCounts
    Invoke-PortalLive up --no-build --no-deps --force-recreate -d --wait --wait-timeout 90 logic web frontend
    foreach($svc in 'frontend','web','logic'){
        $verify=docker compose -p qingyu-verify -f compose.yaml --env-file scripts/verify.env ps -aq $svc
        $live=Invoke-PortalLive ps -q $svc
        if(!$verify -or !$live -or (docker inspect --format '{{.Image}}' $live) -ne (docker inspect --format '{{.Image}}' $verify)){throw "First verify the same $svc image locally"}
    }
    Write-Output 'Verified images. Starting one synthetic HR browser test.'
    npm.cmd --prefix frontend run test:e2e -- --config playwright.portal.config.ts --grep T14
    if($LASTEXITCODE){throw 'Live workflow incomplete. Check existing records before any further billing.'}
    $after=Read-PortalCounts
    if(($after[0]-$before[0]) -ne 2 -or ($after[1]-$before[1]) -ne 1 -or ($after[2]-$before[2]) -ne 1){throw 'Unexpected cloud data counts'}
    $logs=Invoke-PortalLive logs --no-color --no-log-prefix frontend web logic
    if(!$logs -or ($logs -match 'Authorization:|Bearer |resumes/|sk-[a-zA-Z0-9_-]{18,}|@example\.org|OBS_ACCESS_KEY|OBS_SECRET_ACCESS_KEY|deepseek-key|myhuaweicloud\.com')){throw 'Review cloud application logs privately'}
    Write-Output 'PASS: two new applications and one saved real analysis after restart; app logs checked'
} finally {
    try {
        if($started){Invoke-PortalLive stop}
    } finally {
        $env:W7_CLOUD=$priorCloud
        $env:W7_PORTAL_RUN=$priorRun
        Pop-Location
    }
}
