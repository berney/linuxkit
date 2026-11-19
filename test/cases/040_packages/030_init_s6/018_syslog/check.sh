#!/bin/sh
# Runs as a service (binds /dev, so /dev/log): once syslogd is ready, an authpriv logger
# message from this container must land in /var/log/syslog/auth only, a user one in
# /var/log/syslog/messages only. On success the VM stays up for test.exp.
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
# s6-rc fails while the boot transition holds its lock; getty-setup: agetty is up for test.exp
waitfor 's6-rc -a list 2>/dev/null | grep -qx getty-setup && pidof agetty >/dev/null' || failed "getty-setup or agetty not running"
# s6-log handles lines in order: once the second is in messages, the first is fully routed
logger -p authpriv.notice TEST-AUTHPRIV
logger -p user.notice TEST-SYSLOG
d=/var/log/syslog
waitfor 'grep -q "user\.notice: .*TEST-SYSLOG" $d/messages/current' || failed "TEST-SYSLOG not in $d/messages/current"
grep -q "authpriv\.notice: .*TEST-AUTHPRIV" $d/auth/current || failed "TEST-AUTHPRIV not in $d/auth/current"
if grep -q TEST-SYSLOG $d/auth/current; then failed "TEST-SYSLOG in $d/auth"; fi
if grep -q TEST-AUTHPRIV $d/messages/current; then failed "TEST-AUTHPRIV in $d/messages"; fi
echo "auth: $(grep TEST-AUTHPRIV $d/auth/current)"
echo "messages: $(grep TEST-SYSLOG $d/messages/current)"
finish PASSED
