# Linux amd64 image with Wine: ISx (64-bit) + tardocValidator setup.exe (32-bit PE).
# Build with: docker build --platform linux/amd64 -t … (required on Apple Silicon).
FROM ubuntu:22.04
ENV DEBIAN_FRONTEND=noninteractive
# `wine` sets up /usr/bin/wine (avoids broken standalone wine64 --version check).
# `wine32` is required for 32-bit PE (this installer); not always pulled by `wine` alone.
RUN dpkg --add-architecture i386 \
  && apt-get update \
  && apt-get install -y --no-install-recommends \
     wine \
     wine32 \
     ca-certificates \
     xvfb \
  && rm -rf /var/lib/apt/lists/* \
  && wine --version

# tardocValidatorServer100.exe needs VC++ / MFC DLLs (e.g. mfc140.dll). Running
# Microsoft's vc_redist installer under Wine 6 often crashes; copy DLLs from a
# Windows SysWOW64 into bin/wine-syswow64-extras/ — merged into the prefix at
# runtime (formerly by the removed Python docker_installshield helper; see packages/windows-vm/README.md).

WORKDIR /work
ENV WINEDEBUG=-all
