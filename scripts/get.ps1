$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$Repo = if ($env:VPSWATCH_REPO) { $env:VPSWATCH_REPO } else { 'Khaymah/vpswatch' }
$Version = if ($env:VPSWATCH_VERSION) { $env:VPSWATCH_VERSION } else { 'latest' }
$ReleaseKey = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBLXE/w/YzXrTqjT9rJ4Y1CC0p8pSRX6+cSvXbb8dekn'
$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }

[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

if ($Version -eq 'latest') {
    $Releases = Invoke-RestMethod -UseBasicParsing "https://api.github.com/repos/$Repo/releases?per_page=30"
    $Tags = @($Releases | ForEach-Object { $_ } | Where-Object { -not $_.draft } | ForEach-Object { $_.tag_name })
    $Version = $Tags | Where-Object { $_ -match '\Av\d+\.\d+\.\d+\z' } | Select-Object -First 1
    if (-not $Version) { $Version = $Tags | Where-Object { $_ -match '\Av\d+\.\d+\.\d+-rc\.\d+\z' } | Select-Object -First 1 }
    if (-not $Version) { throw "could not find the latest release" }
}
if ($Version -notmatch '\Av\d+\.\d+\.\d+(-rc\.\d+)?\z') { throw "version must look like v1.2.3" }

$Base = if ($env:VPSWATCH_BASE_URL) { $env:VPSWATCH_BASE_URL } else { "https://github.com/$Repo/releases/download/$Version" }
$Name = "vpswatch-cli_$($Version.TrimStart('v'))_windows_$Arch"
$Tmp = Join-Path ([IO.Path]::GetTempPath()) ("vpswatch-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $Tmp | Out-Null

try {
    Write-Host "Downloading vpswatch $Version ..."
    Invoke-WebRequest -UseBasicParsing "$Base/$Name.zip" -OutFile "$Tmp\$Name.zip"
    Invoke-WebRequest -UseBasicParsing "$Base/checksums.txt" -OutFile "$Tmp\checksums.txt"

    $AllowUnsigned = $env:VPSWATCH_ALLOW_UNSIGNED -eq '1'
    if (Get-Command ssh-keygen -ErrorAction SilentlyContinue) {
        Invoke-WebRequest -UseBasicParsing "$Base/checksums.txt.sig" -OutFile "$Tmp\checksums.txt.sig"
        [IO.File]::WriteAllText("$Tmp\signers", "vpswatch-release $ReleaseKey`n")
        $Verify = Start-Process -FilePath 'ssh-keygen' -NoNewWindow -Wait -PassThru `
            -ArgumentList @('-Y', 'verify', '-f', 'signers', '-I', 'vpswatch-release', '-n', 'vpswatch-release', '-s', 'checksums.txt.sig') `
            -WorkingDirectory $Tmp -RedirectStandardInput "$Tmp\checksums.txt" -RedirectStandardOutput "$Tmp\verify.out" -RedirectStandardError "$Tmp\verify.err"
        if ($Verify.ExitCode -ne 0 -and -not $AllowUnsigned) { throw "the release signature does not verify; nothing was installed" }
    } elseif (-not $AllowUnsigned) {
        throw "ssh-keygen is needed to verify the release signature (Settings > Apps > Optional features > OpenSSH Client); nothing was installed"
    }

    $Line = Get-Content "$Tmp\checksums.txt" | Where-Object { $_ -match "\s$([regex]::Escape($Name))\.zip$" } | Select-Object -First 1
    if (-not $Line) { throw "$Name.zip is not listed in checksums.txt" }
    $Want = ($Line -split '\s+')[0]
    $Got = (Get-FileHash -Algorithm SHA256 "$Tmp\$Name.zip").Hash.ToLower()
    if ($Got -ne $Want) { throw "checksum mismatch; nothing was installed" }

    Expand-Archive -Path "$Tmp\$Name.zip" -DestinationPath $Tmp -Force
    $Dir = Join-Path $env:LOCALAPPDATA 'vpswatch'
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    $Exe = Join-Path $Dir 'vpswatch.exe'
    $Old = $null
    Get-ChildItem $Dir -Filter 'vpswatch.exe.*.old' -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
    if (Test-Path $Exe) {
        Remove-Item "$Exe.old" -Force -ErrorAction SilentlyContinue
        $Old = if (Test-Path "$Exe.old") { "$Exe.$([guid]::NewGuid().ToString('N')).old" } else { "$Exe.old" }
        Move-Item $Exe $Old -Force
    }
    try {
        Copy-Item "$Tmp\$Name\vpswatch.exe" $Exe -Force
    } catch {
        if ($Old) { Move-Item $Old $Exe -Force -ErrorAction SilentlyContinue }
        throw
    }
    if ($Old) { Remove-Item $Old -Force -ErrorAction SilentlyContinue }
    Write-Host "Installed $Dir\vpswatch.exe"

    $UserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not (($UserPath -split ';') -contains $Dir)) {
        [Environment]::SetEnvironmentVariable('Path', (($UserPath.TrimEnd(';') + ';' + $Dir).TrimStart(';')), 'User')
        $env:Path = "$env:Path;$Dir"
        Write-Host "Added $Dir to your PATH (new terminals will have it)."
    }

    if ($env:VPSWATCH_NO_SHORTCUT -ne '1') {
        try {
            $Shell = New-Object -ComObject WScript.Shell
            foreach ($Folder in @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('Programs'))) {
                if (-not $Folder) { continue }
                $Link = $Shell.CreateShortcut((Join-Path $Folder 'vpswatch.lnk'))
                $Link.TargetPath = Join-Path $Dir 'vpswatch.exe'
                $Link.WorkingDirectory = $Dir
                $Link.Description = 'Open the vpswatch dashboard of your default server'
                $Link.Save()
            }
            Write-Host "Added a vpswatch shortcut to the Desktop and the Start menu (it opens your default server)."
        } catch {
            Write-Host "Could not add shortcuts: $($_.Exception.Message)"
        }
    }
} finally {
    Remove-Item -Recurse -Force $Tmp -ErrorAction SilentlyContinue
}

if ($env:VPSWATCH_NO_SETUP -ne '1') {
    & (Join-Path $env:LOCALAPPDATA 'vpswatch\vpswatch.exe') setup
}
