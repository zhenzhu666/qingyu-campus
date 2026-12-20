# PowerShell 7. The verification containers have separate ports, volumes and keys.
$ErrorActionPreference = 'Stop'
function Invoke-W7Test {
    param([string]$Program)
    & $Program @args
    if ($LASTEXITCODE -ne 0) { throw "$Program failed with exit $LASTEXITCODE" }
}
$oldDriver = $env:STORAGE_DRIVER
$oldStore = $env:S3_ADDR
$oldOutage = $env:W7_VERIFY_OUTAGE
$oldAddress = $env:DB_ADDR
$oldName = $env:DB_NAME
$oldDir = $env:SECRET_DIR
$oldPath = $env:Path
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    $env:Path = (Join-Path (Get-Location) '.tools/bin') + ';' + $env:Path
    foreach ($name in @('W7_AI_MODE','W7_PORT','W7_OBJECT_PORT','W7_SQL_PORT','W7_DB','W7_SECRET_DIR','COMPOSE_PROJECT_NAME','COMPOSE_FILE')) {
        if (Test-Path "Env:$name") { throw "Clear $name from this test shell to avoid overriding scripts/verify.env" }
    }
    & "$PSScriptRoot/init-local.ps1" -Verify
    $env:SECRET_DIR = (Resolve-Path .secrets).Path
    $env:DB_ADDR = '127.0.0.1:13307'
    $env:DB_NAME = 'jobportal_test'
    $env:STORAGE_DRIVER = 's3'
    $env:S3_ADDR = '127.0.0.1:19001'
    $env:W7_VERIFY_OUTAGE = '1'
    Invoke-W7Test protoc -I . --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative api/v1/portal.proto
    Invoke-W7Test go mod verify
    Invoke-W7Test go vet ./...
    $deps = Invoke-W7Test go list -deps ./web/cmd/web
    if ($deps -match '^(database/sql$|gorm.io/|github.com/(go-sql-driver|aliyun|huaweicloud|minio)/|jobportal/logic-service/)') {
        throw 'Unexpected Web dependency'
    }
    Invoke-W7Test docker compose --env-file scripts/verify.env up -d --wait --wait-timeout 120 db objects
    Invoke-W7Test docker compose --env-file scripts/verify.env exec -T db mysql --defaults-extra-file=/dev/shm/mysql-client.cnf jobportal_test -e 'source /work/migrations/001_init.sql'
    Invoke-W7Test go test -count=1 -tags=integration ./...
    Invoke-W7Test npm.cmd --prefix frontend run test:unit
    Invoke-W7Test npm.cmd --prefix frontend run build
    Invoke-W7Test docker compose --env-file scripts/verify.env build logic web frontend
    Invoke-W7Test docker compose --env-file scripts/verify.env up --no-build --force-recreate --no-deps -d --wait --wait-timeout 120 logic web frontend
    Invoke-W7Test npm.cmd --prefix frontend run test:e2e
    Write-Output 'PASS: P1 through P5 locally (mock AI, cloud excluded). Test site: http://127.0.0.1:18081'
} finally {
    $env:STORAGE_DRIVER = $oldDriver
    $env:S3_ADDR = $oldStore
    $env:W7_VERIFY_OUTAGE = $oldOutage
    $env:DB_ADDR = $oldAddress
    $env:DB_NAME = $oldName
    $env:SECRET_DIR = $oldDir
    $env:Path = $oldPath
    Pop-Location
}
