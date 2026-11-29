#!/bin/sh
# shortcut: runs every boot and will re-apply disks, persist Ignition state on the host before this holds real data
set -eu

log() {
	printf '%s\n' "$*"
	printf 'ignition: %s\n' "$*" > /dev/kmsg 2>/dev/null || true
}

platform=gcp
if [ -n "${IGNITION_CONFIG_FILE:-}" ]; then
	platform=file
fi

log "$(ignition --version) platform=${platform}"
log "block devices before:"
lsblk -o NAME,TYPE,SIZE,TRAN,MODEL
ignition --platform="${platform}" --stage=fetch --log-to-stdout
ignition --platform="${platform}" --stage=disks --log-to-stdout
log "block devices after:"
lsblk -o NAME,TYPE,SIZE,PARTLABEL,FSTYPE,LABEL
if ! lsblk -n -o PARTLABEL | grep -qx lk-data; then
	log "partition lk-data missing"
	exit 1
fi
log "partition lk-data present"
