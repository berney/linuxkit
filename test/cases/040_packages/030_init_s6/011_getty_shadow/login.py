#!/usr/bin/env python3
# Boots the image and logs in as root on the serial console: a wrong password must be
# rejected, the right one (getty.shadow has no trailing newline) accepted.
import sys
import time

import pexpect

PROMPT = r"\n[^\n]*# "
c = pexpect.spawn("linuxkit", ["run", sys.argv[1]], encoding="utf-8",
                  codec_errors="replace", timeout=120, logfile=sys.stdout)


def login(password):
    c.expect("login: ")
    c.sendline("root")
    c.expect("Password: ")
    time.sleep(1.5)  # login flushes input typed ahead of the prompt
    c.sendline(password)


def run(cmd, want):
    c.sendline(cmd)
    c.expect(want)
    c.expect(PROMPT)


try:
    if c.expect(["shadow check PASSED", "shadow check FAILED"], timeout=300):
        raise SystemExit("check failed")
    time.sleep(2)
    c.sendline("")
    login("wrong")
    c.expect("Login incorrect")
    login("abcdefgh")
    c.expect(PROMPT)
    run("stat -c 'MODE=%a:%u' /run/getty/shadow", "MODE=600:0")
    # getty-setup again: it must neither fail nor stack a second bind on /etc/shadow
    c.sendline("execlineb -P /usr/share/s6/sources/getty-setup/up; echo RERUN-$((6*7))")
    c.expect("RERUN-42")
    if "cannot bind" in c.before:
        raise SystemExit("getty-setup re-run failed")
    c.expect(PROMPT)
    run("echo BINDS=$(grep -c ' /etc/shadow ' /proc/self/mountinfo)", "BINDS=1\r")
    c.sendline("poweroff")
    c.expect(pexpect.EOF)
except (pexpect.TIMEOUT, pexpect.EOF) as e:
    raise SystemExit(f"console did not show what was expected: {type(e).__name__}")
print("\ninit-s6 getty shadow test suite PASSED")
