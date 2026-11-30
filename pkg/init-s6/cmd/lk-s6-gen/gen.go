package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	requiresAnnotation = "org.linuxkit.s6.requires"
	// typeAnnotation "oneshot" makes a service an s6-rc oneshot outside the onboot chain
	typeAnnotation = "org.linuxkit.s6.type"
)

// validName: s6-rc names become directory and file names; keep them to a safe set.
var validNameRe = regexp.MustCompile(`^[A-Za-z0-9_@:+-][A-Za-z0-9._@:+-]*$`)

func validName(n string) bool { return validNameRe.MatchString(n) }

// Generate writes s6-rc source definitions for the image rooted at root into out
// and returns warnings. Package definitions in <root>/usr/share/s6/sources are only read.
func Generate(root, out string) ([]string, error) {
	var unconverted []string
	for _, d := range []string{"init.d", "shutdown.d"} {
		es, err := names(filepath.Join(root, "etc", d))
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			unconverted = append(unconverted, fmt.Sprintf("unconverted init script: /etc/%s/%s", d, e))
		}
	}
	if len(unconverted) > 0 {
		return nil, errors.New(strings.Join(unconverted, "; "))
	}
	onboot, err := bundles(root, "onboot")
	if err != nil {
		return nil, err
	}
	services, err := bundles(root, "services")
	if err != nil {
		return nil, err
	}
	onshutdown, err := bundles(root, "onshutdown")
	if err != nil {
		return nil, err
	}

	srcDir := filepath.Join(root, "usr/share/s6/sources")
	known := map[string]bool{}
	pkgs, err := names(srcDir)
	if err != nil {
		return nil, err
	}
	for _, n := range pkgs {
		if n != "default.d" {
			known[n] = true
		}
	}

	w := writer{dir: out}
	volDeps := []string{}
	if known["mdevd-coldplug"] {
		volDeps = append(volDeps, "mdevd-coldplug")
	}
	// volumes exits 1 when there are none (/containers/volumes absent); like a failed
	// onboot step, that must not block boot
	w.oneshot("lk-volumes", loggedUp("/var/log/volumes", "volumes", "exec -a volumes /usr/bin/service"), volDeps)
	prev, onbootNames := "lk-volumes", []string{}
	for _, b := range onboot {
		n := "lk-onboot-" + b
		w.oneshot(n, oneshotUp("onboot", b), []string{prev})
		prev = n
		onbootNames = append(onbootNames, n)
	}
	if len(onbootNames) == 0 {
		onbootNames = []string{"lk-volumes"}
	}
	w.bundle("lk-onboot", onbootNames)

	for _, n := range append(onbootNames, "lk-volumes", "lk-onboot") {
		known[n] = true
	}
	annotations := map[string]map[string]string{}
	for _, s := range services {
		var cfg struct {
			Annotations map[string]string `json:"annotations"`
		}
		if err := readJSON(filepath.Join(root, "containers/services", s, "config.json"), &cfg, false); err != nil {
			return nil, err
		}
		annotations[s] = cfg.Annotations
		switch t := cfg.Annotations[typeAnnotation]; t {
		case "", "longrun":
			known["lk-svc-"+s+"-log"] = true
		case "oneshot":
		default:
			return nil, fmt.Errorf("service %s: %s is %q, want longrun or oneshot", s, typeAnnotation, t)
		}
		known["lk-svc-"+s] = true
	}
	var warnings []string
	defaults := []string{"lk-onboot"}
	for _, s := range services {
		dir := filepath.Join(root, "containers/services", s)
		var rt struct {
			Namespace string `json:"namespace"`
		}
		if err := readJSON(filepath.Join(dir, "runtime.json"), &rt, true); err != nil {
			return nil, err
		}
		if rt.Namespace != "" {
			warnings = append(warnings, fmt.Sprintf("service %s: runtime.namespace %q is a containerd setting and is ignored by init-s6", s, rt.Namespace))
		}
		deps := []string{"lk-onboot"}
		for _, r := range strings.Split(annotations[s][requiresAnnotation], ",") {
			if r = strings.TrimSpace(r); r == "" {
				continue
			}
			if !known[r] {
				return nil, fmt.Errorf("service %s: %s names unknown service %q", s, requiresAnnotation, r)
			}
			deps = append(deps, r)
		}
		n, log := "lk-svc-"+s, "lk-svc-"+s+"-log"
		if annotations[s][typeAnnotation] == "oneshot" {
			// keeps the container's exit status, unlike onboot steps, so s6-rc records a failure
			// and does not start the services that require it
			w.oneshot(n, "foreground { mkdir -p /var/log/"+s+" } pipeline -w { s6-log -b -- T s1000000 n10 /var/log/"+s+" p"+s+
				": 1 } fdmove -c 2 1 /usr/bin/service run "+s, deps)
			defaults = append(defaults, n)
			continue
		}
		w.longrun(n, "fdmove -c 2 1 /usr/bin/service run "+s, deps)
		w.file(n, "producer-for", log)
		w.longrun(log, "if { mkdir -p /var/log/"+s+" } s6-log -b -- T s1000000 n10 /var/log/"+s, nil)
		w.file(log, "consumer-for", n)
		defaults = append(defaults, n, log)
	}

	opted, err := names(filepath.Join(srcDir, "default.d"))
	if err != nil {
		return nil, err
	}
	for _, n := range opted {
		if !known[n] {
			return nil, fmt.Errorf("usr/share/s6/sources/default.d/%s: no such definition in usr/share/s6/sources", n)
		}
	}
	w.bundle("default", append(defaults, opted...))
	// run by rc.shutdown while services are still up, in manifest order; not in default
	var chain []string
	for _, b := range onshutdown {
		n := "lk-onshutdown-" + b
		var deps []string
		if len(chain) > 0 {
			deps = []string{chain[len(chain)-1]}
		}
		w.oneshot(n, oneshotUp("onshutdown", b), deps)
		chain = append(chain, n)
	}
	w.bundle("lk-onshutdown", chain)
	return warnings, w.err
}

