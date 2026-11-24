#!/bin/sh
# Compile-check build: mainline U-Boot + PCIe/NVMe patch + internal-panel video driver, MNT Reform 2 (i.MX8MQ).
# Runs inside the container mnt-reform-tools:2. Start it from the host with:
#   docker run --rm -v ~/src/tmp/mnt-reform/uboot-reform2:/w:ro \
#     -v ~/src/tmp/mnt-reform/uboot-display/u-boot-display:/u:ro \
#     -v ~/src/tmp/mnt-reform/uboot-display:/o mnt-reform-tools:2 sh /o/build-display-v2.sh
#   /w = inputs, read-only: tfa-build (bl31.bin), fw/firmware-imx-8.18 (NXP DDR and HDMI firmware)
#   /u = U-Boot source, read-only
#   /o = output. Result: /o/build-v2/flash.bin. Nothing is written to any device.
set -eu
export CROSS_COMPILE=aarch64-linux-gnu-
FW=/w/fw/firmware-imx-8.18/firmware

mkdir -p /o/build-v2
cp /w/tfa-build/imx8mq/release/bl31.bin /o/build-v2/
cp $FW/ddr/synopsys/lpddr4_pmu_train_*_202006.bin /o/build-v2/
cp $FW/hdmi/cadence/signed_hdmi_imx8m.bin /o/build-v2/

make -s -C /u O=/o/build-v2 imx8mq_reform2_defconfig
(cd /o/build-v2 && /u/scripts/kconfig/merge_config.sh -m -O /o/build-v2 .config /o/display-v2.config > /o/merge-display-v2.log)
make -s -C /u O=/o/build-v2 olddefconfig
make -s -C /u O=/o/build-v2 -j"$(nproc)"
ls -la /o/build-v2/flash.bin
sha256sum /o/build-v2/flash.bin
