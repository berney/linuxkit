#!/bin/sh
# Runs as a service: report on the console, then ask s6-linux-init to power off.
echo "check started"
exec >/dev/console 2>&1

finish() {
	printf "init-s6 services test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 services: %s\n" "$1"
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
waitfor '[ -n "$(runcpid waiter)" ]' || failed "waiter not running"

active="$(s6-rc -a list)" || failed "s6-rc -a list failed"
[ "$(cat /proc/1/comm)" = s6-svscan ] || failed "PID 1 is $(cat /proc/1/comm)"
for s in containerd getty lk-svc-waiter lk-svc-check; do
	echo "${active}" | grep -qx "$s" || failed "$s not active: ${active}"
done
for c in waiter check; do
	[ -n "$(runcpid $c)" ] || failed "$c not in runc list"
done
for s in containerd check; do
	waitfor "[ -s /var/log/$s/current ]" || failed "/var/log/$s/current missing or empty"
	head -n 1 "/var/log/$s/current" | grep -Eq '^[0-9]{4}-[0-9]{2}-[0-9]{2}' ||
		failed "/var/log/$s/current: $(head -n 1 /var/log/$s/current)"
done

# not on a tty, the output ends with `grep /down/`: exit 1 when nothing is down
status="$(s6 live status)"
echo "${status}"
echo "${status}" | grep -q lk-svc-waiter || failed "s6 live status lacks lk-svc-waiter"
old="$(runcpid waiter)"
s6 process restart lk-svc-waiter || failed "s6 process restart lk-svc-waiter failed"
waitfor 'new="$(runcpid waiter)" && [ -n "${new}" ] && [ "${new}" != "${old}" ]' || failed "waiter PID still ${old}"
echo "waiter ${old} -> ${new}"

finish PASSED
