#!/bin/sh
# Runs as a service: mdevd, getty, mdevd-coldplug and lk-volumes log to /var/log, not to the catch-all.
exec >/dev/console 2>&1

finish() {
	printf "init-s6 service logs test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 service logs: %s\n" "$1"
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

cd /run/service || failed "no /run/service"
# s6-rc fails while the boot transition holds its lock
waitfor 's6-rc -a list 2>/dev/null | grep -qx getty-setup' || failed "getty-setup not up"
for d in mdevd getty mdevd-coldplug volumes; do
	[ -f /var/log/"$d"/current ] || failed "no /var/log/$d/current"
done
grep -q 'Volume vola is read-write' /var/log/volumes/current || failed "vola not in /var/log/volumes/current"
# mdevd-coldplug is silent and long done: run its up script again, with a stand-in
# mdevd-coldplug that writes to stderr and exits 3
out="$(PATH=/lk017:${PATH} execlineb -P /coldplug-up)"
rc=$?
[ "$rc" = 3 ] || failed "coldplug up exited $rc, not 3"
[ "$out" = "mdevd-coldplug: COLDPLUG-MARK" ] || failed "coldplug up console output: $out"
waitfor 'grep -q COLDPLUG-MARK /var/log/mdevd-coldplug/current' || failed "COLDPLUG-MARK not in /var/log/mdevd-coldplug/current"
echo "coldplug up: exit 3, console \"$out\""
# <svc> pipes stdout and stderr into <svc>-log, whose s6-log writes /var/log/<svc>;
# whatever <svc> runs (mdevd: modprobe, nvme-ebs; getty: supervisors, agettys) inherits them
for s in mdevd getty; do
	[ "$(s6-svstat -o up "$s"-log)" = true ] || failed "$s-log not up"
	p="$(s6-svstat -o pid "$s")"
	in="$(readlink /proc/"$(s6-svstat -o pid "$s"-log)"/fd/0)"
	case "$in" in pipe:*) ;; *) failed "$s-log stdin is $in" ;; esac
	for fd in 1 2; do
		[ "$(readlink /proc/"$p"/fd/"$fd")" = "$in" ] || failed "$s fd $fd is $(readlink /proc/"$p"/fd/"$fd"), not $in"
	done
	echo "LOGMARK-$s" >/proc/"$p"/fd/2
	waitfor 'grep -q LOGMARK-'"$s"' /var/log/'"$s"'/current' || failed "LOGMARK-$s not in /var/log/$s/current"
	if grep -q "LOGMARK-$s" /run/uncaught-logs/current; then failed "LOGMARK-$s in the catch-all"; fi
	echo "$s: $(tail -n 1 /var/log/"$s"/current)"
done
finish PASSED
