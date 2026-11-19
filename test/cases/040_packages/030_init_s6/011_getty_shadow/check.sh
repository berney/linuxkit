#!/bin/sh
# Runs as a service: once getty-setup is up, the host /etc/shadow must be /etc/getty.shadow
# with its last line newline-terminated, and getty must have one instance per console=
# whose /dev/<tty> is a character device. On success the VM stays up for test.exp.
exec >/dev/console 2>&1

finish() {
	printf "init-s6 getty shadow check %s\n" "$1"
	[ "$1" = PASSED ] || s6-linux-init-hpr -p
	exec sleep 600
}

i=0
# s6-rc fails while the boot transition holds its lock
until s6-rc -a list 2>/dev/null | grep -qx getty-setup && pidof agetty >/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 30 ] || { echo "getty-setup or agetty not running"; finish FAILED; }
	sleep 1
done
cat /hostroot/etc/shadow
# getty.shadow has no trailing newline (test.yml); /etc/shadow is it plus one
printf '%s\n' "$(cat /hostroot/etc/getty.shadow)" | cmp - /hostroot/etc/shadow || finish FAILED
grep -q '^root:\$6\$6tPd2uhHrecCEKug\$' /hostroot/etc/shadow || finish FAILED
got="$(s6-instance-list /run/service/getty)"
echo "getty instances:" ${got}
for t in ttyS0 ttyAMA0; do
	if [ -c /dev/$t ]; then want=0; else want=1; fi
	echo "${got}" | grep -qx $t
	[ $? = ${want} ] || { echo "$t: instance expected iff /dev/$t is a character device"; finish FAILED; }
done
finish PASSED
