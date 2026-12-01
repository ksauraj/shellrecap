# Installs the latest shellrecap release for this machine and starts it:
#
#   irm https://raw.githubusercontent.com/ksauraj/shellrecap/master/setup.ps1 | iex
#
# The binary is checked against the release's checksums before it's
# installed, into %LOCALAPPDATA%\Programs\shellrecap, or
# $env:SHELLRECAP_INSTALL_DIR if it's set. Set $env:SHELLRECAP_NO_RUN = 1 to
# install without starting it.
#
# Works in Windows PowerShell 5.1 and PowerShell 7. It runs in its own
# scope, so it leaves no variables behind in the shell it's piped into.
& {
    $ErrorActionPreference = 'Stop'
    $repo = 'ksauraj/shellrecap'

    # PROCESSOR_ARCHITEW6432 is the real one when 32-bit PowerShell runs
    # on 64-bit Windows
    $arch = $env:PROCESSOR_ARCHITEW6432
    if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
    switch ($arch) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "shellrecap has no build for $arch Windows. See https://github.com/$repo/releases" }
    }

    $asset = "shellrecap-windows-$arch.exe"
    $base = "https://github.com/$repo/releases/latest/download"
    $folder = $env:SHELLRECAP_INSTALL_DIR
    if (-not $folder) { $folder = Join-Path $env:LOCALAPPDATA 'Programs\shellrecap' }
    New-Item -ItemType Directory -Force -Path $folder | Out-Null
    $exe = Join-Path $folder 'shellrecap.exe'
    $download = "$exe.download"

    Write-Host "Downloading shellrecap for windows/$arch..."
    # Windows PowerShell 5.1 needs to be told to use TLS 1.2, which GitHub
    # requires, and is slow while it draws download progress
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $progress = $ProgressPreference
    $ProgressPreference = 'SilentlyContinue'
    try {
        try {
            Invoke-WebRequest -Uri "$base/$asset" -OutFile $download -UseBasicParsing
        }
        catch {
            throw "Couldn't download $base/$asset : $($_.Exception.Message)"
        }

        $sums = $null
        try {
            $sums = (Invoke-WebRequest -Uri "$base/checksums.txt" -UseBasicParsing).Content
            if ($sums -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($sums) }
        }
        catch {
            $status = 0
            if ($_.Exception.Response) { $status = [int]$_.Exception.Response.StatusCode }
            if ($status -ne 404) {
                throw "Couldn't download the release's checksums to check the binary with, so it wasn't installed. Try again."
            }
            # Releases from before checksums were published
            Write-Warning "This release has no checksums, so the download couldn't be checked."
        }
        if ($sums) {
            $want = $null
            foreach ($line in $sums -split "`n") {
                $fields = $line.Trim() -split '\s+'
                if ($fields.Count -eq 2 -and $fields[1].TrimStart('*') -eq $asset) { $want = $fields[0] }
            }
            if (-not $want) { throw "The release's checksums don't list $asset." }
            $got = (Get-FileHash -Algorithm SHA256 -Path $download).Hash
            if ($got -ne $want) { throw "The download doesn't match the release's checksum, so it wasn't installed." }
            Write-Host "Checked the download against the release's checksums"
        }
        Move-Item -Force $download $exe
    }
    finally {
        $ProgressPreference = $progress
        Remove-Item -Force -ErrorAction SilentlyContinue $download
    }
    Write-Host "Installed $exe"

    # Say how to put the folder on PATH, without changing it behind anyone's back
    $onPath = ($env:Path -split ';') | Where-Object { $_.TrimEnd('\') -ieq $folder.TrimEnd('\') }
    if (-not $onPath) {
        Write-Host ""
        Write-Host "$folder isn't on your PATH yet. To run shellrecap from anywhere, run this once:"
        $quoted = $folder -replace "'", "''"
        Write-Host "  [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ';$quoted', 'User')"
        Write-Host "then open a new terminal."
    }

    if (-not $env:SHELLRECAP_NO_RUN) {
        & $exe
    }
}
