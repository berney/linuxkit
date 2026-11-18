#!/bin/sh
# Onboot step after say: check its log file.
f=/var/log/onboot/000-say/current
ts='^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:.]+ +'
# say's s6-log may still be finishing: retry for up to 10 s
i=0
while :; do
	r=PASSED
	for l in LOG-OUT-1 LOG-OUT-2 LOG-ERR-1; do
		grep -Eq "${ts}${l}\$" "$f" 2>/dev/null || r=FAILED
	done
	[ "$r" = PASSED ] || [ "$i" -ge 10 ] && break
	i=$((i + 1))
	sleep 1
done
[ "$r" = PASSED ] || echo "onboot-logs: missing timestamped unprefixed lines in $f"
sed 's/^/FILE /' "$f"
echo "init-s6 onboot-logs check $r"
