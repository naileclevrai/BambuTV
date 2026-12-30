# Compile l'application et récupère go2rtc (Windows et Raspberry Pi 64 bits).
# Prérequis : Go 1.26 ou plus récent (https://go.dev/dl/).
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$base = 'https://github.com/AlexxIT/go2rtc/releases/download/v1.11.0'
$targets = @(
    @{ OS = 'windows'; Arch = 'amd64'; Exe = '.exe'; File = 'go2rtc_win64.zip'; Sha = '581e7d4974df534c6412bde40b60feca5ac26f38a0491b5be879e8b680626668' },
    @{ OS = 'linux'; Arch = 'arm64'; Exe = ''; File = 'go2rtc_linux_arm64'; Sha = '876cb62cd9140e8bb21db02b4539d44aed5b565bc24996cb94f8b9e87ea035f0' }
)
$env:CGO_ENABLED = '0'
try {
    foreach ($t in $targets) {
        $dir = "dist/$($t.OS)-$($t.Arch)"
        New-Item -ItemType Directory -Force $dir | Out-Null
        $env:GOOS = $t.OS; $env:GOARCH = $t.Arch
        go build -trimpath -ldflags '-s -w' -o "$dir/bambutv$($t.Exe)" .
        if ($LASTEXITCODE) { throw 'Échec de la compilation' }

        $bin = "$dir/go2rtc$($t.Exe)"
        if (Test-Path $bin) { continue }
        $tmp = "$dir/$($t.File).tmp"
        Invoke-WebRequest "$base/$($t.File)" -OutFile $tmp
        if ((Get-FileHash $tmp).Hash -ne $t.Sha) { Remove-Item $tmp; throw "Empreinte incorrecte : $($t.File)" }
        if ($t.File -like '*.zip') {
            Rename-Item $tmp 'go2rtc.zip'
            Expand-Archive "$dir/go2rtc.zip" $dir -Force
            Get-ChildItem "$dir/go2rtc_*.exe" | Move-Item -Destination $bin
            Remove-Item "$dir/go2rtc.zip"
        } else { Move-Item $tmp $bin }
    }
} finally { Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue }
Write-Host 'Terminé : dossier dist'
