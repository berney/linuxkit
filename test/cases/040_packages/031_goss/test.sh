#!/bin/sh
# The integration scenario runs in the real guest, not a host mock.
set -eu
cd "$(dirname "$0")"
: "${LINUXKIT:=linuxkit}"
: "${TIMEOUT:=180}"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
for scenario in preready normal; do
    config=test.yml
    marker='GOSS TEST PASSED:'
    [ "$scenario" = normal ] || { config=preready.yml; marker='GOSS PREREADY PASSED:'; }
    "$LINUXKIT" build --no-sbom --format kernel+initrd --dir "$out" --name goss ../../../../examples/goss.yml "$config"
    timeout "$TIMEOUT" "$LINUXKIT" run qemu --kernel --accel kvm --mem 1024 --cpus 2 "$out/goss" > "$out/serial.log" 2>&1 || { cat "$out/serial.log"; exit 1; }
    cat "$out/serial.log"
    grep -q "$marker" "$out/serial.log"
    if grep -Eq 'GOSS (TEST|PREREADY) FAILED:' "$out/serial.log"; then exit 1; fi
done
