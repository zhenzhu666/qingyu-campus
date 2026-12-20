# Explicit, billable opt-in. ReadExisting checks the OBS app fixtures without uploading anything.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('obs','aliyun')][string]$Provider,
    [switch]$WriteTwoFixtures,
    [switch]$ReadExisting
)
$ErrorActionPreference = 'Stop'
if ($WriteTwoFixtures.IsPresent -eq $ReadExisting.IsPresent) { throw 'Select exactly one of -ReadExisting and -WriteTwoFixtures. Review docs/run.md first.' }
if ($ReadExisting -and $Provider -ne 'obs') { throw 'ReadExisting requires the isolated qingyu-obs project.' }
$names = if ($Provider -eq 'obs') {
    @('OBS_REGION','OBS_BUCKET','OBS_ACCESS_KEY_ID','OBS_SECRET_ACCESS_KEY','OBS_SECURITY_TOKEN')
} else {
    @('OSS_REGION','OSS_BUCKET','OSS_ACCESS_KEY_ID','OSS_ACCESS_KEY_SECRET','OSS_SESSION_TOKEN')
}
$previous = @{}
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    $settings = @{}
    foreach ($line in [IO.File]::ReadAllLines((Resolve-Path ".secrets/$Provider.env").Path)) {
        if ([string]::IsNullOrWhiteSpace($line) -or $line.StartsWith('#')) { continue }
        $key, $value = $line -split '=',2
        if ($key -cnotin $names -or $settings.ContainsKey($key)) { throw 'Unknown or duplicate configuration key.' }
        $settings[$key] = $value
    }
    foreach ($key in $names[0..3]) {
        if ([string]::IsNullOrWhiteSpace($settings[$key])) { throw "Missing $key" }
    }
    $settings['STORAGE_DRIVER'] = $Provider
    $settings['W7_LIVE_STORE'] = 'write-two-fixtures'
    $test = '^TestPrivateCloudBucket$'
    if ($ReadExisting) {
        $settings['W7_LIVE_STORE'] = 'read-existing'
        $settings['W7_CLOUD'] = 'obs'
        $names += 'W7_CLOUD'
        $test = '^TestExistingOBSFixtures$'
    }
    foreach ($key in ($names + @('STORAGE_DRIVER','W7_LIVE_STORE'))) {
        $previous[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key,$settings[$key])
    }
    go test -count=1 -v -tags=cloud -run $test ./logic-service/internal/storage
    if ($LASTEXITCODE -ne 0) { throw 'Cloud storage verification failed.' }
} finally {
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key,$previous[$key]) }
    Pop-Location
}
