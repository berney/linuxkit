#!/bin/sh
# Native host longrun in a disposable guest; never install this in production.
exec >/dev/console 2>&1
set -eu
fail() {
    echo "GOSS TEST FAILED: $*"
    s6-svc -u /run/service/mdevd
    s6-linux-init-hpr -p
    exec sleep 2147483647
}
trap 's6-svc -u /run/service/mdevd' EXIT
waitfor() {
    i=0
    until "$@"; do
        i=$((i + 1))
        [ "$i" -lt 40 ] || return 1
        sleep 1
    done
}
health() {
    printf 'GET /healthz HTTP/1.0\r\nHost: localhost\r\n\r\n' |
        timeout -s KILL 3 nc 127.0.0.1 8080 > /run/goss-test-response
    head -n 1 /run/goss-test-response | grep -q " $1 "
}
waitfor health 200 || fail 'initial HTTP 200'
# The acceptance suite requires the actual running kernel, mounts and s6 state.
goss --gossfile /usr/share/goss/acceptance.yaml validate || fail acceptance
boot=$(cat /proc/sys/kernel/random/boot_id)
pid=$(s6-svstat -o pid /run/service/goss)
echo "GOSS TEST baseline boot=$boot pid=$pid"
if [ -e /etc/goss-test-cloud.yaml ]; then
    goss --vars /etc/goss-test-vars.yaml --gossfile /etc/goss-test-cloud.yaml validate || fail 'GCP metadata acceptance'
fi
# There must be exactly one listener, and it must be IPv4 loopback only.
awk '$2 ~ /:1F90$/ && $4 == "0A" { if ($2 != "0100007F:1F90") exit 1; n++ } END { if (n != 1) exit 1 }' /proc/net/tcp || fail 'IPv4 listener'
! grep -q ':1F90 .* 0A ' /proc/net/tcp6 || fail 'IPv6 exposure'
# Deliberately down a required, real host service. Health must not repair it.
s6-svc -d /run/service/mdevd
waitfor health 503 || fail 'required service failure did not yield 503'
cat /run/goss-test-response
sleep 6
health 503 || fail 'failure did not persist'
[ "$(s6-svstat -o up,wantedup /run/service/mdevd)" = 'false false' ] || fail 'unexpected remediation'
[ "$(s6-svstat -o pid /run/service/goss)" = "$pid" ] || fail 'Goss restarted on failed health'
[ "$(cat /proc/sys/kernel/random/boot_id)" = "$boot" ] || fail 'guest rebooted'
s6-svc -u /run/service/mdevd
waitfor health 200 || fail 'recovery did not yield 200'
[ "$(s6-svstat -o pid /run/service/goss)" = "$pid" ] || fail 'Goss restarted on recovery'
[ "$(cat /proc/sys/kernel/random/boot_id)" = "$boot" ] || fail 'guest rebooted on recovery'
# Concurrent requests after expiry must share one real validation pass.
sleep 6
before=$(grep -c 'Stale cache\[res\]' /run/uncaught-logs/current)
pids=
for i in $(seq 1 16); do
    (printf 'GET /healthz HTTP/1.0\r\nHost: localhost\r\n\r\n' |
        timeout -s KILL 3 nc 127.0.0.1 8080 > "/run/goss-burst-$i") &
    pids="$pids $!"
done
for child in $pids; do wait "$child" || fail 'concurrent request failed'; done
for i in $(seq 1 16); do
    head -n 1 "/run/goss-burst-$i" | grep -q ' 200 ' || fail 'concurrent HTTP response'
done
sleep 1
after=$(grep -c 'Stale cache\[res\]' /run/uncaught-logs/current)
[ "$((after - before))" -eq 1 ] || fail 'concurrent expiry refreshed more than once'
echo 'GOSS TEST concurrent expiry: 16 HTTP 200 responses; one refresh'
# Prove a deliberately slow direct child is killed, not merely abandoned by Goss.
cat > /run/goss-timeout.yaml <<'EOF'
command:
  "exec timeout -s KILL 1 sleep 29":
    exit-status: 0
    timeout: 2000
EOF
if goss --gossfile /run/goss-timeout.yaml validate; then
    fail 'slow command unexpectedly succeeded'
fi
# Busybox timeout's guardian can outlive a fast command until its deadline.
sleep 3
! ps -o args | awk '/^(sleep 29|timeout -s KILL [12] (sleep|s6-))/ { print; found=1 } END { exit !found }' || fail 'leftover check worker'
echo 'GOSS TEST child timeout: killed slow worker; no leftover check workers'
echo "GOSS TEST PASSED: acceptance; HTTP 200 -> 503 -> 200; loopback only; no remediation; boot=$boot pid=$pid unchanged"
trap - EXIT
# Cloud runs remain available until the operator deletes the VM.
[ -e /etc/goss-test-cloud.yaml ] || s6-linux-init-hpr -p
exec sleep 2147483647
