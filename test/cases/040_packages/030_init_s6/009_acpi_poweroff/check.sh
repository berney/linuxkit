#!/bin/sh
# Runs as a service: tell test.sh when acpid is up; test.sh then presses the power button.
exec >/dev/console 2>&1

i=0
until pidof acpid >/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 30 ] || break
	sleep 1
done
pidof acpid >/dev/null && echo "init-s6 acpi: acpid running"
exec sleep 600
