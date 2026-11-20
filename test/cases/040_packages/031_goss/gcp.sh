#!/bin/sh
# Explicitly invoked live test; creates only uniquely named disposable resources.
set -eu
src=$(CDPATH='' cd -- "$(dirname "$0")" && pwd)
: "${LINUXKIT:=linuxkit}"
: "${GCLOUD:=/tmp/lk-bin/gcloud}"
: "${GOSS_EVIDENCE:=/tmp/lk-goss}"
mkdir -p "$GOSS_EVIDENCE"
out=$(CDPATH='' cd -- "$GOSS_EVIDENCE" && pwd)
name=lk-goss-$(date -u +%Y%m%d%H%M%S)-$(od -An -N3 -tx1 /dev/urandom | tr -d ' \n')
echo "$name" > "$out/cloud-resource-name"
project=linuxkit-515111
zone=australia-southeast1-b
bucket=gs://$name
# shellcheck disable=SC2329 # Called by the EXIT trap.
cleanup() {
    status=$?
    trap - EXIT
    trap '' HUP INT TERM
    set +e
    "$GCLOUD" compute instances delete "$name" --project "$project" --zone "$zone" --quiet
    "$GCLOUD" compute images delete "$name" --project "$project" --quiet
    "$GCLOUD" storage rm --recursive "$bucket"
    set -e
    # Empty exact-name queries verify that no created VM, boot disk, image or bucket remains.
    for kind in instances disks images; do
        remaining=$("$GCLOUD" compute "$kind" list --project "$project" --filter="name=$name" --format='value(name)')
        [ -z "$remaining" ] || { echo "CLEANUP FAILED: $kind $remaining"; exit 1; }
    done
    remaining=$("$GCLOUD" storage buckets list --project "$project" --filter="name=$name" --format='value(name)')
    [ -z "$remaining" ] || { echo "CLEANUP FAILED: bucket $remaining"; exit 1; }
    echo "GOSS GCP CLEANUP VERIFIED: $name (VM, boot disk, image, bucket)"
    exit "$status"
}
cd "$src"
"$GCLOUD" auth list --filter=status:ACTIVE --format='value(account)' | grep -q .
cat > "$out/gcp-identity.yml" <<EOF
files:
  - path: etc/goss-test-vars.yaml
    contents: 'hostname: $name'
EOF
"$LINUXKIT" build --no-sbom --format gcp --dir "$out" --name goss "$src/../../../../examples/goss.yml" "$src/test.yml" "$src/gcp.yml" "$out/gcp-identity.yml"
cd "$out"
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
"$GCLOUD" storage buckets create "$bucket" --project "$project" --location australia-southeast1 --uniform-bucket-level-access
"$GCLOUD" storage cp goss.img.tar.gz "$bucket/goss.img.tar.gz"
"$GCLOUD" compute images create "$name" --project "$project" --source-uri "$bucket/goss.img.tar.gz"
"$GCLOUD" compute instances create "$name" --project "$project" --zone "$zone" --machine-type e2-small --image "$name" --boot-disk-size 10GB --boot-disk-auto-delete --no-address --no-service-account --no-scopes --metadata serial-port-logging-enable=true --labels purpose=goss-test
: > "$out/gcp-serial.log"
zellij --session new action new-pane --name "Goss GCP serial: $name" --no-focus -- sh "$src/serial.sh" "$name" "$out/gcp-serial.log"
for _ in $(seq 1 180); do
    if grep -q 'GOSS TEST FAILED:' "$out/gcp-serial.log"; then cat "$out/gcp-serial.log"; exit 1; fi
    if grep -q 'GOSS TEST PASSED:' "$out/gcp-serial.log"; then cat "$out/gcp-serial.log"; exit 0; fi
    sleep 3
done
cat "$out/gcp-serial.log"
echo 'GOSS GCP FAILED: serial timeout'
exit 1
