# Fork-only trial. It adds the kernel arguments of the MNT Reform 2 (i.MX8MQ)
# to a published arm64 image. The image writes generic arguments, and this
# board needs its serial console, a larger CMA and two PCIe settings.
# Remove this directory before the change goes upstream.
#
# It also adds the steps that run after an install on the Reform: copy the
# device tree to the new EFI partition and write U-Boot (with PCIe and NVMe
# support, sha256 in flash.bin.sha256) to the eMMC boot area.
#
# It also puts the display and GPU drivers (imx-dcss, etnaviv) in the initramfs
# so the splash and the early boot messages show on the built-in screen, and
# a splash that waits for /dev/fb0 instead of falling back to text.
ARG FROM_IMAGE=scratch
ARG HADRON_VERSION=v0.6.6
ARG IMAGE_LABEL=

# The boot splash from splash/ (the workflow copies it to splash-src), built
# with the toolchain the image itself uses. The MNT Reform 2 has no /dev/fb0
# until the display driver loads, so the splash must wait for it.
FROM ghcr.io/kairos-io/hadron-toolchain:${HADRON_VERSION} AS splash-build
COPY splash-src/ /build/splash/
RUN cd /build/splash && make clean && make && make test

FROM ${FROM_IMAGE}
RUN grep -q '^    set baseExtraArgs=""$' /etc/cos/bootargs.cfg && \
    sed -i 's|^    set baseExtraArgs=""$|    set baseExtraArgs="console=ttymxc0,115200 console=tty1 cma=512M pci=nomsi pcie_aspm=off video=efifb:off"|' /etc/cos/bootargs.cfg && \
    grep -n 'baseExtraArgs=' /etc/cos/bootargs.cfg

COPY flash.bin /usr/share/isotope/reform/flash.bin
COPY flash.bin.sha256 /usr/share/isotope/reform/flash.bin.sha256
COPY reform-post-install /usr/libexec/isotope/reform-post-install
COPY 91_reform_post_install.yaml /system/oem/91_reform_post_install.yaml
RUN chmod 0755 /usr/libexec/isotope/reform-post-install && \
    cd /usr/share/isotope/reform && echo "$(cat flash.bin.sha256)  flash.bin" | sha256sum -c -

COPY --from=splash-build /build/splash/isotope-splash /usr/bin/kairos-splash
# The GRUB theme (theme.txt, background.tga) as the workflow copies it to theme-src.
COPY theme-src/ /etc/kairos/branding/isotope-theme/
COPY 53-reform-display.conf /etc/dracut.conf.d/53-reform-display.conf
# The base image was built without a release version, so its splash says
# 0.0.0. Write this image's label before the initramfs copies it.
ARG IMAGE_LABEL
RUN test -z "${IMAGE_LABEL}" || printf '%s\n' "${IMAGE_LABEL}" > /etc/kairos/branding/splash/version
# The same command kairos-init runs, with the one extra conf file above.
RUN kver=$(ls /usr/lib/modules | head -n 1) && \
    dracut -f /boot/initrd "${kver}" && \
    lsinitrd /boot/initrd | grep -E 'imx-dcss|etnaviv' && \
    ls -l /boot/initrd
