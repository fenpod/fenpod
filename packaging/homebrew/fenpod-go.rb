# frozen_string_literal: true

# Homebrew formula for the Go fenpod host CLI (Phase 6).
#
#   brew install --HEAD ./packaging/homebrew/fenpod-go.rb
#
# Builds the same Community binary as ./scripts/release-edition.sh community.
# Pro builds are distributed privately (packaging/install-pro.sh).
# Pulls qemu, xorriso and p7zip; a Windows ISO is not installed by this formula.
class FenpodGo < Formula
  desc "Go host CLI for disposable Windows VMs on macOS/Linux (QEMU)"
  homepage "https://github.com/fenpod/fenpod"
  version "0.1.0"
  license "Apache-2.0"

  head "https://github.com/fenpod/fenpod.git",
       branch:  "main",
       shallow: false

  depends_on "go" => :build
  # VM host tools (same set as fenpod setup-host --install on Darwin).
  depends_on "qemu"
  depends_on "xorriso"
  depends_on "p7zip"

  def install
    cd "packages/fenpod" do
      system "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", "fenpod", "./cmd/fenpod"
    end
    bin.install "packages/fenpod/fenpod"
  end

  def caveats
    <<~EOS
      Installed: fenpod plus Homebrew deps qemu, xorriso, and p7zip.

      Verify the host stack:
        fenpod setup-host

      From a git clone you can also use:
        ./install.sh
    EOS
  end

  test do
    system bin/"fenpod", "version", "--format", "json"
  end
end
