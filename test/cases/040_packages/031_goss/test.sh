#!/bin/sh
# The integration scenario runs in the real guest, not a host mock.
set -eu
cd "$(dirname "$0")"
: "${LINUXKIT:=linuxkit}"
: "${TIMEOUT:=180}"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
"$LINUXKIT" build --no-sbom --format kernel+initrd --dir "$out" --name goss ../../../../examples/goss.yml test.yml
timeout "$TIMEOUT" "$LINUXKIT" run qemu --kernel --accel kvm --mem 1024 --cpus 2 "$out/goss" > "$out/serial.log" 2>&1 || { cat "$out/serial.log"; exit 1; }
cat "$out/serial.log"
grep -q 'GOSS TEST PASSED:' "$out/serial.log"
! grep -q 'GOSS TEST FAILED:' "$out/serial.log"
