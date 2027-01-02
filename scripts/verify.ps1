<#
.SYNOPSIS
    Local verification gate mirroring .github/workflows/ci.yml (Windows PowerShell 5.1 compatible).
.PARAMETER Fast
    Run fast inner-loop checks only (vue-tsc, vitest, go vet, go test without -race or production build).
.PARAMETER RequireRace
    Fail if gcc/CGO is unavailable locally instead of skipping the -race step.
#>
param(
    [switch]$Fast,
    [switch]$RequireRace
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$frontendDir = Join-Path $repoRoot 'frontend'
$tmpExe = Join-Path $repoRoot '.tmp\cs2backup-verify.exe'
$sw = [System.Diagnostics.Stopwatch]::StartNew()

function Invoke-Step {
    param(
        [string]$Label,
        [string]$WorkDir,
        [scriptblock]$Action
    )
    Write-Host "`n==> $Label" -ForegroundColor Cyan
    Push-Location $WorkDir
    try {
        & $Action
        if ($LASTEXITCODE -ne 0) {
            throw "Step '$Label' failed with exit code $LASTEXITCODE."
        }
    } finally {
        Pop-Location
    }
}

try {
    if ($Fast) {
        Invoke-Step 'Frontend type-check (vue-tsc)' $frontendDir { pnpm run type-check }
        Invoke-Step 'Frontend unit tests (vitest)' $frontendDir { pnpm run test:run }
        Invoke-Step 'Go vet' $repoRoot { go vet ./... }
        Invoke-Step 'Go tests' $repoRoot { go test -count=1 ./... }
    } else {
        Invoke-Step 'Frontend type-check and build (pnpm run build)' $frontendDir { pnpm run build }
        Invoke-Step 'Frontend unit tests (pnpm run test:run)' $frontendDir { pnpm run test:run }
        Invoke-Step 'Go vet' $repoRoot { go vet ./... }
        $gccCmd = Get-Command gcc -ErrorAction SilentlyContinue
        if ($gccCmd) {
            Invoke-Step 'Go race tests (./internal/...)' $repoRoot {
                $prevCgo = $env:CGO_ENABLED
                $env:CGO_ENABLED = '1'
                try {
                    go test -race ./internal/... -count=1
                } finally {
                    if ($null -eq $prevCgo) {
                        Remove-Item Env:\CGO_ENABLED -ErrorAction SilentlyContinue
                    } else {
                        $env:CGO_ENABLED = $prevCgo
                    }
                }
            }
        } elseif ($RequireRace) {
            throw 'Go -race requested (-RequireRace), but gcc was not found on PATH.'
        } else {
            Write-Host "`n==> Go race tests (./internal/...) [SKIPPED locally: gcc not on PATH; CI windows-latest runs -race]" -ForegroundColor Yellow
        }
        Invoke-Step 'Go tests (./...)' $repoRoot { go test -count=1 ./... }
        Invoke-Step 'Windows production build check' $repoRoot {
            $tmpDir = Split-Path -Parent $tmpExe
            if (-not (Test-Path $tmpDir)) {
                New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null
            }
            go build -tags 'desktop,production' -o $tmpExe .
        }
    }

    $sw.Stop()
    Write-Host ("`nALL CHECKS PASSED in {0:N1}s." -f $sw.Elapsed.TotalSeconds) -ForegroundColor Green
} finally {
    if (Test-Path $tmpExe) {
        Remove-Item -Path $tmpExe -Force -ErrorAction SilentlyContinue
    }
}
