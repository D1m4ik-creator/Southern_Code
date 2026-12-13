$ErrorActionPreference = 'Stop'
$rootDir = Split-Path -Parent $PSScriptRoot
$configFile = Join-Path $rootDir '.env'
New-Item -ItemType Directory -Force -Path (Join-Path $rootDir 'data') | Out-Null
$existing = Test-Path -LiteralPath $configFile
if ($existing) {
    $config = [IO.File]::ReadAllText($configFile)
    $keys = @('JWT_ACCESS_KEY','JWT_REFRESH_KEY')
} else {
    $config = [IO.File]::ReadAllText((Join-Path $rootDir '.env.example'))
    $keys = @('POSTGRES_PASSWORD','MENTOR_PASSWORD','TRAINEE_PASSWORD','JWT_ACCESS_KEY','JWT_REFRESH_KEY')
}
$original = $config
$keys += 'ADMIN_PASSWORD'
if ($config -notmatch '(?m)^ADMIN_LOGIN=') { $config += "`r`nADMIN_LOGIN=admin" }
$generator = [Security.Cryptography.RandomNumberGenerator]::Create()
try {
    foreach ($key in $keys) {
        $pattern = "(?m)^[ \t]*$key[ \t]*=[ \t]*"
        if ($config -match $pattern -and $config -notmatch ($pattern + '(?=\r?$)')) { continue }
        $bytes = New-Object byte[] 32
        $generator.GetBytes($bytes)
        $secret = [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
        if ($config -match $pattern) {
            $config = $config -replace ($pattern + '(?=\r?$)'), "$key=$secret"
        } else {
            $config += "`r`n$key=$secret"
        }
    }
} finally { $generator.Dispose() }
if ($existing -and $config -ceq $original) {
    Write-Output 'Existing .env preserved.'
    return
}
if ($existing) {
    $temporary = "$configFile.$([Guid]::NewGuid().ToString('N')).tmp"
    [IO.File]::WriteAllText($temporary, $config, [Text.UTF8Encoding]::new($false))
    [IO.File]::Replace($temporary, $configFile, [NullString]::Value)
    Write-Output 'Added missing settings. Existing credentials preserved.'
} else {
    $stream = [IO.File]::Open($configFile, [IO.FileMode]::CreateNew)
    try {
        $encoded = [Text.Encoding]::UTF8.GetBytes($config)
        $stream.Write($encoded, 0, $encoded.Length)
    } finally { $stream.Dispose() }
    Write-Output 'Local credentials generated in .env.'
}
