$ErrorActionPreference = "Continue"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$PyWorker = Join-Path $ScriptDir "worker-py\main.py"
$NodeWorker = Join-Path $ScriptDir "worker-node\index.js"

Write-Host "[launcher] Starting Python primary worker..."
python $PyWorker
if ($LASTEXITCODE -ne 0) {
    Write-Host "[launcher] Python worker exited with code $LASTEXITCODE. Retrying once in 3s..."
    Start-Sleep -Seconds 3
    python $PyWorker
    if ($LASTEXITCODE -ne 0) {
        Write-Host "[launcher] Python worker failed consecutively ($LASTEXITCODE). Failing over to Node.js worker..."
        node $NodeWorker
    }
}
