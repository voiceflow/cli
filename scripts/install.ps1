#
# vf CLI Installation Script for Windows
# This script downloads and installs the latest version of the vf CLI
#
# Usage:
#   iwr -useb https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.ps1 | iex
#   or
#   Invoke-WebRequest -Uri https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.ps1 -UseBasicParsing | Invoke-Expression
#
# Options:
#   $env:VF_INSTALL_DIR - Installation directory (default: $env:LOCALAPPDATA\Programs\vf)
#   $env:VF_VERSION     - Specific version to install (default: latest)
#

[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'

# Configuration
$Repo = "voiceflow/cli"
$BinaryName = "vf.exe"
$DefaultInstallDir = Join-Path $env:LOCALAPPDATA "Programs\vf"
$InstallDir = if ($env:VF_INSTALL_DIR) { $env:VF_INSTALL_DIR } else { $DefaultInstallDir }
$Version = if ($env:VF_VERSION) { $env:VF_VERSION } else { "latest" }

# Helper functions
function Write-ColorOutput {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Message,
        [string]$Color = "White"
    )
    Write-Host $Message -ForegroundColor $Color
}

function Get-LatestVersion {
    try {
        $response = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -UseBasicParsing
        return $response.tag_name
    }
    catch {
        Write-ColorOutput "Failed to get latest version: $_" -Color Red
        exit 1
    }
}

function Test-Checksum {
    param(
        [Parameter(Mandatory = $true)][string]$ArchivePath,
        [Parameter(Mandatory = $true)][string]$ArchiveName,
        [Parameter(Mandatory = $true)][string]$ChecksumsPath
    )
    $expected = $null
    foreach ($line in Get-Content $ChecksumsPath) {
        $fields = $line -split '\s+'
        if ($fields.Count -eq 2 -and $fields[1].TrimStart('*') -eq $ArchiveName) {
            $expected = $fields[0].ToLowerInvariant()
        }
    }
    if (-not $expected) {
        throw "checksums.txt has no checksum for $ArchiveName"
    }
    $actual = (Get-FileHash -Path $ArchivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
        throw "Checksum mismatch for $ArchiveName (expected $expected, got $actual)"
    }
    Write-ColorOutput "Checksum verified" -Color Green
}

# Record the install so `vf update` can recognise and replace it, wherever it is
function Write-InstallReceipt {
    param(
        [Parameter(Mandatory = $true)][string]$BinaryPath,
        [Parameter(Mandatory = $true)][string]$InstalledVersion
    )
    try {
        $receiptDir = Join-Path $HOME ".config\vf"
        New-Item -ItemType Directory -Path $receiptDir -Force | Out-Null
        $receipt = [ordered]@{
            method      = "script"
            path        = (Resolve-Path $BinaryPath).Path
            version     = $InstalledVersion.TrimStart('v')
            installedAt = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
        }
        # WriteAllText writes UTF-8 without the byte order mark that
        # Windows PowerShell's Out-File would add.
        [System.IO.File]::WriteAllText((Join-Path $receiptDir "install.json"), ($receipt | ConvertTo-Json))
    }
    catch {
        Write-ColorOutput "Could not write the install receipt: $_" -Color Yellow
    }
}

function Get-Architecture {
    $arch = $env:PROCESSOR_ARCHITECTURE
    switch ($arch) {
        "AMD64" { return "x86_64" }
        "ARM64" { return "arm64" }
        default {
            Write-ColorOutput "Unsupported architecture: $arch" -Color Red
            exit 1
        }
    }
}

function Install-CLI {
    Write-ColorOutput "Installing vf CLI..." -Color Green

    # Detect architecture
    $arch = Get-Architecture
    Write-ColorOutput "Detected Architecture: $arch" -Color Cyan

    # Get version
    if ($Version -eq "latest") {
        $Version = Get-LatestVersion
        Write-ColorOutput "Latest version: $Version" -Color Cyan
    }

    # Construct download URL
    $archiveName = "vf_Windows_$arch.zip"
    $releaseUrl = "https://github.com/$Repo/releases/download/$Version"
    $downloadUrl = "$releaseUrl/$archiveName"

    Write-ColorOutput "Downloading from: $downloadUrl" -Color Cyan

    # Create temporary directory
    $tempDir = Join-Path $env:TEMP "vf-install-$(New-Guid)"
    New-Item -ItemType Directory -Path $tempDir -Force | Out-Null

    try {
        # Download archive
        $archivePath = Join-Path $tempDir $archiveName
        try {
            Invoke-WebRequest -Uri $downloadUrl -OutFile $archivePath -UseBasicParsing
        }
        catch {
            Write-ColorOutput "Failed to download from $downloadUrl" -Color Red
            Write-ColorOutput "Error: $_" -Color Red
            exit 1
        }

        Write-ColorOutput "Download complete" -Color Green

        # Verify archive
        $checksumsPath = Join-Path $tempDir "checksums.txt"
        try {
            Invoke-WebRequest -Uri "$releaseUrl/checksums.txt" -OutFile $checksumsPath -UseBasicParsing
        }
        catch {
            Write-ColorOutput "Failed to download $releaseUrl/checksums.txt" -Color Red
            Write-ColorOutput "Error: $_" -Color Red
            exit 1
        }
        Test-Checksum -ArchivePath $archivePath -ArchiveName $archiveName -ChecksumsPath $checksumsPath

        # Extract archive
        Write-ColorOutput "Extracting archive..." -Color Cyan
        Expand-Archive -Path $archivePath -DestinationPath $tempDir -Force

        # Create install directory if it doesn't exist
        if (-not (Test-Path $InstallDir)) {
            Write-ColorOutput "Creating installation directory: $InstallDir" -Color Cyan
            New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
        }

        # Install binary
        $binaryPath = Join-Path $InstallDir $BinaryName
        Write-ColorOutput "Installing to $binaryPath..." -Color Cyan

        # Remove existing binary if it exists
        if (Test-Path $binaryPath) {
            Remove-Item $binaryPath -Force
        }

        Copy-Item -Path (Join-Path $tempDir $BinaryName) -Destination $binaryPath -Force

        Write-ColorOutput "vf $Version has been installed to $binaryPath" -Color Green
        Write-InstallReceipt -BinaryPath $binaryPath -InstalledVersion $Version

        # Add to PATH if not already there
        $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
        if ($userPath -notlike "*$InstallDir*") {
            Write-ColorOutput "Adding $InstallDir to your PATH..." -Color Cyan
            [Environment]::SetEnvironmentVariable(
                "Path",
                "$userPath;$InstallDir",
                "User"
            )
            $env:Path = "$env:Path;$InstallDir"
            Write-ColorOutput "Added to PATH. You may need to restart your terminal for changes to take effect." -Color Yellow
        }

        Write-ColorOutput "Installation successful! Run 'vf --help' to get started." -Color Green
        Write-ColorOutput "Note: You may need to restart your terminal or run 'refreshenv' for the PATH changes to take effect." -Color Yellow
    }
    finally {
        # Cleanup
        if (Test-Path $tempDir) {
            Remove-Item $tempDir -Recurse -Force
        }
    }
}

# Main execution
try {
    Install-CLI
}
catch {
    Write-ColorOutput "Installation failed: $_" -Color Red
    exit 1
}
