$ErrorActionPreference = 'Stop'

$projectDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$frontendDir = Join-Path $projectDir 'frontend'
$outputDir = Join-Path $projectDir 'build\bin'
$windowsResourceDir = Join-Path $projectDir 'build\windows'
$resourceScript = Join-Path $windowsResourceDir 'app.rc'
$resourceObject = Join-Path $projectDir 'echworkersnext_windows_amd64.syso'
$bundledGo = Join-Path $projectDir '.tools\go\bin\go.exe'
$runtimeNode = 'C:\Users\YangChangkun\.cache\codex-runtimes\codex-primary-runtime\dependencies\node\bin'
$runtimePnpm = 'C:\Users\YangChangkun\.cache\codex-runtimes\codex-primary-runtime\dependencies\bin\fallback'

$goCommand = Get-Command go -ErrorAction SilentlyContinue
if (Test-Path $bundledGo) {
    $goExe = $bundledGo
} elseif ($goCommand) {
    $goExe = $goCommand.Source
} else {
    throw 'Go was not found. Install Go 1.23 or newer from https://go.dev/dl/.'
}

if ((Test-Path $runtimeNode) -and (Test-Path $runtimePnpm)) {
    $env:PATH = "$runtimeNode;$runtimePnpm;$env:PATH"
}
if (-not (Get-Command pnpm -ErrorAction SilentlyContinue)) {
    throw 'pnpm was not found. Install Node.js and pnpm first.'
}

$bundledModuleCache = Join-Path $projectDir '.tools\gomodcache'
if (Test-Path $bundledModuleCache) {
    $env:GOMODCACHE = $bundledModuleCache
} else {
    $env:GOMODCACHE = Join-Path $projectDir '.cache\gomod'
}
$env:GOCACHE = Join-Path $projectDir '.cache\gobuild'
$env:CI = 'true'

Push-Location $frontendDir
try {
    pnpm install --frozen-lockfile
    if ($LASTEXITCODE -ne 0) { throw 'Installing frontend dependencies failed.' }
    pnpm build
    if ($LASTEXITCODE -ne 0) { throw 'Building the frontend failed.' }
} finally {
    Pop-Location
}

Push-Location $projectDir
try {
    & $goExe mod download
    if ($LASTEXITCODE -ne 0) { throw 'Downloading Go modules failed.' }

    $windresCommand = Get-Command windres -ErrorAction SilentlyContinue
    $windresExe = if ($windresCommand) { $windresCommand.Source } else { 'C:\Qt\Qt5.14.2\Tools\mingw730_64\bin\windres.exe' }
    if (Test-Path $windresExe) {
        $oldPath = $env:PATH
        $env:PATH = "$(Split-Path $windresExe);$env:PATH"
        Push-Location $windowsResourceDir
        try {
            & $windresExe -i (Split-Path -Leaf $resourceScript) -o $resourceObject -O coff
            if ($LASTEXITCODE -ne 0) { throw 'Compiling the Windows icon resource failed.' }
        } finally {
            Pop-Location
            $env:PATH = $oldPath
        }
    } elseif (-not (Test-Path $resourceObject)) {
        throw 'windres was not found and no precompiled Windows icon resource is available.'
    } else {
        Write-Warning 'windres was not found; using the existing precompiled icon resource.'
    }

    & $goExe test ./...
    if ($LASTEXITCODE -ne 0) { throw 'Go tests failed.' }
    New-Item -ItemType Directory -Force -Path $outputDir | Out-Null
    & $goExe build -trimpath -tags 'desktop,production' -ldflags '-H windowsgui -s -w' -o (Join-Path $outputDir 'ECHWorkersNext.exe') .
    if ($LASTEXITCODE -ne 0) { throw 'Building the Windows executable failed.' }
} finally {
    Pop-Location
}

Write-Host "Build complete: $outputDir\ECHWorkersNext.exe" -ForegroundColor Green
