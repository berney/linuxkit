#!/bin/sh
# Runs as a service: report on the console, then ask s6-linux-init to power off.
echo "check started"
exec >/dev/console 2>&1

finish() {
	printf "init-s6 containerd-restart test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 containerd-restart: %s\n" "$1"
	runc list
	tail -n 5 /var/log/*/current
	finish FAILED
}
# waitfor <shell condition>: poll for up to 30 s
waitfor() {
	i=0
	until eval "$1"; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || return 1
		sleep 1
	done
}
# runcpid <container>: PID of a running container
runcpid() {
	runc list | awk -v c="$1" '$1 == c && $3 == "running" { print $2 }'
}

waitfor 'pidof containerd >/dev/null' || failed "containerd not running"
waitfor '[ -n "$(runcpid waiter)" ] && [ -n "$(runcpid sleeper)" ]' || failed "services not running"

ctrd="$(pidof containerd)"
before="$(runcpid waiter) $(runcpid sleeper) $(runcpid check) $(s6-svstat -p /run/service/lk-svc-waiter)"
kill -9 "${ctrd}"
i=0
until new="$(pidof containerd)" && [ "${new}" != "${ctrd}" ]; do
	i=$((i + 1))
	[ "$i" -lt 30 ] || failed "containerd not restarted within 3 s"
	sleep 0.1
done
echo "containerd ${ctrd} -> ${new} after ${i}00 ms"
sleep 2
after="$(runcpid waiter) $(runcpid sleeper) $(runcpid check) $(s6-svstat -p /run/service/lk-svc-waiter)"
# waiter (requires: containerd) and its supervised service run are not restarted
[ "${before}" = "${after}" ] || failed "service PIDs changed: ${before} -> ${after}"
echo "service PIDs unchanged: ${after}"

finish PASSED
