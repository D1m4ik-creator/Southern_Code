$ErrorActionPreference = 'Stop'
$rootDir = Split-Path -Parent $PSScriptRoot
$configFile = Join-Path $rootDir '.env'
New-Item -ItemType Directory -Force -Path (Join-Path $rootDir 'data') | Out-Null
if (Test-Path -LiteralPath $configFile) {
    Write-Output 'Existing .env preserved.'
    return
}
$config = [IO.File]::ReadAllText((Join-Path $rootDir '.env.example'))
$generator = [Security.Cryptography.RandomNumberGenerator]::Create()
try {
    foreach ($key in @('POSTGRES_PASSWORD','MENTOR_PASSWORD','TRAINEE_PASSWORD','MCP_TOKEN')) {
        $bytes = New-Object byte[] 32
        $generator.GetBytes($bytes)
        $secret = [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()
        $config = $config.Replace("$key=", "$key=$secret")
    }
    $stream = [IO.File]::Open($configFile, [IO.FileMode]::CreateNew)
    try {
        $encoded = [Text.Encoding]::UTF8.GetBytes($config)
        $stream.Write($encoded, 0, $encoded.Length)
    } finally { $stream.Dispose() }
} finally { $generator.Dispose() }
Write-Output 'Local credentials generated in .env.'