// bundles returns the sorted, validated bundle directory names in <root>/containers/<kind>.
func bundles(root, kind string) ([]string, error) {
	ns, err := names(filepath.Join(root, "containers", kind))
	if err != nil {
		return nil, err
	}
	for _, n := range ns {
		if !validName(n) {
			return nil, fmt.Errorf("%s \"%s\": invalid s6-rc name", kind, n)
		}
	}
	return ns, nil
}

// names lists dir sorted; a missing dir is empty.
func names(dir string) ([]string, error) {
	es, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	var ns []string
	for _, e := range es {
		ns = append(ns, e.Name())
	}
	sort.Strings(ns)
	return ns, err
}

func readJSON(p string, v any, optional bool) error {
	b, err := os.ReadFile(p)
	if optional && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", p, err)
	}
	return nil
}

// writer keeps the first error so Generate reads as a list of definitions.
type writer struct {
	dir string
	err error
}

func (w *writer) write(p string, content string, mode os.FileMode) {
	if w.err != nil {
		return
	}
	p = filepath.Join(w.dir, p)
	if w.err = os.MkdirAll(filepath.Dir(p), 0o755); w.err == nil {
		w.err = os.WriteFile(p, []byte(content), mode)
	}
}

func (w *writer) file(name, f, line string) { w.write(filepath.Join(name, f), line+"\n", 0o644) }

func (w *writer) set(name, d string, members []string) {
	for _, m := range members {
		w.write(filepath.Join(name, d, m), "", 0o644)
	}
}

func (w *writer) oneshot(name, up string, deps []string) {
	w.file(name, "type", "oneshot")
	w.file(name, "up", up)
	w.set(name, "dependencies.d", deps)
}

func (w *writer) longrun(name, run string, deps []string) {
	w.file(name, "type", "longrun")
	w.write(filepath.Join(name, "run"), "#!/bin/execlineb -P\n"+run+"\n", 0o755)
	w.set(name, "dependencies.d", deps)
}

func (w *writer) bundle(name string, contents []string) {
	w.file(name, "type", "bundle")
	w.set(name, "contents.d", contents)
	// s6-rc-compile rejects a bundle without contents.d, so create it even when empty
	if w.err == nil {
		w.err = os.MkdirAll(filepath.Join(w.dir, name, "contents.d"), 0o755)
	}
}

// oneshotUp runs a container with its output in an s6-log of its own.
func oneshotUp(kind, b string) string {
	return loggedUp("/var/log/"+kind+"/"+b, b, "/usr/bin/service oneshot /containers/"+kind+"/"+b)
}

// loggedUp is a oneshot up running cmd with its stdout and stderr in an s6-log of its own: the
// log file in dir gets ISO timestamps, the copy on stdout (to the s6-rc caller, so the console)
// a "<prefix>: " prefix. exit 0: a failed or crashed step must not stop the chain or fail boot.
// pipeline -w execs into cmd with s6-log as the child, so the step ends when cmd does,
// even if a container left a process holding its stdout (s6-log then lives on with it).
// A log dir that cannot be created only loses the output: cmd still runs.
func loggedUp(dir, prefix, cmd string) string {
	return "foreground { foreground { mkdir -p " + dir + " } pipeline -w { s6-log -b -- T s1000000 n10 " + dir + " p" + prefix +
		": 1 } fdmove -c 2 1 " + cmd + " } exit 0"
}
