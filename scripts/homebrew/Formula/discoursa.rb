# Rendered by .github/workflows/release.yml on every vX.Y.Z tag, then pushed to
# AgiMaulana/homebrew-discoursa as Formula/discoursa.rb. Edit this file, not the tap.
class Discoursa < Formula
  desc "Local-first social media intelligence & comments scraper CLI (Discoursa)"
  homepage "https://github.com/AgiMaulana/discoursa"
  version "__VERSION__"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/AgiMaulana/discoursa/releases/download/v#{version}/discoursa_#{version}_darwin_arm64.tar.gz"
      sha256 "__SHA256_DARWIN_ARM64__"
    else
      url "https://github.com/AgiMaulana/discoursa/releases/download/v#{version}/discoursa_#{version}_darwin_amd64.tar.gz"
      sha256 "__SHA256_DARWIN_AMD64__"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/AgiMaulana/discoursa/releases/download/v#{version}/discoursa_#{version}_linux_arm64.tar.gz"
      sha256 "__SHA256_LINUX_ARM64__"
    else
      url "https://github.com/AgiMaulana/discoursa/releases/download/v#{version}/discoursa_#{version}_linux_amd64.tar.gz"
      sha256 "__SHA256_LINUX_AMD64__"
    end
  end

  def install
    bin.install "discoursa"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/discoursa version")
  end
end
