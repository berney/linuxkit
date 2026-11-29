#!/bin/sh
# An earlier oneshot creates this flag when the machine's storage already
# exists; Ignition's disks stage would otherwise wipe it on every boot.
provisioned=/run/ignition/provisioned
set -eu

log() {
	printf '%s\n' "$*"
	{ printf 'ignition: %s\n' "$*" > /dev/kmsg; } 2>/dev/null || true
}

if [ -e "$provisioned" ]; then
	log "$provisioned exists, already provisioned; skipping"
	exit 0
fi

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
