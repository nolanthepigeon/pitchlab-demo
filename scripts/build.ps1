$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

Write-Host "[1/4] Building minified frontend bundle (no source maps)..."
node tools/build-deploy.mjs
if ($LASTEXITCODE -ne 0) { throw "Frontend bundle build failed" }

Write-Host "[2/4] Syncing production frontend assets into internal/web/dist_prod..."
$EmbedDir = Join-Path $Root "internal\web\dist_prod"
if (Test-Path $EmbedDir) {
  $Expected = [System.IO.Path]::GetFullPath($EmbedDir)
  $Actual = (Resolve-Path -LiteralPath $EmbedDir).ProviderPath
  if ($Actual -ne $Expected -or ((Get-Item -LiteralPath $Actual).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
    throw "Unexpected production assets directory"
  }
  foreach ($Asset in Get-ChildItem -LiteralPath $Actual -Force) {
    if ($Asset.Name -eq ".keep") { continue }
    if ([IO.Path]::GetDirectoryName($Asset.FullName) -ne $Actual -or ($Asset.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
      throw "Unexpected production asset path"
    }
    Remove-Item -LiteralPath $Asset.FullName -Recurse -Force
  }
} else {
  New-Item -ItemType Directory -Force -Path $EmbedDir | Out-Null
}
Copy-Item -Path (Join-Path $Root ".deploy\*") -Destination $EmbedDir -Recurse -Force

$BuildDir = Join-Path $Root "build"
New-Item -ItemType Directory -Force -Path $BuildDir | Out-Null

Write-Host "[3/4] Compiling Windows and Linux amd64 binaries..."
$PreviousGOOS, $PreviousGOARCH, $PreviousCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
  $env:CGO_ENABLED = "0"
  $env:GOOS = "windows"
  $env:GOARCH = "amd64"
  go build -trimpath -ldflags="-s -w" -o (Join-Path $BuildDir "pitchlab-server-windows-amd64.exe") ./cmd/server
  if ($LASTEXITCODE -ne 0) { throw "Windows build failed" }
  $env:GOOS = "linux"
  go build -trimpath -ldflags="-s -w" -o (Join-Path $BuildDir "pitchlab-server-linux-amd64") ./cmd/server
  if ($LASTEXITCODE -ne 0) { throw "Linux build failed" }

  Write-Host "[4/4] Packaging binaries, deployment templates and operator docs..."
  $env:GOOS = $null
  $env:GOARCH = $null
  go run ./scripts
  if ($LASTEXITCODE -ne 0) { throw "Release packaging failed" }
} finally {
  $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $PreviousGOOS, $PreviousGOARCH, $PreviousCGO
}

Write-Host "`nBuild succeeded! Artifacts:"
Get-ChildItem $BuildDir | Select-Object Name, @{Name="SizeMB";Expression={[math]::Round($_.Length/1MB,2)}} | Format-Table -AutoSize
