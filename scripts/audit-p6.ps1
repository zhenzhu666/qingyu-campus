# PowerShell 7. Only inspect the local verification project; never print container environments.
$ErrorActionPreference='Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    function Invoke-VerifyCompose {
        $out = docker compose -p qingyu-verify -f compose.yaml --env-file scripts/verify.env @args
        if ($LASTEXITCODE) { throw 'Unable to inspect verification project' }
        return $out
    }
    $expected=@{frontend=@('qingyu-campus/frontend',80); web=@('qingyu-campus/web',8080); logic=@('qingyu-campus/logic-service',50051)}
    $issues=[Collections.Generic.List[string]]::new()
    $cfg=Invoke-VerifyCompose config --format json | ConvertFrom-Json
    $sensitive='(sk-[a-zA-Z0-9_-]{18,}|Authorization:|Bearer [a-zA-Z0-9_\.-]{12,}|resumes/[a-zA-Z0-9_-]+\.|[a-zA-Z0-9._-]+@example\.(org|invalid)|(?:OBS|OSS)_ACCESS_KEY|mysql-app|deepseek-key|p6-query-)'
    foreach ($name in $expected.Keys) {
        $svc=$cfg.services.$name
        $dir=if($name -eq 'frontend'){'frontend'}else{'.'}
        $want=if($name -eq 'frontend'){'frontend/Dockerfile'}elseif($name -eq 'web'){'web/Dockerfile'}else{'logic-service/Dockerfile'}
        $file=if($svc.build.dockerfile){$svc.build.dockerfile}else{'Dockerfile'}
        if ((Resolve-Path $svc.build.context).Path -ne (Resolve-Path $dir).Path -or
            (Resolve-Path (Join-Path $svc.build.context $file)).Path -ne (Resolve-Path $want).Path) { $issues.Add("$name build context") }
        $id=Invoke-VerifyCompose ps -q $name
        if (!$id) { throw "Missing $name" }
        $img=(docker inspect --format '{{.Image}}' $id)
        $ports=(docker image inspect --format '{{json .Config.ExposedPorts}}' $img | ConvertFrom-Json).PSObject.Properties.Name
        if ($svc.image -ne $expected[$name][0] -or ($ports -join ',') -ne "$($expected[$name][1])/tcp"){ $issues.Add("$name image or port") }
        if ($name -ne 'frontend' -and (docker port $id)) { $issues.Add("$name exposed on host") }
        $envNames=(docker inspect --format '{{json .Config.Env}}' $id | ConvertFrom-Json) | ForEach-Object { ($_ -split '=',2)[0] }
        $mounts=(docker inspect --format '{{json .Mounts}}' $id | ConvertFrom-Json) | ForEach-Object { $_.Destination }
        $allowed=switch($name){ frontend { @() } web {'jwt'} logic {'jwt','mysql-app','store-key','store-id'} }
        if (($mounts|Sort-Object) -join ',' -ne (($allowed | ForEach-Object {"/run/secrets/$_"}|Sort-Object) -join ',')) { $issues.Add("$name unexpected mounts") }
        if (($envNames -match '^(OBS_|OSS_|DEEPSEEK_|DASHSCOPE_|MYSQL_|.*PASSWORD|.*TOKEN)') -or ($name -ne 'logic' -and ($envNames -match '^(S3_|AI_|DB_|STORAGE_)'))) { $issues.Add("$name unexpected environment") }
        # The scratch image has no find. List its files via the Docker export stream.
        $files = if ($name -eq 'web') { docker export $id | tar -tf - } else {
            Invoke-VerifyCompose exec -T $name find / -xdev -type f | ForEach-Object { $_.TrimStart('/') }
        }
        if ($LASTEXITCODE -or !$files -or ($files -match '(^|/)(\.secrets|\.git|node_modules|\.env(\..*)?|go\.mod|[^/]+\.go|[^/]+\.map|resume[^/]*\.(pdf|docx))(/|$)')) { $issues.Add("$name unexpected runtime files") }
        if ($name -eq 'frontend') {
            if (($files -notcontains 'usr/share/nginx/html/index.html') -or (Invoke-VerifyCompose port frontend 80) -ne '127.0.0.1:18081') { $issues.Add('frontend entrypoint') }
            Invoke-VerifyCompose exec -T frontend sh -c 'if grep -Erq "sk-[A-Za-z0-9_-]{18,}|OBS_ACCESS_KEY|OSS_ACCESS_KEY|mysql-app|deepseek-key|api.deepseek.com|:50051|:3306" /usr/share/nginx/html; then exit 1; fi'
        } elseif ($files -notcontains 'app') { $issues.Add("$name missing app") }
        Write-Output "$name $($svc.image) port $ports, runtime entries $($files.Count)"
    }
    foreach($pair in @('frontend logic','frontend db','frontend objects','web db','web objects')){
        $left,$right=$pair.Split(' ')
        $nets=$cfg.services.$left.networks.PSObject.Properties.Name
        if($cfg.services.$right.networks.PSObject.Properties.Name | Where-Object {$_ -in $nets}) { $issues.Add("$pair share network") }
    }
    $marker='p6-query-'+[guid]::NewGuid()
    $r=Invoke-WebRequest -SkipHttpErrorCheck -Uri "http://127.0.0.1:18081/api/v1/jobs?probe=$marker"
    if($r.StatusCode -ne 401){$issues.Add('proxy did not reach Web')}
    $logs=Invoke-VerifyCompose logs --no-color --no-log-prefix frontend web logic
    if(!$logs -or ($logs -match $sensitive)){ $issues.Add('application logs empty or contain sensitive patterns') }
    if($issues.Count){throw ($issues -join ', ')}
    Write-Output 'PASS: image layouts, private routes, runtime configuration, static assets and application logs'
} finally { Pop-Location }
