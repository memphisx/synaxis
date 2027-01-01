FROM ubuntu:24.04 AS guest
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update -qq && apt-get install -y --no-install-recommends systemd dbus-user-session ca-certificates >/dev/null
FROM guest AS runner
RUN apt-get install -y --no-install-recommends qemu-system-arm linux-image-virtual initramfs-tools e2fsprogs
