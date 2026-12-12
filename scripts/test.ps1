param([switch] $Race)
$ErrorActionPreference = 'Stop'
$rootDir = Split-Path -Parent $PSScriptRoot
$previousUrl = $env:TEST_DATABASE_URL
$previousPassword = $env:POSTGRES_PASSWORD
$container = $null
Push-Location (Join-Path $rootDir 'backend')
try {
    $env:POSTGRES_PASSWORD = [Guid]::NewGuid().ToString('N')
    $container = docker run --detach --rm --tmpfs /var/lib/postgresql/data -p 127.0.0.1::5432 -e POSTGRES_PASSWORD -e POSTGRES_DB=southern_test postgres:17
    if ($LASTEXITCODE -ne 0 -or $container -notmatch '^[a-f0-9]{64}$') { throw 'Test PostgreSQL failed to start' }
    $address = docker port $container 5432/tcp
    if ($address -notmatch '^127\.0\.0\.1:\d+$') { throw 'Expected an isolated local database' }
    $env:TEST_DATABASE_URL = "postgres://postgres:$($env:POSTGRES_PASSWORD)@$address/southern_test?sslmode=disable"
    for ($attempt=0; $attempt -lt 40; $attempt++) {
        docker exec $container pg_isready -h 127.0.0.1 -U postgres -d southern_test 2>$null | Out-Null
        if ($LASTEXITCODE -eq 0) { break }
        Start-Sleep -Milliseconds 500
    }
    if ($LASTEXITCODE -ne 0) { throw 'Test PostgreSQL is not ready' }
    $flags = @('test', '-count=1', '-timeout=120s')
    if ($Race) { $flags += '-race' }
    & go @flags ./...
    if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
} finally {
    if ($container -match '^[a-f0-9]{64}$') { docker stop -t 2 $container | Out-Null }
    $env:TEST_DATABASE_URL = $previousUrl
    $env:POSTGRES_PASSWORD = $previousPassword
    Pop-Location
}
