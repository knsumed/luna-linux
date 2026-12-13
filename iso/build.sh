#!/bin/bash
# Construit l'ISO Luna à partir de l'ISO Artix officielle (base, OpenRC) :
# on ajoute l'installeur, son lancement automatique et l'habillage Luna.
# À lancer en root. Outils : xorriso, squashfs-tools, go, curl.
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
SRC=$(dirname "$HERE")
WORK=${WORK:-$HERE/work}
OUT=${OUT:-$HERE/out}
MIRROR=${MIRROR:-https://mirrors.dotsrc.org/artix-linux/iso}
BASE=${BASE:-artix-base-openrc-20261102-x86_64.iso}
LABEL=LUNA_$(date +%Y%m)
NAME=luna-$(date +%Y%m%d)-x86_64.iso

[ "$(id -u)" = 0 ] || { echo "build.sh: run as root" >&2; exit 1; }
for t in xorriso unsquashfs mksquashfs go curl sha256sum; do
  command -v "$t" >/dev/null || { echo "build.sh: missing tool: $t" >&2; exit 1; }
done
mkdir -p "$WORK" "$OUT"

echo "== 1/6 Artix base ISO"
if [ ! -f "$WORK/$BASE" ]; then
  curl -fL -o "$WORK/$BASE.part" "$MIRROR/$BASE"
  mv "$WORK/$BASE.part" "$WORK/$BASE"
fi
curl -fsSL -o "$WORK/sha256sums" "$MIRROR/sha256sums"
(cd "$WORK" && grep " $BASE\$" sha256sums | sha256sum -c -)

echo "== 2/6 Unpack"
rm -rf "$WORK/iso" "$WORK/rootfs"
xorriso -osirrox on -indev "$WORK/$BASE" -extract / "$WORK/iso" >/dev/null 2>&1
chmod -R u+w "$WORK/iso"
unsquashfs -q -n -d "$WORK/rootfs" "$WORK/iso/LiveOS/rootfs.img"
dd if="$WORK/$BASE" of="$WORK/mbr.img" bs=1 count=432 status=none

echo "== 3/6 Build the installer"
(cd "$SRC" && CGO_ENABLED=0 go build -ldflags "-s -w" -o "$WORK/luna-install" .)

echo "== 4/6 Live system"
R=$WORK/rootfs
install -D -m 755 "$WORK/luna-install" "$R/usr/local/bin/luna-install"
cp -a "$HERE/overlay/." "$R/"
chmod 700 "$R/root"
install -D -m 644 "$SRC/branding/logo.txt" "$R/usr/share/luna/logo.txt"
install -D -m 644 "$SRC/branding/fastfetch/config.jsonc" "$R/etc/fastfetch/config.jsonc"
sed -i 's/^NAME=.*/NAME="Luna Linux"/; s/^PRETTY_NAME=.*/PRETTY_NAME="Luna Linux"/' "$R/usr/lib/os-release"

echo "== 5/6 Boot menu"
I=$WORK/iso
install -D -m 644 "$SRC/branding/grub/theme.txt" "$I/boot/grub/themes/luna/theme.txt"
install -D -m 644 "$SRC/branding/backgrounds/grub.png" "$I/boot/grub/themes/luna/background.png"
sed "s/@LABEL@/$LABEL/g" "$HERE/grub.cfg" > "$I/boot/grub/grub.cfg"
rm -rf "$I/boot/grub/themes/artix"

echo "== 6/6 Pack"
rm -f "$I/LiveOS/rootfs.img"
mksquashfs "$R" "$I/LiveOS/rootfs.img" -comp zstd -Xcompression-level 19 -b 1M -noappend -quiet -no-progress
(cd "$I/LiveOS" && md5sum rootfs.img > rootfs.img.md5)
rm -f "$OUT/$NAME"
xorriso -as mkisofs -V "$LABEL" -iso-level 3 -rock -joliet \
  --grub2-mbr "$WORK/mbr.img" -partition_cyl_align off -partition_offset 16 --mbr-force-bootable \
  -append_partition 2 0xef "$I/boot/efi.img" -iso_mbr_part_type 0x00 \
  -c /boot.catalog -b /boot/grub/i386-pc/eltorito.img -no-emul-boot -boot-load-size 4 -boot-info-table --grub2-boot-info \
  -eltorito-alt-boot -e --interval:appended_partition_2:all:: -no-emul-boot \
  -o "$OUT/$NAME" "$I" 2>&1 | tail -3
(cd "$OUT" && sha256sum "$NAME" > "$NAME.sha256")
ls -lh "$OUT/$NAME"
