$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '1'
    $env:GOTELEMETRY = 'off'
    $version = '0.1.0'
    $target = "dist/LogAnalyzer-$version-windows-x64"
    $archive = "$target.zip"
    $resource = 'cmd/loganalyzer/icon_windows_amd64.syso'
    $resourceSource = 'cmd/loganalyzer/icon_windows_amd64.rc'
    if (Test-Path $resource) { throw "Recurso já existe: $resource" }
    if (Test-Path $resourceSource) { throw "Recurso já existe: $resourceSource" }
    New-Item -ItemType Directory -Force "$target/notices" | Out-Null
    try {
        Set-Content -LiteralPath $resourceSource -Encoding Ascii -Value @"
1 ICON "assets/icon.ico"
1 VERSIONINFO
 FILEVERSION 0,1,0,0
 PRODUCTVERSION 0,1,0,0
 FILEOS 0x40004
 FILETYPE 0x1
BEGIN
 BLOCK "StringFileInfo"
 BEGIN
  BLOCK "041604B0"
  BEGIN
   VALUE "FileDescription", "LogAnalyzer"
   VALUE "FileVersion", "$version"
   VALUE "OriginalFilename", "LogAnalyzer.exe"
   VALUE "ProductName", "LogAnalyzer"
   VALUE "ProductVersion", "$version"
  END
 END
 BLOCK "VarFileInfo"
 BEGIN
  VALUE "Translation", 0x0416, 1200
 END
END
"@
        windres --input-format=rc --output-format=coff --codepage=65001 -I . -i $resourceSource -o $resource
        if ($LASTEXITCODE) { throw 'Falha ao incorporar o ícone.' }
        Remove-Item -LiteralPath $resourceSource
        go build -trimpath -buildvcs=false -ldflags '-s -w -H=windowsgui' -o "$target/LogAnalyzer.exe" ./cmd/loganalyzer
        if ($LASTEXITCODE) { throw 'Falha na compilação.' }
    } finally {
        if (Test-Path $resource) { Remove-Item -LiteralPath $resource }
        if (Test-Path $resourceSource) { Remove-Item -LiteralPath $resourceSource }
    }
    Copy-Item -LiteralPath LICENSE,README.md -Destination $target -Force
    New-Item -ItemType Directory -Force "$target/docs" | Out-Null
    Copy-Item -LiteralPath docs/dashboard.png,docs/explorador.png,docs/registro.png,docs/padroes.png -Destination "$target/docs" -Force
    $deps = go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/loganalyzer
    if ($LASTEXITCODE) { throw 'Falha ao identificar dependências.' }
    foreach ($dep in ($deps | Where-Object { $_ } | Sort-Object -Unique)) {
        $name, $version, $src = $dep -split '\|', 3
        $out = Join-Path "$target/notices" ($name -replace '/', '_')
        foreach ($notice in Get-ChildItem -LiteralPath $src -File | Where-Object { $_.Name -match '^(licen[cs]e|copying|notice|copyright|ofl|unlicense)' }) {
            New-Item -ItemType Directory -Force $out | Out-Null
            Copy-Item -LiteralPath $notice.FullName -Destination $out -Force
        }
    }
    $goRoot = go env GOROOT
    Copy-Item -LiteralPath (Join-Path $goRoot 'LICENSE') -Destination "$target/notices/Go-LICENSE" -Force
    Copy-Item -LiteralPath (Join-Path $goRoot 'PATENTS') -Destination "$target/notices/Go-PATENTS" -Force
    $compiler = go env CC
    $command = Get-Command $compiler
    $licenseRoot = Join-Path (Split-Path -Parent (Split-Path -Parent $command.Source)) 'share/licenses'
    foreach ($component in 'crt', 'headers', 'compiler-rt', 'gcc-libs') {
        $source = Join-Path $licenseRoot $component
        if (Test-Path -LiteralPath $source -PathType Container) {
            $destination = "$target/notices/native-$component"
            New-Item -ItemType Directory -Force $destination | Out-Null
            Get-ChildItem -LiteralPath $source -File | Copy-Item -Destination $destination -Force
        }
    }
    $fyne = go list -m -f '{{.Dir}}' fyne.io/fyne/v2
    foreach ($file in Get-ChildItem -LiteralPath (Join-Path $fyne 'theme') -Recurse -File | Where-Object { $_.Name -match '^(licen[cs]e|copying|notice|copyright|ofl)' }) {
        $relative = $file.FullName.Substring($fyne.Length + 1)
        $destination = Join-Path "$target/notices/fyne.io_fyne_v2" $relative
        New-Item -ItemType Directory -Force (Split-Path -Parent $destination) | Out-Null
        Copy-Item -LiteralPath $file.FullName -Destination $destination -Force
    }
    $glfw = go list -m -f '{{.Dir}}' github.com/go-gl/glfw/v3.4/glfw
    foreach ($file in Get-ChildItem -LiteralPath (Join-Path $glfw 'glfw') -Recurse -File | Where-Object { $_.Name -match '^(licen[cs]e|copying|notice|copyright)' }) {
        $relative = $file.FullName.Substring($glfw.Length + 1)
        $destination = Join-Path "$target/notices/github.com_go-gl_glfw_v3.4_glfw" $relative
        New-Item -ItemType Directory -Force (Split-Path -Parent $destination) | Out-Null
        Copy-Item -LiteralPath $file.FullName -Destination $destination -Force
    }
    tar.exe -a -cf $archive -C $target LogAnalyzer.exe README.md LICENSE docs notices
    if ($LASTEXITCODE) { throw 'Falha ao criar o ZIP.' }
    $hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText([IO.Path]::GetFullPath("$archive.sha256"), "$hash  $(Split-Path -Leaf $archive)$([Environment]::NewLine)")
} finally { Pop-Location }
