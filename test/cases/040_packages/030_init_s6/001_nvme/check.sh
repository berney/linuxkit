#!/bin/sh

failed() {
	printf "init-s6 nvme test suite FAILED: %s\n" "$1" >&1
	ls -l /dev/disk/by-id >&1
	exit 1
}

for l in vol-0123456789abcdef0 nvme-Amazon_Elastic_Block_Store_vol0123456789abcdef0; do
	t="$(readlink /dev/disk/by-id/$l)" || failed "no /dev/disk/by-id/$l"
	[ "$t" = ../../nvme0n1 ] || failed "/dev/disk/by-id/$l -> $t"
done
# a non-EBS serial gets no link
[ "$(ls /dev/disk/by-id | wc -l)" -eq 2 ] || failed "unexpected links"

printf "init-s6 nvme test suite PASSED\n" >&1
