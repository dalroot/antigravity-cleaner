#!/usr/bin/env bash
set -e

APP_NAME="antigravity-cleaner"
INSTALL_DIR="${HOME}/.local/bin"
REPO="dalroot/antigravity-cleaner"
VERSION="v5.8.0"

echo "===================================================="
echo "  ⚡ Antigravity Cleaner — Universal AI Freedom Toolkit (${VERSION})"
echo "  ✨ Universal Support: Auto-detects ALL Antigravity Versions (1.x, 2.x, IDE & CLI)"
echo "===================================================="

# 1. Detect OS and Architecture
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "${ARCH}" in
    x86_64|amd64)
        ARCH="amd64"
        ;;
    arm64|aarch64)
        ARCH="arm64"
        ;;
    *)
        echo "❌ Unsupported architecture: ${ARCH}"
        exit 1
        ;;
esac

TARGET_NAME="${APP_NAME}-${OS}-${ARCH}"
DEST="${INSTALL_DIR}/${APP_NAME}"

mkdir -p "${INSTALL_DIR}"

# 2. Check local build only when invoked directly from a local checkout (never when piped via curl | bash)
SCRIPT_DIR=""
SMART_PROXY_CHOICE=""
for arg in "$@"; do
    case "${arg}" in
        --smart-proxy)
            SMART_PROXY_CHOICE="on"
            ;;
        --no-smart-proxy)
            SMART_PROXY_CHOICE="off"
            ;;
        --local)
            SCRIPT_DIR="$(pwd)"
            ;;
    esac
done
if [ -z "${SCRIPT_DIR}" ] && [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
    SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd || echo "")"
fi

if [ -n "${SCRIPT_DIR}" ] && [ -f "${SCRIPT_DIR}/dist/${APP_NAME}" ]; then
    echo "📦 Installing from local build (dist/${APP_NAME})..."
    cp "${SCRIPT_DIR}/dist/${APP_NAME}" "${DEST}"
elif [ -n "${SCRIPT_DIR}" ] && [ -f "${SCRIPT_DIR}/dist/${TARGET_NAME}" ]; then
    echo "📦 Installing from local build (${TARGET_NAME})..."
    cp "${SCRIPT_DIR}/dist/${TARGET_NAME}" "${DEST}"
elif [ -n "${SCRIPT_DIR}" ] && [ -f "${SCRIPT_DIR}/bin/antigravity" ]; then
    echo "📦 Installing from local bin/antigravity..."
    cp "${SCRIPT_DIR}/bin/antigravity" "${DEST}"
else
    echo "🌐 Downloading ${TARGET_NAME} from GitHub Releases..."
    DOWNLOAD_URL="https://github.com/${REPO}/releases/latest/download/${TARGET_NAME}"
    curl -fsSL "${DOWNLOAD_URL}" -o "${DEST}" || {
        echo "❌ Download failed. Please build locally with: make release"
        exit 1
    }
fi

chmod +x "${DEST}"

# Create convenient aliases
ln -sf "${DEST}" "${INSTALL_DIR}/ag-cleaner"
ln -sf "${DEST}" "${INSTALL_DIR}/agc"

# Ask whether to enable Smart Proxy (DNS / direct users can choose 'n')
if [ -z "${SMART_PROXY_CHOICE}" ] && [ -n "${AGC_SMART_PROXY:-}" ]; then
    case "$(printf '%s' "${AGC_SMART_PROXY}" | tr '[:upper:]' '[:lower:]')" in
        0|false|no|off) SMART_PROXY_CHOICE="off" ;;
        1|true|yes|on)  SMART_PROXY_CHOICE="on" ;;
    esac
fi

if [ -z "${SMART_PROXY_CHOICE}" ] && [ -z "${CI:-}" ]; then
    if [ -t 0 ]; then
        echo ""
        echo "Smart Proxy Setup:"
        echo "  Enable Smart Proxy if you route Antigravity through a local proxy app (e.g. v2ray, Clash)."
        echo "  Choose 'n' if you use DNS or connect directly without a local proxy."
        read -r -p "Enable Smart Proxy? [Y/n]: " REPLY || REPLY=""
        case "$(printf '%s' "${REPLY}" | tr '[:upper:]' '[:lower:]')" in
            n|no) SMART_PROXY_CHOICE="off" ;;
            *)    SMART_PROXY_CHOICE="on" ;;
        esac
    elif [ -r /dev/tty ]; then
        echo ""
        echo "Smart Proxy Setup:"
        echo "  Enable Smart Proxy if you route Antigravity through a local proxy app (e.g. v2ray, Clash)."
        echo "  Choose 'n' if you use DNS or connect directly without a local proxy."
        read -r -p "Enable Smart Proxy? [Y/n]: " REPLY </dev/tty || REPLY=""
        case "$(printf '%s' "${REPLY}" | tr '[:upper:]' '[:lower:]')" in
            n|no) SMART_PROXY_CHOICE="off" ;;
            *)    SMART_PROXY_CHOICE="on" ;;
        esac
    fi
fi

if [ -z "${SMART_PROXY_CHOICE}" ]; then
    SMART_PROXY_CHOICE="on"
fi

"${DEST}" smart-proxy "${SMART_PROXY_CHOICE}" >/dev/null 2>&1 || true
if [ "${SMART_PROXY_CHOICE}" = "off" ]; then
    echo "ℹ️  Smart Proxy: DISABLED (Direct / DNS mode — --no-proxy-server + NO_PROXY=*)"
else
    echo "ℹ️  Smart Proxy: ENABLED (you can disable it anytime from GUI or: agc smart-proxy off)"
fi

echo "===================================================="
echo "✅ Installed successfully to: ${DEST}"
echo ""
echo "To run Antigravity Cleaner, type in your terminal:"
echo "    antigravity-cleaner"
echo "    (or short alias: ag-cleaner / agc)"
echo ""
echo "To run health & diagnostics:"
echo "    ag-cleaner doctor"
echo "===================================================="

# Check if ~/.local/bin is in PATH
if [[ ":$PATH:" != *":${INSTALL_DIR}:"* ]]; then
    echo "⚠️  Note: ${INSTALL_DIR} is not in your current PATH."
    echo "   Add it by running: export PATH=\"\$HOME/.local/bin:\$PATH\""
fi

echo ""
echo -e "\033[1;33m⭐ If Antigravity Cleaner helped you, please give it a star on GitHub:\033[0m"
echo -e "\033[1;36m   https://github.com/dalroot/antigravity-cleaner\033[0m"
echo ""
