# Run tests with Go's temporary files inside the project, so antivirus
# software that trusts this folder does not quarantine *.test.exe files.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$env:GOTMPDIR = Join-Path $PSScriptRoot ".gotmp"
New-Item -ItemType Directory -Force $env:GOTMPDIR | Out-Null

go test ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

# gofmt gate: catches real formatting drift (CRLF alone no longer trips it
# thanks to .gitattributes). Lists offending files, then fails.
$unformatted = @(gofmt -l .)
if ($unformatted.Count -gt 0) {
    Write-Host "gofmt: 以下文件未格式化，请运行 gofmt -w 后重新提交：" -ForegroundColor Red
    $unformatted | ForEach-Object { Write-Host "  $_" }
    exit 1
}

exit 0
