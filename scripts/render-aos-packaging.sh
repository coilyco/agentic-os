#!/bin/sh
# Render Homebrew and Scoop metadata from the version-stamped native AOS binaries.
set -eu

repo_root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
dist=${AOS_RELEASE_DIST:-"$repo_root/dist"}
version=${AOS_RELEASE_VERSION:-$(
    git -C "$repo_root" describe --tags --exact-match --match 'aos-v*'
)}
bare=${version#aos-v}
# GitHub, because Forgejo is tailnet-only and a brew or scoop install runs anywhere.
base="https://github.com/coilyco/agentic-os/releases/download/${version}"

if ! printf '%s\n' "$version" | grep -Eq '^aos-v[0-9]+\.[0-9]+\.[0-9]+$'; then
    echo "aos release version must match aos-vMAJOR.MINOR.PATCH: $version" >&2
    exit 1
fi

sha() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum < "$1" | cut -d' ' -f1
    else
        shasum -a 256 < "$1" | cut -d' ' -f1
    fi
}

darwin_arm64=$(sha "$dist/aos-darwin-arm64")
linux_amd64=$(sha "$dist/aos-linux-amd64")
linux_arm64=$(sha "$dist/aos-linux-arm64")
windows_amd64=$(sha "$dist/aos-windows-amd64.exe")
aoscompose_darwin_arm64=$(sha "$dist/aoscompose-darwin-arm64")
aoscompose_linux_amd64=$(sha "$dist/aoscompose-linux-amd64")
aoscompose_linux_arm64=$(sha "$dist/aoscompose-linux-arm64")
aoscompose_windows_amd64=$(sha "$dist/aoscompose-windows-amd64.exe")
aosguard_darwin_arm64=$(sha "$dist/aosguard-darwin-arm64")
aosguard_linux_amd64=$(sha "$dist/aosguard-linux-amd64")
aosguard_linux_arm64=$(sha "$dist/aosguard-linux-arm64")
aosguard_windows_amd64=$(sha "$dist/aosguard-windows-amd64.exe")
treehouse_darwin_arm64=$(sha "$dist/treehouse-darwin-arm64.app.tar.gz")
treehouse_linux_amd64=$(sha "$dist/treehouse-linux-amd64")
treehouse_linux_arm64=$(sha "$dist/treehouse-linux-arm64")

cat > "$dist/aos.rb" <<EOF
class Aos < Formula
  desc "Agent runtime composition root for Agentic OS"
  homepage "https://github.com/coilyco/agentic-os"
  version "${bare}"
  license "MIT"

  on_macos do
    depends_on arch: :arm64
    url "${base}/aos-darwin-arm64"
    sha256 "${darwin_arm64}"
    resource "aoscompose" do
      url "${base}/aoscompose-darwin-arm64"
      sha256 "${aoscompose_darwin_arm64}"
    end
    resource "aosguard" do
      url "${base}/aosguard-darwin-arm64"
      sha256 "${aosguard_darwin_arm64}"
    end
    resource "treehouse" do
      url "${base}/treehouse-darwin-arm64.app.tar.gz", using: :nounzip
      sha256 "${treehouse_darwin_arm64}"
    end
  end
  on_linux do
    on_intel do
      url "${base}/aos-linux-amd64"
      sha256 "${linux_amd64}"
      resource "aoscompose" do
        url "${base}/aoscompose-linux-amd64"
        sha256 "${aoscompose_linux_amd64}"
      end
      resource "aosguard" do
        url "${base}/aosguard-linux-amd64"
        sha256 "${aosguard_linux_amd64}"
      end
      resource "treehouse" do
        url "${base}/treehouse-linux-amd64"
        sha256 "${treehouse_linux_amd64}"
      end
    end
    on_arm do
      url "${base}/aos-linux-arm64"
      sha256 "${linux_arm64}"
      resource "aoscompose" do
        url "${base}/aoscompose-linux-arm64"
        sha256 "${aoscompose_linux_arm64}"
      end
      resource "aosguard" do
        url "${base}/aosguard-linux-arm64"
        sha256 "${aosguard_linux_arm64}"
      end
      resource "treehouse" do
        url "${base}/treehouse-linux-arm64"
        sha256 "${treehouse_linux_arm64}"
      end
    end
  end

  def install
    bin.install Dir["aos-*"].first => "aos"
    resource("aoscompose").stage { bin.install Dir["aoscompose-*"].first => "aoscompose" }
    bin.install_symlink bin/"aoscompose" => "aoscomposed"
    resource("aosguard").stage { bin.install Dir["aosguard-*"].first => "aosguard" }
    # macOS installs the signed bundle, whole (:nounzip) because a stage would
    # step into it, and links bin/treehouse to its executable. See docs/aos-cli.md.
    if OS.mac?
      resource("treehouse").stage do
        system "tar", "-xzf", Dir["*.tar.gz"].first, "-C", prefix
      end
      bin.install_symlink prefix/"Treehouse.app/Contents/MacOS/treehouse"
    else
      resource("treehouse").stage { bin.install Dir["treehouse-*"].first => "treehouse" }
    end
    # treectl is the command. treehouse and aterm are its aliases (COI-3338).
    bin.install_symlink bin/"treehouse" => "treectl"
    bin.install_symlink bin/"treehouse" => "aterm"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aos version")
    assert_match version.to_s, shell_output("#{bin}/aoscompose version")
    assert_match version.to_s, shell_output("#{bin}/aoscomposed version")
    assert_match version.to_s, shell_output("#{bin}/aosguard --version")
    assert_match version.to_s, shell_output("#{bin}/treectl --version")
    assert_match version.to_s, shell_output("#{bin}/treehouse --version")
    assert_match version.to_s, shell_output("#{bin}/aterm --version")
  end
end
EOF

cat > "$dist/aos.json" <<EOF
{
    "version": "${bare}",
    "description": "Agent runtime composition root for Agentic OS",
    "homepage": "https://github.com/coilyco/agentic-os",
    "license": "MIT",
    "architecture": {
        "64bit": {
            "url": "${base}/aos-windows-amd64.exe",
            "hash": "${windows_amd64}",
            "bin": [
                ["aos-windows-amd64.exe", "aos"],
                ["aoscompose-windows-amd64.exe", "aoscompose"],
                ["aoscompose-windows-amd64.exe", "aoscomposed"],
                ["aosguard-windows-amd64.exe", "aosguard"]
            ]
        }
    },
    "pre_install": [
        "Invoke-WebRequest -Uri '${base}/aoscompose-windows-amd64.exe' -OutFile \"\$dir/aoscompose-windows-amd64.exe\"; if ((Get-FileHash \"\$dir/aoscompose-windows-amd64.exe\" -Algorithm SHA256).Hash -ne '${aoscompose_windows_amd64}') { throw 'aoscompose checksum mismatch' }",
        "Invoke-WebRequest -Uri '${base}/aosguard-windows-amd64.exe' -OutFile \"\$dir/aosguard-windows-amd64.exe\"; if ((Get-FileHash \"\$dir/aosguard-windows-amd64.exe\" -Algorithm SHA256).Hash -ne '${aosguard_windows_amd64}') { throw 'aosguard checksum mismatch' }"
    ]
}
EOF

echo "$dist/aos.rb"
echo "$dist/aos.json"
