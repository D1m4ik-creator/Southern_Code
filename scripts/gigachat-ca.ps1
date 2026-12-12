# Application-scoped trust for the GigaChat OAuth and API client.
$ErrorActionPreference = 'Stop'
$rootDir = Split-Path -Parent $PSScriptRoot
$settings = Join-Path $rootDir '.env'
if (-not (Test-Path -LiteralPath $settings)) { throw 'Run scripts/init.ps1 first' }
$certificatePath = Join-Path $rootDir 'data/russian_trusted_root_ca.pem'
$source = 'https://gu-st.ru/content/lending/russian_trusted_root_ca_pem.crt'
$download = Invoke-WebRequest -UseBasicParsing -Uri $source -TimeoutSec 20
$bytes = if ($download.Content -is [byte[]]) { $download.Content } else { [Text.Encoding]::ASCII.GetBytes($download.Content) }
$cert = [Security.Cryptography.X509Certificates.X509Certificate2]::new([byte[]]$bytes)
$sha = [Security.Cryptography.SHA256]::Create()
try {
    $fingerprint = [BitConverter]::ToString($sha.ComputeHash($cert.RawData)).Replace('-', '')
    if ($fingerprint -ne 'D26D2D0231B7C39F92CC738512BA54103519E4405D68B5BD703E9788CA8ECF31' -or
        $cert.NotAfter -le [DateTime]::Now -or $cert.NotBefore -gt [DateTime]::Now) {
        throw 'Unexpected Russian Trusted Root CA. Check the official Sber documentation.'
    }
    $base64 = [Convert]::ToBase64String($cert.RawData, [Base64FormattingOptions]::InsertLineBreaks)
    $pem = "-----BEGIN CERTIFICATE-----`n$base64`n-----END CERTIFICATE-----`n"
    [IO.File]::WriteAllText($certificatePath, $pem, [Text.Encoding]::ASCII)
} finally {
    $sha.Dispose()
    $cert.Dispose()
}
$content = [IO.File]::ReadAllText($settings)
if ($content -match '(?m)^GIGACHAT_CA_FILE=(?=\r?$)') {
    $content = $content -replace '(?m)^GIGACHAT_CA_FILE=(?=\r?$)', 'GIGACHAT_CA_FILE=/data/russian_trusted_root_ca.pem'
    [IO.File]::WriteAllText($settings, $content, [Text.UTF8Encoding]::new($false))
}
Write-Output 'Verified application CA in data/. Existing non-empty CA settings are preserved.'
