#!/bin/sh
# Runs as a service: console=tty0 console=ttyS0 gives two getty instances, each an agetty;
# s6-instance-control -r restarts one of them only.
exec >/dev/console 2>&1

finish() {
	printf "init-s6 getty instances test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 getty instances: %s\n" "$1"
	ps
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
# agetty <tty>: PID of the instance's agetty
agetty() {
	p="$(s6-instance-status -o pid getty "$1")" && [ "$(cat /proc/"$p"/comm)" = agetty ] && echo "$p"
}

cd /run/service || failed "no /run/service"
# s6-rc fails while the boot transition holds its lock
waitfor 's6-rc -a list 2>/dev/null | grep -qx getty-setup' || failed "getty-setup not up"
waitfor '[ "$(pidof agetty | wc -w)" = 2 ]' || failed "agettys: $(pidof agetty)"
echo "getty instances:" $(s6-instance-list getty)
status="$(s6-instance-status getty ttyS0)" || failed "s6-instance-status getty ttyS0 failed"
echo "ttyS0: ${status}"
case "${status}" in up*) ;; *) failed "ttyS0 not up" ;; esac
s0="$(agetty ttyS0)" || failed "no agetty for ttyS0"
t0="$(agetty tty0)" || failed "no agetty for tty0"
grep -q ttyS0 /proc/"${s0}"/cmdline || failed "ttyS0 instance runs $(tr '\0' ' ' </proc/"${s0}"/cmdline)"

s6-instance-control -r getty ttyS0 || failed "s6-instance-control -r getty ttyS0 failed"
waitfor 'new="$(agetty ttyS0)" && [ "${new}" != "${s0}" ]' || failed "ttyS0 agetty PID still ${s0}"
echo "ttyS0 agetty ${s0} -> ${new}"
[ "$(agetty tty0)" = "${t0}" ] || failed "tty0 agetty restarted too: ${t0} -> $(agetty tty0)"
finish PASSED
