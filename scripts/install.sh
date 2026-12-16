#!/usr/bin/env bash
#
# vf CLI Installation Script
# This script downloads and installs the latest version of the vf CLI
# for Linux and macOS systems.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.sh | bash
#   or
#   wget -qO- https://raw.githubusercontent.com/voiceflow/cli/HEAD/scripts/install.sh | bash
#
# Options:
#   VF_INSTALL_DIR - Installation directory (default: /usr/local/bin)
#   VF_VERSION     - Specific version to install (default: latest)
#

set -e

# Configuration
REPO="voiceflow/cli"
DEFAULT_INSTALL_DIR="/usr/local/bin"
USER_INSTALL_DIR="$HOME/.local/bin"
VERSION="${VF_VERSION:-latest}"
BINARY_NAME="vf"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Helper functions
log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Detect operating system
detect_os() {
    local os
    local uname_output="$(uname -s)"
    case "$uname_output" in
        Linux*)     os="Linux" ;;
        Darwin*)    os="Darwin" ;;
        CYGWIN*|MINGW*|MSYS*)    os="Windows" ;;
        *)
            log_error "Unsupported operating system: $uname_output"
            exit 1
            ;;
    esac
    echo "$os"
}

# Detect architecture
detect_arch() {
    local arch
    case "$(uname -m)" in
        x86_64|amd64)   arch="x86_64" ;;
        aarch64|arm64)  arch="arm64" ;;
        *)
            log_error "Unsupported architecture: $(uname -m)"
            exit 1
            ;;
    esac
    echo "$arch"
}

# Download a URL to a file with curl or wget
download() {
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$1" -o "$2"
    elif command -v wget >/dev/null 2>&1; then
        wget -q "$1" -O "$2"
    else
        log_error "curl or wget is required to download the CLI"
        exit 1
    fi
}

# Print the SHA-256 of a file
sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    else
        log_error "sha256sum or shasum is required to verify the download"
        exit 1
    fi
}

# Verify an archive against the release's checksums.txt
verify_checksum() {
    local archive_path="$1"
    local archive_name="$2"
    local checksums_path="$3"
    local expected
    expected=$(awk -v name="$archive_name" '$2 == name || $2 == "*" name {print $1}' "$checksums_path")
    if [ -z "$expected" ]; then
        log_error "checksums.txt has no checksum for $archive_name"
        exit 1
    fi
    local actual
    actual=$(sha256_of "$archive_path")
    if [ "$actual" != "$expected" ]; then
        log_error "Checksum mismatch for $archive_name (expected $expected, got $actual)"
        exit 1
    fi
    log_info "Checksum verified"
}

# Escape a string for a JSON string literal: backslash, quote, and the
# control characters, which JSON forbids unescaped
json_escape() {
    printf '%s' "$1" | LC_ALL=C awk '
        BEGIN {
            ORS = ""
            for (i = 1; i < 32; i++) code[sprintf("%c", i)] = sprintf("\\u%04x", i)
            code["\t"] = "\\t"; code["\r"] = "\\r"
        }
        NR > 1 { print "\\n" }
        {
            out = ""
            for (i = 1; i <= length($0); i++) {
                c = substr($0, i, 1)
                if (c == "\\" || c == "\"") out = out "\\" c
                else if (c in code) out = out code[c]
                else out = out c
            }
            print out
        }'
}

# Record the install so `vf update` can recognise and replace it, wherever it is
write_receipt() {
    local binary_path="$1"
    local version="${2#v}"
    local receipt_home="$HOME"
    # Under Git Bash, MSYS or Cygwin the path is POSIX-style (/c/tools), but
    # vf.exe sees its own path as C:\tools\vf.exe; record the form it sees.
    # vf.exe also looks for the receipt under %USERPROFILE%, which Cygwin's
    # $HOME (/home/<user>) is not.
    if command -v cygpath >/dev/null 2>&1; then
        binary_path=$(cygpath -aw "$binary_path")
        if [ -n "${USERPROFILE:-}" ]; then
            receipt_home=$(cygpath -u "$USERPROFILE")
        fi
    fi
    local receipt_dir="$receipt_home/.config/vf"
    if ! mkdir -p "$receipt_dir" 2>/dev/null; then
        log_warn "Could not write the install receipt to $receipt_dir"
        return 0
    fi
    printf '{\n  "method": "script",\n  "path": "%s",\n  "version": "%s",\n  "installedAt": "%s"\n}\n' \
        "$(json_escape "$binary_path")" "$(json_escape "$version")" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
        > "$receipt_dir/install.json" 2>/dev/null || log_warn "Could not write the install receipt to $receipt_dir"
}

