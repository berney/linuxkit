#!/bin/sh
# Onboot step after say: check its log file.
f=/var/log/onboot/000-say/current
ts='^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:.]+ +'
r=PASSED
for l in LOG-OUT-1 LOG-OUT-2 LOG-ERR-1; do
	grep -Eq "${ts}${l}\$" "$f" || { echo "onboot-logs: no timestamped unprefixed $l in $f"; r=FAILED; }
done
sed 's/^/FILE /' "$f"
echo "init-s6 onboot-logs check $r"
