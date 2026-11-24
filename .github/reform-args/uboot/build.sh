#!/bin/sh
# Builds TF-A bl31 and mainline U-Boot flash.bin for the MNT Reform 2 (i.MX8MQ).
# Runs inside the container mnt-reform-tools:2.
#   /w = ~/src/tmp/mnt-reform/uboot-reform2
#   /u = ~/src/tmp/mnt-reform/_u-boot-mainline (read-only)
# Inputs already on disk: /w/dl/tf-a (TF-A v2.12.0), /w/fw/firmware-imx-8.18 (NXP DDR and HDMI firmware).
# Output: /w/build/flash.bin. Nothing is written to any device.
set -eu
export CROSS_COMPILE=aarch64-linux-gnu-
FW=/w/fw/firmware-imx-8.18/firmware

if [ ! -f /w/tfa-build/imx8mq/release/bl31.bin ]; then
  # BL31 must fit 64 KB of on-chip RAM (BL31_SIZE); GCC 14 overflows it by 4096 bytes. LOG_LEVEL=0 drops its log strings.
  make -s -C /w/dl/tf-a PLAT=imx8mq BUILD_BASE=/w/tfa-build LOG_LEVEL=0 ${TFA_EXTRA:-} -j"$(nproc)" bl31
fi

mkdir -p /w/build
cp /w/tfa-build/imx8mq/release/bl31.bin /w/build/
cp $FW/ddr/synopsys/lpddr4_pmu_train_*_202006.bin /w/build/
cp $FW/hdmi/cadence/signed_hdmi_imx8m.bin /w/build/

make -s -C /u O=/w/build "${DEFCONFIG:-imx8mq_reform2_defconfig}"
if [ -f /w/extra.config ]; then
  (cd /w/build && /u/scripts/kconfig/merge_config.sh -m -O /w/build .config /w/extra.config > /w/merge.log)
  make -s -C /u O=/w/build olddefconfig
fi
make -s -C /u O=/w/build -j"$(nproc)"
ls -la /w/build/flash.bin
sha256sum /w/build/flash.bin
