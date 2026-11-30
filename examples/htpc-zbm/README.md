# HTPC boot through ZFSBootMenu (spike)

This spike boots LinuxKit the way the HTPC will: UEFI firmware loads ZFSBootMenu from the EFI system partition, and ZFSBootMenu kexecs the LinuxKit kernel and initrd stored in an OS dataset on the pool.
It was tested in QEMU with OVMF and on a GCP `e2-small` with UEFI (bead `lk-ibq.14`).
Images use local `:dev` tags; this is not a supported example yet.

## Layout

The installer lays out one disk:

| Partition   | Size    | Contents                                     |
|-------------|---------|----------------------------------------------|
| 1 `EFI`     | 512 MiB | FAT32, ZFSBootMenu as `EFI/BOOT/BOOTX64.EFI` |
| 2 `lk-swap` | 2 GiB   | swap                                         |
| 3 `lk-zfs`  | rest    | pool `htpc`                                  |

Pool `htpc` holds `htpc/OS` (`copies=2`), the boot environments `htpc/OS/a` and `htpc/OS/b`, and `htpc/media` (mounted at `/media`).
Each boot environment has `mountpoint=legacy`, so the running OS never mounts it, and `org.zfsbootmenu:active=on`, so ZFSBootMenu lists it.
Its `/boot` holds `vmlinuz-<kver>` and `initramfs-<kver>.img`, and `org.zfsbootmenu:commandline` holds the LinuxKit command line.
The pool property `bootfs` selects the default boot environment.

ZFSBootMenu adds `root=zfs:<dataset>` and `spl.spl_hostid=<hostid>` to the command line.
LinuxKit ignores `root=`; the hostid lets the OS import the pool that ZFSBootMenu exported.

## Files

- `installer.yml` with `installer/`: a LinuxKit image that partitions `/dev/vda`, creates the pool and boot environments, and installs ZFSBootMenu.
  It reads its payload as a tar from the raw disk `/dev/vdb`.
- `htpc-zbm.yml`: the OS.
  `zpool-init` only imports the pool and mounts `/media`.
- `zbmtest/`: a test service for `htpc-zbm.yml`.
  On the first boot it sets `bootfs=htpc/OS/b` and reboots; on later boots it prints `zbmtest: DONE`.

## ZFSBootMenu

Download the v3.1.0 release EFI and check it against the release's signed checksums:

```sh
B=https://github.com/zbm-dev/zfsbootmenu/releases/download/v3.1.0
curl -fsSLO $B/zfsbootmenu-release-x86_64-v3.1.0-linux6.18.EFI
curl -fsSLO $B/sha256.sig
curl -fsSL https://raw.githubusercontent.com/zbm-dev/zfsbootmenu/v3.1.0/releng/keys/zfsbootmenu.pub -o zfsbootmenu.pub
signify -C -p zfsbootmenu.pub -x sha256.sig zfsbootmenu-release-x86_64-v3.1.0-linux6.18.EFI
```

The expected SHA-256 is `0a2a192de90be4935c21a810f9e5281f0cbf625a76b2d6e9125c39c13becfe83`.
Fetching the key next to the release proves little; pinning it is bead `lk-ibq.16`.

Set its command line for a serial console with `zbm-kcl` from the same release (needs bash and objcopy):

```sh
zbm-kcl -r quiet -r loglevel=0 -a loglevel=4 -a console=tty0 -a console=ttyS0,115200 -a zbm.timeout=3 \
  -o BOOTX64.EFI zfsbootmenu-release-x86_64-v3.1.0-linux6.18.EFI
```

## Run

Build the images (`zpool-init` comes from `../htpc-zfs-gcp/zpool-init`):

```sh
docker build -t linuxkit/zpool-init:dev ../htpc-zfs-gcp/zpool-init
docker build -t linuxkit/zbm-installer:dev installer
docker build -t linuxkit/zbmtest:dev zbmtest
linuxkit build --format kernel+initrd --name os htpc-zbm.yml
linuxkit build --format kernel+initrd --name inst installer.yml
```

Make the payload and install to an 8 GiB disk:

```sh
mkdir pl
cp BOOTX64.EFI pl/
cp os-kernel pl/vmlinuz
cp os-initrd.img pl/initramfs.img
cp os-cmdline pl/cmdline
echo 6.18.65-linuxkit-zfs > pl/kver
tar -C pl -cf payload.tar .
truncate -s 8G disk.raw
qemu-system-x86_64 -machine q35,accel=kvm -cpu host -m 2048 -nographic -no-reboot \
  -drive if=virtio,format=raw,file=disk.raw -drive if=virtio,format=raw,file=payload.tar,readonly=on \
  -kernel inst-kernel -initrd inst-initrd.img -append "$(cat inst-cmdline)"
```

Boot the disk with OVMF:

```sh
cp /usr/share/edk2/ovmf/OVMF_VARS.fd vars.fd
qemu-system-x86_64 -machine q35,accel=kvm -cpu host -m 2048 -nographic \
  -drive if=pflash,format=raw,readonly=on,file=/usr/share/edk2/ovmf/OVMF_CODE.fd \
  -drive if=pflash,format=raw,file=vars.fd -drive if=virtio,format=raw,file=disk.raw
```

For GCP, upload `disk.raw` as an image with the guest OS feature `UEFI_COMPATIBLE`:

```sh
tar -Sczf zbm-disk.tar.gz disk.raw
gcloud storage cp zbm-disk.tar.gz gs://BUCKET/
gcloud compute images create zbm-uefi --source-uri=gs://BUCKET/zbm-disk.tar.gz --guest-os-features=UEFI_COMPATIBLE
```

## Open points

- The installer is a separate QEMU stage.
  How it relates to Ignition on the HTPC is undecided.
- The pool layout, swap size and boot environment names are fixed in `installer/install.sh`.
- Automatic fallback after failed boots is bead `lk-ibq.6`.