# Get latest version from GitHub
get_latest_version() {
    local latest_url="https://api.github.com/repos/${REPO}/releases/latest"
    local version

    if command -v curl >/dev/null 2>&1; then
        version=$(curl -fsSL "$latest_url" | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')
    elif command -v wget >/dev/null 2>&1; then
        version=$(wget -qO- "$latest_url" | grep '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')
    else
        log_error "curl or wget is required to download the CLI"
        exit 1
    fi

    echo "$version"
}

# Determine installation directory
get_install_dir() {
    # If user specified a directory, use it
    if [ -n "${VF_INSTALL_DIR}" ]; then
        echo "${VF_INSTALL_DIR}"
        return
    fi

    # Try to use /usr/local/bin if we have write access
    if [ -w "$DEFAULT_INSTALL_DIR" ] || [ -w "$(dirname "$DEFAULT_INSTALL_DIR")" ]; then
        echo "$DEFAULT_INSTALL_DIR"
        return
    fi

    # Fall back to user directory
    log_info "No write access to $DEFAULT_INSTALL_DIR, using $USER_INSTALL_DIR instead" >&2
    echo "$USER_INSTALL_DIR"
}

# Download and install
install_cli() {
    local INSTALL_DIR=$(get_install_dir)
    local os=$(detect_os)
    local arch=$(detect_arch)

    log_info "Detected OS: $os"
    log_info "Detected Architecture: $arch"
    log_info "Installation directory: $INSTALL_DIR"

    # Get version
    if [ "$VERSION" = "latest" ]; then
        VERSION=$(get_latest_version)
        log_info "Latest version: $VERSION"
    fi

    # Construct download URL based on OS
    local archive_name
    local archive_format
    if [ "$os" = "Windows" ]; then
        archive_name="${BINARY_NAME}_${os}_${arch}.zip"
        archive_format="zip"
    else
        archive_name="${BINARY_NAME}_${os}_${arch}.tar.gz"
        archive_format="tar.gz"
    fi

    local release_url="https://github.com/${REPO}/releases/download/${VERSION}"
    local download_url="${release_url}/${archive_name}"

    log_info "Downloading from: $download_url"

    # Create temporary directory
    local tmp_dir=$(mktemp -d)
    trap "rm -rf $tmp_dir" EXIT

    # Download archive
    if ! download "$download_url" "$tmp_dir/$archive_name"; then
        log_error "Failed to download from $download_url"
        exit 1
    fi

    log_info "Download complete"

    # Verify archive
    if ! download "${release_url}/checksums.txt" "$tmp_dir/checksums.txt"; then
        log_error "Failed to download ${release_url}/checksums.txt"
        exit 1
    fi
    verify_checksum "$tmp_dir/$archive_name" "$archive_name" "$tmp_dir/checksums.txt"

    # Extract archive based on format
    log_info "Extracting archive..."
    if [ "$archive_format" = "zip" ]; then
        if command -v unzip >/dev/null 2>&1; then
            unzip -q "$tmp_dir/$archive_name" -d "$tmp_dir"
        else
            log_error "unzip is required to extract the archive. Please install unzip and try again."
            exit 1
        fi
    else
        tar -xzf "$tmp_dir/$archive_name" -C "$tmp_dir"
    fi

    # Create install directory if it doesn't exist
    if [ ! -d "$INSTALL_DIR" ]; then
        log_info "Creating installation directory: $INSTALL_DIR"
        mkdir -p "$INSTALL_DIR" || {
            log_error "Failed to create $INSTALL_DIR. Try running with sudo or set VF_INSTALL_DIR to a writable location."
            exit 1
        }
    fi

    # Install binary (Windows binaries have .exe extension)
    local source_binary="$tmp_dir/$BINARY_NAME"
    local target_binary="$INSTALL_DIR/$BINARY_NAME"

    if [ "$os" = "Windows" ]; then
        source_binary="$tmp_dir/${BINARY_NAME}.exe"
        target_binary="$INSTALL_DIR/${BINARY_NAME}.exe"
    fi

    log_info "Installing to $target_binary..."
    if ! mv "$source_binary" "$target_binary"; then
        log_error "Failed to install to $INSTALL_DIR. Try running with sudo or set VF_INSTALL_DIR to a writable location."
        exit 1
    fi

    # Make executable (not needed on Windows, but doesn't hurt)
    chmod +x "$target_binary" 2>/dev/null || true

    log_info "vf ${VERSION} has been installed to $target_binary"

    # Record an absolute path; VF_INSTALL_DIR may be relative
    write_receipt "$(cd "$INSTALL_DIR" && pwd -P)/$(basename "$target_binary")" "$VERSION"

    # Verify installation
    local cmd_to_check="$BINARY_NAME"
    if [ "$os" = "Windows" ]; then
        cmd_to_check="${BINARY_NAME}.exe"
    fi

    if command -v "$cmd_to_check" >/dev/null 2>&1; then
        log_info "Installation successful! Run '$BINARY_NAME --help' to get started."
    else
        log_warn "Installation complete, but $BINARY_NAME is not in your PATH."
        if [ "$os" = "Windows" ]; then
            log_warn "Add $INSTALL_DIR to your PATH environment variable."
        else
            log_warn "Add $INSTALL_DIR to your PATH by adding this to your ~/.bashrc or ~/.zshrc:"
            log_warn "  export PATH=\"\$PATH:$INSTALL_DIR\""
            log_warn ""
            log_warn "Then run: source ~/.bashrc  # or source ~/.zshrc"
        fi
    fi
}

# Main execution
main() {
    log_info "Installing vf CLI..."
    install_cli
}

main
