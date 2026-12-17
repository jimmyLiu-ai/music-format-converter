#Requires -Version 7.0
$ErrorActionPreference = 'Stop'
if (-not $IsWindows) { throw '请在 Windows 上构建。' }
Push-Location -LiteralPath $PSScriptRoot
try {
    $platform = go env GOOS GOARCH
    if ($LASTEXITCODE -ne 0 -or ($platform -join '/') -ne 'windows/amd64') {
        throw '需要 Windows x64 版 Go 工具链。'
    }

    npm ci --prefix frontend --no-audit --no-fund
    if ($LASTEXITCODE -ne 0) { throw '前端依赖安装失败。' }
    npm run build --prefix frontend
    if ($LASTEXITCODE -ne 0) { throw '前端编译失败。' }

    go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
    if ($LASTEXITCODE -ne 0) { throw 'Windows 资源生成失败。' }

    $output = Join-Path $PSScriptRoot 'build/音乐格式转换'
    New-Item -ItemType Directory -Force -Path $output | Out-Null
    $exe = Join-Path $output '音乐格式转换.exe'
    go build -tags 'desktop,production' -trimpath -ldflags '-s -w -H windowsgui' -o $exe .
    if ($LASTEXITCODE -ne 0) { throw '桌面程序编译失败。' }
    Write-Output $exe
}
finally {
    Pop-Location
}
