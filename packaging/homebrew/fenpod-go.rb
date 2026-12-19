# frozen_string_literal: true

# Homebrew formula for the fenpod host CLI.
#
# Homebrew only installs formulae from a tap, so put it in a local one first
# (from the root of a fenpod checkout):
#
#   brew tap-new "$USER/local"
#   cp packaging/homebrew/fenpod-go.rb "$(brew --repository "$USER/local")/Formula/"
#   brew install --HEAD "$USER/local/fenpod-go"
#
# Builds the Community binary and installs, next to it, the files it needs to set
# up a Windows guest (templates, scripts, catalog, the Windows guest agent). The
# binary finds them at <prefix>/share/fenpod/runtime.
#
# What fenpod downloads and builds later (Windows ISOs, the prepared install
# image, driver and package caches) is kept in #{var}/fenpod, outside the versioned
# Cellar folder, so `brew upgrade` does not download it again.
#
# Pulls qemu, xorriso and p7zip; a Windows ISO is not installed by this formula.
class FenpodGo < Formula
  desc "Disposable Windows VMs on macOS and Linux (QEMU), driven from the command-line"
  homepage "https://fenpod.com"
  license "Apache-2.0"

  head "https://github.com/fenpod/fenpod.git",
       branch:  "main",
       shallow: false

  depends_on "go" => :build
  # VM host tools (same set as `fenpod setup-host --install`).
  depends_on "p7zip"
  depends_on "qemu"
  depends_on "xorriso"

  # Folders inside the runtime that hold downloads and caches, and where each is kept.
  DATA_DIRS = {
    "packages/windows-vm/iso-drop" => "iso-drop",
    "packages/windows-vm/cache"    => "windows-vm-cache",
    ".cache"                       => "host-cache",
  }.freeze

  def install
    ENV["CGO_ENABLED"] = "0"
    ENV["GOWORK"] = "off"

    cd "packages/fenpod" do
      system "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", bin/"fenpod", "./cmd/fenpod"
    end

    # The guest agent runs inside the Windows VM, for both guest architectures.
    agent_dist = buildpath/"packages/fenpod-agent/dist"
    agent_dist.mkpath
    cd "packages/fenpod-agent" do
      %w[amd64 arm64].each do |arch|
        with_env(GOOS: "windows", GOARCH: arch) do
          system "go", "build", "-trimpath", "-ldflags", "-s -w",
                 "-o", agent_dist/"fenpod-agent-windows-#{arch}.exe", "./cmd/fenpod-agent"
        end
      end
    end

    runtime = share/"fenpod/runtime"
    %w[packages/windows-vm packages/fenpod/share examples projects].each do |rel|
      (runtime/rel).dirname.mkpath
      cp_r buildpath/rel, runtime/rel
    end
    (runtime/"packages/fenpod-agent/dist").install Dir[agent_dist/"*.exe"]
    runtime.install "LICENSE", "NOTICE"

    DATA_DIRS.each do |rel, name|
      target = var/"fenpod"/name
      target.mkpath
      rm_r runtime/rel if (runtime/rel).exist?
      (runtime/rel).dirname.mkpath
      ln_s target, runtime/rel
    end
  end

  # The links above must lead somewhere: fenpod creates files below them.
  # Current Homebrew wants the declarative form; older ones only know the method.
  if respond_to?(:post_install_steps)
    post_install_steps do
      DATA_DIRS.each_value { |name| mkdir_p "fenpod/#{name}", base: :var }
    end
  else
    def post_install
      DATA_DIRS.each_value { |name| (var/"fenpod"/name).mkpath }
    end
  end

  def caveats
    <<~EOS
      Installed: fenpod, its guest files, and qemu, xorriso and p7zip.

      Check the host:
        fenpod setup-host
        fenpod doctor

      Downloads and caches (Windows ISOs, the prepared install image) are kept in
        #{var}/fenpod
      and survive `brew upgrade`. VMs and saved installs live in ~/.fenpod (empty the
      folder above rather than deleting it).
    EOS
  end

  test do
    assert_match "fenpod", shell_output("#{bin}/fenpod version")
    # The binary must find its guest files without a checkout or any setting.
    runtime = (share/"fenpod/runtime").realpath.to_s
    assert_match runtime, shell_output("#{bin}/fenpod image list")
  end
end
