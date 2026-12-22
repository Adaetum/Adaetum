# Builds the display program for either processor from either one, on the system it runs on, so
# it asks only for the libraries Rocky 10 has. tasks/scripts/build-screen.sh runs this; the
# result is one file. `--target test` runs the tests instead.
FROM --platform=$BUILDPLATFORM rockylinux/rockylinux:10@sha256:d24beedc58f79b9e0e9289fedaa4fcbcbe692b1438883a86f177fd7c51053ca8 AS source
ARG TARGETARCH
RUN dnf -y -q --setopt=install_weak_deps=False install cargo rustfmt clippy clang lld gcc pkgconf-pkg-config libinput tar gzip dnf-plugins-core \
 && dnf clean all
# The target's own libraries, and Rust's for it, in /target. Compiling with them is minutes;
# running the compiler under emulation would be more than an hour. The packages are unpacked,
# not installed: some refuse to install for another processor, and none has to run.
RUN case "$TARGETARCH" in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; *) echo "unsupported processor: $TARGETARCH" >&2; exit 1 ;; esac \
 && triple="$arch-unknown-linux-gnu" \
 && mkdir -p /packages /target/usr/lib /target/usr/lib64 && ln -s usr/lib /target/lib && ln -s usr/lib64 /target/lib64 \
 && dnf -y -q download --destdir=/packages --forcearch="$arch" --enablerepo=crb \
      gcc glibc glibc-devel libgcc libinput libinput-devel systemd-libs systemd-devel \
      "rust-std-static-$(rpm -q --qf '%{version}-%{release}' rust)" \
 && for package in /packages/*.rpm; do rpm2archive - <"$package" | tar -xz -C /target --keep-directory-symlink || exit 1; done \
 && rm -r /packages \
 && { [ -e "/usr/lib/rustlib/$triple" ] || ln -s "/target/usr/lib/rustlib/$triple" /usr/lib/rustlib/; } \
 && mkdir -p /root/.cargo && printf '%s\n' \
      '[build]' "target = \"$triple\"" \
      "[target.$triple]" 'linker = "clang"' \
      "rustflags = [\"-Clink-arg=--target=$triple\", \"-Clink-arg=--sysroot=/target\", \"-Clink-arg=-fuse-ld=lld\"]" \
      '[env]' 'TARGET_CC = "clang"' "TARGET_CFLAGS = \"--target=$triple --sysroot=/target\"" 'PKG_CONFIG_ALLOW_CROSS = "1"' \
      'PKG_CONFIG_SYSROOT_DIR = "/target"' 'PKG_CONFIG_LIBDIR = "/target/usr/lib64/pkgconfig:/target/usr/share/pkgconfig"' \
      >/root/.cargo/config.toml
WORKDIR /src
COPY Cargo.toml Cargo.lock rustfmt.toml ./
COPY src ./src
COPY art/temple.webp ./art/

FROM source AS test
RUN cargo fmt --check && cargo clippy --locked --all-targets -- -D warnings && cargo test --locked

FROM source AS build
RUN cargo build --locked --release && cp target/*/release/adaetum-screen /adaetum-screen

FROM scratch
COPY --from=build /adaetum-screen /
