# curator 本地/服务器启动包装（PowerShell 7+）。
#
# 从仓库根目录的 .env.curator 读取 LLM / 数据库变量（该文件已被 .gitignore 忽略），
# 然后调用 go run ./cmd/curator。没有把任何密钥写进脚本。
#
# 用法：
#   pwsh -File scripts/curator.ps1 doctor
#   pwsh -File scripts/curator.ps1 run -Smoke -TargetDate 2026-12-09
#   pwsh -File scripts/curator.ps1 run
#   pwsh -File scripts/curator.ps1 status -TargetDate 2026-12-09
param(
    [Parameter(Position = 0)]
    [ValidateSet('doctor', 'run', 'status')]
    [string]$Command = 'doctor',

    [string]$TargetDate,
    [int]$Limit = 0,
    [switch]$Smoke,
    [switch]$Fixture,
    [switch]$DryRun,
    [string]$DatabaseUrl,
    [string]$ZhihuBin
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$envFile = Join-Path $repo '.env.curator'

if (Test-Path -LiteralPath $envFile) {
    Get-Content -LiteralPath $envFile | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith('#') -and $line.Contains('=')) {
            $i = $line.IndexOf('=')
            $key = $line.Substring(0, $i).Trim()
            $value = $line.Substring($i + 1).Trim().Trim('"').Trim("'")
            [Environment]::SetEnvironmentVariable($key, $value, 'Process')
        }
    }
}
else {
    Write-Warning "未找到 $envFile；请按 README 创建，或直接用环境变量注入。"
}

if ($ZhihuBin) { $env:ZHIHU_CLI_BIN = $ZhihuBin }
if (-not $env:ZHIHU_CLI_BIN) {
    $env:ZHIHU_CLI_BIN = 'C:\Users\ppp07\AppData\Local\ZhihuCLI\current\zhihu-cli.exe'
}
if ($DatabaseUrl) { $env:DATABASE_URL = $DatabaseUrl }
if (-not $env:DATABASE_URL) {
    # 本机 compose 的默认 PG，仅用于本地验收；生产请在 .env.curator 里覆盖。
    $env:DATABASE_URL = 'postgres://ec:ecpass@127.0.0.1:55432/exploration?sslmode=disable'
}

if ($Smoke) {
    if (-not $env:CURATOR_MIN) { $env:CURATOR_MIN = '1' }
    if (-not $env:CURATOR_GENERATE) { $env:CURATOR_GENERATE = '2' }
    if ($Limit -eq 0) { $Limit = 2 }
}

Push-Location (Join-Path $repo 'server')
try {
    $goArgs = @('run', './cmd/curator', $Command)
    if ($Command -ne 'doctor') {
        if ($TargetDate) { $goArgs += @('-target-date', $TargetDate) }
        if ($Limit -gt 0) { $goArgs += @('-limit', $Limit.ToString()) }
        if ($Fixture) { $goArgs += '-fixture' }
        if ($DryRun) { $goArgs += '-dry-run' }
    }
    & go @goArgs
    exit $LASTEXITCODE
}
finally {
    Pop-Location
}
