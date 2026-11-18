#!/build-step/busybox sh
/build-step/busybox cat >/dev/null
echo "refusing: etc/init.d/x" >&2
exit 1
