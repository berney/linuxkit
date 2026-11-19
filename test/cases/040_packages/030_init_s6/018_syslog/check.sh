#!/bin/sh
# Runs as a service (binds /dev, so /dev/log): once syslogd is ready, a logger message from
# this container must land in /var/log/syslog and not in /var/log/auth. On success the VM
# stays up for login.py.
exec >/dev/console 2>&1

finish() {
	printf "init-s6 syslog check %s\n" "$1"
	[ "$1" = PASSED ] || s6-linux-init-hpr -p
	exec sleep 600
}
failed() {
	printf "init-s6 syslog check: %s\n" "$1"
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
waitfor '[ "$(s6-svstat -o ready syslogd 2>/dev/null)" = true ]' || failed "syslogd not ready"
waitfor '[ "$(s6-svstat -o up syslogd-log 2>/dev/null)" = true ]' || failed "syslogd-log not up"
[ -S /dev/log ] || failed "/dev/log is not a socket"
# s6-rc fails while the boot transition holds its lock; getty-setup: agetty is up for login.py
waitfor 's6-rc -a list 2>/dev/null | grep -qx getty-setup && pidof agetty >/dev/null' || failed "getty-setup or agetty not running"
logger -p user.notice TEST-SYSLOG
waitfor 'grep -q "user\.notice: .*TEST-SYSLOG" /var/log/syslog/current' || failed "TEST-SYSLOG not in /var/log/syslog/current"
if grep -q TEST-SYSLOG /var/log/auth/current 2>/dev/null; then failed "TEST-SYSLOG in /var/log/auth"; fi
echo "syslog: $(grep TEST-SYSLOG /var/log/syslog/current)"
finish PASSED
