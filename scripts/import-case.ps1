param([Parameter(Mandatory)] [string] $CaseDir, [switch] $Extract)
$ErrorActionPreference = 'Stop'
$rootDir = Split-Path -Parent $PSScriptRoot
$target = Join-Path $rootDir 'data'
$files = [ordered]@{
    'engineering_files/Вал 1 чертеж.pdf' = 'shaft-1.pdf'
    'engineering_files/Вал 2 Чертеж.pdf' = 'shaft-2.pdf'
    'engineering_files/Корпус 1.pdf' = 'housing-1.pdf'
    'engineering_files/Корпус 2 чертеж.pdf' = 'housing-2.pdf'
    'engineering_files/Корпус 1_requirements.png' = 'housing-1-requirements.png'
    'engineering_files/Корпус 2 чертеж_requirements.png' = 'housing-2-requirements.png'
    'engineering_files/Вал 1 чертеж_requirements.png' = 'shaft-1-requirements.png'
    'engineering_files/Вал 2 Чертеж_requirements.png' = 'shaft-2-requirements.png'
    'engineering_files/Вал 2 исполнение.png' = 'shaft-2-variants.png'
    'engineering_files/Техническое задание.txt' = 'assignment.txt'
    'engineering_files/Техническое задание.docx' = 'assignment.docx'
    'engineering_files/Тех. возможности завода на 31.01.2026 г..doc' = 'capabilities.doc'
    'engineering_files/Оборудование предприятия.txt' = 'equipment.txt'
    'engineering_files/Оборудование предприятия.pdf' = 'equipment.pdf'
    'tools_files/Лист1_cells.txt' = 'tools.txt'
    'tools_files/Перечень инструмента на складе.xlsx' = 'inventory.xlsx'
    'tools_files/Горбацевич А.Ф. 2007 Курсовое проектирование по технологии машиностроения (2).djvu' = 'handbook.djvu'
}
foreach ($source in $files.Keys) {
    if (-not (Test-Path -LiteralPath (Join-Path $CaseDir $source) -PathType Leaf)) {
        throw "Missing case file: $source"
    }
}
New-Item -ItemType Directory -Force -Path $target | Out-Null
foreach ($source in $files.Keys) {
    $from = Join-Path $CaseDir $source
    $to = Join-Path $target $files[$source]
    Copy-Item -LiteralPath $from -Destination $to
    if ((Get-FileHash -LiteralPath $from).Hash -ne (Get-FileHash -LiteralPath $to).Hash) {
        throw "Checksum mismatch: $source"
    }
}
Write-Output "Verified $($files.Count) case files in data/."
if ($Extract) {
    $image = docker image ls --quiet southern-code-import:local
    if (-not $image) {
        docker build -t southern-code-import:local -f (Join-Path $PSScriptRoot 'extract.Dockerfile') $PSScriptRoot
        if ($LASTEXITCODE -ne 0) { throw "Extractor build failed" }
    }
    $extractor = Join-Path $PSScriptRoot 'extract.sh'
    docker run --rm --network none --entrypoint /bin/sh --mount "type=bind,source=$target,target=/data" --mount "type=bind,source=$extractor,target=/extract.sh,readonly" southern-code-import:local /extract.sh
    if ($LASTEXITCODE -ne 0) { throw "Case extraction failed" }
    Write-Output 'Extracted handbook and capabilities in data/.'
}
