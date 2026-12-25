# Rendered by .github/workflows/release.yml on every vX.Y.Z tag, then pushed to
# AgiMaulana/homebrew-discoursa as Casks/discoursa.rb. Edit this file, not the tap.
cask "discoursa" do
  version "__VERSION__"
  sha256 "__SHA256__"

  url "https://github.com/AgiMaulana/discoursa/releases/download/v#{version}/Discoursa-v#{version}-macos-universal.zip"
  name "Discoursa"
  desc "Local-first social media marketing intelligence desktop app"
  homepage "https://github.com/AgiMaulana/discoursa"

  livecheck do
    url :url
    strategy :github_latest
  end

  app "Discoursa.app"

  # Discoursa is ad-hoc signed and not notarized, and Homebrew quarantines
  # every cask download it fetches, so macOS would refuse to launch the installed copy.
  # Clear the attribute on the copy we just installed; this runs once per install and
  # per upgrade. The cask sandbox already permits writes under the app directory.
  #
  # `brew audit` rejects this stanza in homebrew/cask. In a private tap it is the
  # difference between an app that opens and one that does not.
  postflight_steps do
    run "/usr/bin/xattr", args: ["-dr", "com.apple.quarantine", "{{appdir}}/Discoursa.app"]
  end

  uninstall quit: "com.wails.discoursa"

  zap trash: [
    "~/Library/Application Support/ig-scraper",
    "~/Library/Caches/com.wails.discoursa",
    "~/Library/Preferences/com.wails.discoursa.plist",
    "~/Library/Saved Application State/com.wails.discoursa.savedState",
    "~/Library/WebKit/com.wails.discoursa",
  ]
end
