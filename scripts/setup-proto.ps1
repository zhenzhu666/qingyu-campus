# Windows x64. No changes to the machine or user PATH.
$ErrorActionPreference = 'Stop'
$dir = Join-Path (Split-Path $PSScriptRoot -Parent) '.tools'
$bin = Join-Path $dir 'bin'
[void][IO.Directory]::CreateDirectory($bin)
$zip = Join-Path $dir 'protoc-33.5-win64.zip'
if (-not (Test-Path -LiteralPath $zip)) {
    Invoke-WebRequest 'https://github.com/protocolbuffers/protobuf/releases/download/v33.5/protoc-33.5-win64.zip' -OutFile $zip
}
if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne '7e3468cd1fbd1ae9361a5304d4ac28fbd593aa1a425b5464bd9d4da5fca224b4') {
    throw 'Unexpected protoc archive hash'
}
Expand-Archive -LiteralPath $zip -DestinationPath $dir -Force
$oldBin = $env:GOBIN
try {
    $env:GOBIN = $bin
    go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.10
    if ($LASTEXITCODE) { throw 'protoc-gen-go install failed' }
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
    if ($LASTEXITCODE) { throw 'protoc-gen-go-grpc install failed' }
} finally {
    $env:GOBIN = $oldBin
}
