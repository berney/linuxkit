#!/bin/sh
# Runs as a service: once getty is up, the host /etc/shadow must be /etc/getty.shadow.
exec >/dev/console 2>&1

finish() {
	printf "init-s6 getty shadow test suite %s\n" "$1"
	s6-linux-init-hpr -p
	exec sleep 600
}

i=0
until pidof agetty >/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 30 ] || { echo "agetty not running"; finish FAILED; }
	sleep 1
done
cat /hostroot/etc/shadow
cmp /hostroot/etc/getty.shadow /hostroot/etc/shadow || finish FAILED
grep -q '^root:\$6\$6tPd2uhHrecCEKug\$' /hostroot/etc/shadow || finish FAILED
finish PASSED
