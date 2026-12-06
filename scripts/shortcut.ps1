$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$exe = (Resolve-Path -LiteralPath (Join-Path $root 'dist/LogAnalyzer-0.1.0-windows-x64/LogAnalyzer.exe')).Path
$desktop = [Environment]::GetFolderPath([Environment+SpecialFolder]::DesktopDirectory)
if (!$desktop -or !(Test-Path -LiteralPath $desktop -PathType Container)) { throw 'Área de trabalho indisponível.' }
$location = Join-Path $desktop 'LogAnalyzer.lnk'
$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($location)
if ((Test-Path -LiteralPath $location) -and $shortcut.TargetPath -ne $exe) { throw 'Já existe um atalho LogAnalyzer com outro destino.' }
$shortcut.TargetPath = $exe
$shortcut.WorkingDirectory = Split-Path -Parent $exe
$shortcut.IconLocation = "$exe,0"
$shortcut.Description = 'Analisador de logs locais'
$shortcut.Save()
Write-Output $location
