#!/build-step/busybox sh
# stdin: the image assembled so far; stdout: a tar of files to add
set -e
b=/build-step/busybox
$b tar -t >/build-step/list
$b grep -qx containers/onboot/000-dummy/config.json /build-step/list || { echo "missing containers/onboot/000-dummy/config.json" >&2; exit 1; }
$b mkdir -p /build-step/out/etc
printf ok >/build-step/out/etc/build-step-ran
$b tar -C /build-step/out -c etc/build-step-ran
