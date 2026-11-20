#!/bin/sh
# One read-only serial stream, shared between the Zellij pane and evidence log.
set -eu
vm=$1
log=$2
next=0
for _ in $(seq 1 120); do
    json=$(/tmp/lk-bin/gcloud compute instances get-serial-port-output "$vm" --project linuxkit-515111 --zone australia-southeast1-b --start="$next" --format=json)
    next=$(printf '%s' "$json" | jq -r .next)
    printf '%s' "$json" | jq -rj '.contents // ""' | tee -a "$log"
    if grep -q 'GOSS TEST PASSED:\|GOSS TEST FAILED:' "$log"; then exit 0; fi
    sleep 3
done
exit 1
