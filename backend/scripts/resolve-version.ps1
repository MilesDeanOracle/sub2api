# Resolve the project version the same way as resolve-version.sh:
# prefer an exact release tag, otherwise read backend/cmd/server/VERSION.
$backendDir = Split-Path -Parent $PSScriptRoot
$repoDir = Split-Path -Parent $backendDir
$versionFile = Join-Path $backendDir 'cmd\server\VERSION'

if (Get-Command git -ErrorAction SilentlyContinue) {
    foreach ($pattern in @('v[0-9]*', '[0-9]*')) {
        $tag = & git -C $repoDir describe --tags --exact-match --match $pattern 2>$null
        if ($LASTEXITCODE -eq 0 -and $tag) {
            Write-Output (($tag | Select-Object -First 1).Trim() -replace '^v', '')
            exit 0
        }
    }
}

Write-Output (Get-Content -Raw -Path $versionFile).Trim()
