package main

// doSetup is rc.setup: rc.init's system setup for s6-linux-init. doMounts skips /run
// (s6-linux-init owns it, see patches/rc.init); no hotplug (mdevd) and no /etc/init.d.
func doSetup() {
	doMounts()
	doClock()
	doLoopback()
	doLimits()
	doHostname()
	doResolvConf()
}
