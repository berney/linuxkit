#!/bin/sh
# Disposable failure injection only: syslogd has never notified readiness.
exec >/dev/console 2>&1
set -eu
fail() { echo "GOSS PREREADY FAILED: $*"; s6-linux-init-hpr -p; exec sleep 2147483647; }
health() {
    printf 'GET /healthz HTTP/1.0\r\nHost: localhost\r\n\r\n' |
        timeout -s KILL 3 nc 127.0.0.1 8080 > /run/goss-preready-response
    head -n 1 /run/goss-preready-response | grep -q " $1 "
}
waitfor() {
    i=0
    until "$@"; do
        i=$((i + 1))
        [ "$i" -lt 40 ] || return 1
        sleep 1
    done
}
waitfor health 503 || fail 'no HTTP 503 before first readiness'
head -n 1 /run/goss-preready-response
unready() { [ "$(s6-svstat -o up,ready /run/service/syslogd)" = 'true false' ]; }
waitfor unready || fail 'syslogd did not enter withheld first readiness'
boot=$(cat /proc/sys/kernel/random/boot_id)
pid=$(s6-svstat -o pid /run/service/goss)
sleep 6
health 503 || fail 'pre-readiness failure did not persist'
[ ! -e /run/goss-release-syslogd ] || fail 'unexpected remediation'
[ "$(s6-svstat -o up,ready /run/service/syslogd)" = 'true false' ] || fail 'syslogd unexpectedly changed'
touch /run/goss-release-syslogd
waitfor health 200 || fail 'first readiness did not recover to HTTP 200'
head -n 1 /run/goss-preready-response
[ "$(s6-svstat -o up,ready /run/service/syslogd)" = 'true true' ] || fail 'syslogd still not ready'
[ "$(s6-svstat -o pid /run/service/goss)" = "$pid" ] || fail 'Goss restarted'
[ "$(cat /proc/sys/kernel/random/boot_id)" = "$boot" ] || fail 'guest rebooted'
echo "GOSS PREREADY PASSED: HTTP 503 before first readiness -> 200 after explicit release; boot=$boot pid=$pid unchanged"
s6-linux-init-hpr -p
exec sleep 2147483647
