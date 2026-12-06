$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$root = Split-Path -Parent $PSScriptRoot
$assets = Join-Path $root 'assets'
[IO.Directory]::CreateDirectory($assets) | Out-Null
$sizes = @(16, 24, 32, 48, 64, 128, 256)
$images = foreach ($size in $sizes) {
    $bitmap = [Drawing.Bitmap]::new($size, $size)
    $g = [Drawing.Graphics]::FromImage($bitmap)
    $g.SmoothingMode = [Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $g.ScaleTransform($size / 256.0, $size / 256.0)
    $g.Clear([Drawing.Color]::Transparent)
    $ink = [Drawing.SolidBrush]::new([Drawing.ColorTranslator]::FromHtml('#112139'))
    $paper = [Drawing.SolidBrush]::new([Drawing.ColorTranslator]::FromHtml('#EEF6FA'))
    $teal = [Drawing.Pen]::new([Drawing.ColorTranslator]::FromHtml('#20BBA5'), 15)
    $teal.StartCap = $teal.EndCap = [Drawing.Drawing2D.LineCap]::Round
    $lines = [Drawing.Pen]::new([Drawing.ColorTranslator]::FromHtml('#66849E'), 9)
    $shape = [Drawing.Drawing2D.GraphicsPath]::new()
    $shape.AddArc(8, 8, 64, 64, 180, 90)
    $shape.AddArc(184, 8, 64, 64, 270, 90)
    $shape.AddArc(184, 184, 64, 64, 0, 90)
    $shape.AddArc(8, 184, 64, 64, 90, 90)
    $shape.CloseFigure()
    $g.FillPath($ink, $shape)
    $g.FillPolygon($paper, [Drawing.Point[]]@(
        [Drawing.Point]::new(54, 44), [Drawing.Point]::new(139, 44),
        [Drawing.Point]::new(173, 76), [Drawing.Point]::new(173, 190),
        [Drawing.Point]::new(54, 190)
    ))
    $g.DrawLine($lines, 74, 83, 133, 83)
    $g.DrawLine($lines, 74, 108, 141, 108)
    $g.DrawLine($lines, 74, 133, 113, 133)
    $g.DrawLine($teal, 174, 167, 209, 205)
    $g.FillEllipse($ink, 106, 102, 84, 84)
    $g.DrawEllipse($teal, 109, 105, 78, 78)
    $g.DrawLines($teal, [Drawing.Point[]]@(
        [Drawing.Point]::new(126, 148), [Drawing.Point]::new(142, 155), [Drawing.Point]::new(168, 131)
    ))
    $memory = [IO.MemoryStream]::new()
    $bitmap.Save($memory, [Drawing.Imaging.ImageFormat]::Png)
    if ($size -eq 256) { [IO.File]::WriteAllBytes((Join-Path $assets 'icon.png'), $memory.ToArray()) }
    [PSCustomObject]@{ Size = $size; Data = $memory.ToArray() }
    foreach ($resource in $memory, $shape, $lines, $teal, $paper, $ink, $g, $bitmap) { $resource.Dispose() }
}
$binary = [IO.BinaryWriter]::new([IO.File]::Create((Join-Path $assets 'icon.ico')))
try {
    $binary.Write([uint16]0)
    $binary.Write([uint16]1)
    $binary.Write([uint16]$images.Count)
    $offset = 6 + 16 * $images.Count
    foreach ($image in $images) {
        $size = [byte]($image.Size % 256)
        $binary.Write($size)
        $binary.Write($size)
        $binary.Write([uint16]0)
        $binary.Write([uint16]1)
        $binary.Write([uint16]32)
        $binary.Write([uint32]$image.Data.Length)
        $binary.Write([uint32]$offset)
        $offset += $image.Data.Length
    }
    foreach ($image in $images) { $binary.Write([byte[]]$image.Data) }
} finally { $binary.Dispose() }
