package main

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// tree writes files (path -> content) under a new temp dir and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, c := range files {
		f := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func gen(t *testing.T, root string) (string, []string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "src")
	warn, err := Generate(root, out)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return out, warn
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Stat(p); err != nil {
		t.Errorf("missing %s", p)
	}
}

func list(t *testing.T, d string) []string {
	t.Helper()
	es, err := os.ReadDir(d)
	if err != nil {
		t.Fatal(err)
	}
	var n []string
	for _, e := range es {
		n = append(n, e.Name())
	}
	sort.Strings(n)
	return n
}

func TestGenerateOnbootChain(t *testing.T) {
	out, _ := gen(t, "testdata/basic")
	exists(t, filepath.Join(out, "lk-onboot-001-dhcpcd/dependencies.d/lk-onboot-000-sysctl"))
	exists(t, filepath.Join(out, "lk-onboot-000-sysctl/dependencies.d/lk-volumes"))
	if got := list(t, filepath.Join(out, "lk-onboot-001-dhcpcd/dependencies.d")); !reflect.DeepEqual(got, []string{"lk-onboot-000-sysctl"}) {
		t.Errorf("001 deps = %v", got)
	}
	if got, want := read(t, filepath.Join(out, "lk-onboot-000-sysctl/up")), "foreground { foreground { mkdir -p /var/log/onboot/000-sysctl } pipeline -w { s6-log -b -- T s1000000 n10 /var/log/onboot/000-sysctl p000-sysctl: 1 } fdmove -c 2 1 /usr/bin/service oneshot /containers/onboot/000-sysctl } exit 0\n"; got != want {
		t.Errorf("up = %q, want %q", got, want)
	}
	if got := read(t, filepath.Join(out, "lk-onboot-000-sysctl/type")); got != "oneshot\n" {
		t.Errorf("type = %q", got)
	}
	if got := list(t, filepath.Join(out, "lk-onboot/contents.d")); !reflect.DeepEqual(got, []string{"lk-onboot-000-sysctl", "lk-onboot-001-dhcpcd"}) {
		t.Errorf("lk-onboot contents = %v", got)
	}
	if got, want := read(t, filepath.Join(out, "lk-volumes/up")), "foreground { foreground { mkdir -p /var/log/volumes } pipeline -w { s6-log -b -- T s1000000 n10 /var/log/volumes pvolumes: 1 } fdmove -c 2 1 exec -a volumes /usr/bin/service } exit 0\n"; got != want {
		t.Errorf("lk-volumes up = %q, want %q", got, want)
	}
}

func TestGenerateVolumesColdplug(t *testing.T) {
	out, _ := gen(t, "testdata/basic")
	if _, err := os.Stat(filepath.Join(out, "lk-volumes/dependencies.d")); !os.IsNotExist(err) {
		t.Errorf("lk-volumes has dependencies without mdevd-coldplug source: %v", err)
	}
	root := tree(t, map[string]string{"usr/share/s6/sources/mdevd-coldplug/type": "oneshot\n"})
	out, _ = gen(t, root)
	exists(t, filepath.Join(out, "lk-volumes/dependencies.d/mdevd-coldplug"))
	// no onboot: lk-onboot is just lk-volumes
	if got := list(t, filepath.Join(out, "lk-onboot/contents.d")); !reflect.DeepEqual(got, []string{"lk-volumes"}) {
		t.Errorf("lk-onboot contents = %v", got)
	}
}

func TestGenerateServiceWithLogger(t *testing.T) {
	out, _ := gen(t, "testdata/basic")
	if got, want := read(t, filepath.Join(out, "lk-svc-rngd/run")), "#!/bin/execlineb -P\nfdmove -c 2 1 /usr/bin/service run rngd\n"; got != want {
		t.Errorf("run = %q, want %q", got, want)
	}
	if got := read(t, filepath.Join(out, "lk-svc-rngd/producer-for")); got != "lk-svc-rngd-log\n" {
		t.Errorf("producer-for = %q", got)
	}
	if got := read(t, filepath.Join(out, "lk-svc-rngd-log/consumer-for")); got != "lk-svc-rngd\n" {
		t.Errorf("consumer-for = %q", got)
	}
	if got := read(t, filepath.Join(out, "lk-svc-rngd-log/run")); !strings.Contains(got, "if { mkdir -p /var/log/rngd } s6-log -b -- T s1000000 n10 /var/log/rngd") {
		t.Errorf("log run = %q", got)
	}
	exists(t, filepath.Join(out, "lk-svc-rngd/dependencies.d/lk-onboot"))
}

func TestGenerateRequiresContainerd(t *testing.T) {
	out, _ := gen(t, "testdata/basic")
	exists(t, filepath.Join(out, "lk-svc-rngd/dependencies.d/containerd"))
}

func TestGenerateRequiresUnknown(t *testing.T) {
	root := tree(t, map[string]string{
		"containers/services/web/config.json": `{"annotations":{"org.linuxkit.s6.requires":"lk-onboot, nosuch"}}`,
	})
	_, err := Generate(root, filepath.Join(t.TempDir(), "src"))
	if err == nil || !strings.Contains(err.Error(), "web") || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateRequiresOtherService(t *testing.T) {
	root := tree(t, map[string]string{
		"containers/services/a/config.json": `{}`,
		"containers/services/b/config.json": `{"annotations":{"org.linuxkit.s6.requires":"lk-svc-a"}}`,
	})
	out, _ := gen(t, root)
	exists(t, filepath.Join(out, "lk-svc-b/dependencies.d/lk-svc-a"))
}

func TestGenerateInitDRejected(t *testing.T) {
	for _, d := range []string{"init.d", "shutdown.d"} {
		root := tree(t, map[string]string{"etc/" + d + "/020-containerd": "#!/bin/sh\n"})
		_, err := Generate(root, filepath.Join(t.TempDir(), "src"))
		if want := "unconverted init script: /etc/" + d + "/020-containerd"; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	root := tree(t, map[string]string{"etc/init.d/010-onboot": "", "etc/init.d/020-containerd": ""})
	_, err := Generate(root, filepath.Join(t.TempDir(), "src"))
	if err == nil || !strings.Contains(err.Error(), "/etc/init.d/010-onboot") || !strings.Contains(err.Error(), "/etc/init.d/020-containerd") {
		t.Errorf("not every script reported: %v", err)
	}
}

func TestGenerateBadName(t *testing.T) {
	for _, n := range []string{"a b", "a\tb", ".hidden"} {
		root := tree(t, map[string]string{"containers/services/" + n + "/config.json": `{}`})
		_, err := Generate(root, filepath.Join(t.TempDir(), "src"))
		if err == nil || !strings.Contains(err.Error(), n) {
			t.Errorf("name %q: err = %v", n, err)
		}
	}
	root := tree(t, map[string]string{"containers/onboot/000-ok/config.json": `{}`, "containers/onshutdown/000-x y/config.json": `{}`})
	if _, err := Generate(root, filepath.Join(t.TempDir(), "src")); err == nil || !strings.Contains(err.Error(), "000-x y") {
		t.Errorf("onshutdown bad name: err = %v", err)
	}
	if validName("a/b") {
		t.Error("a/b accepted")
	}
}

func TestGenerateNamespaceWarning(t *testing.T) {
	root := tree(t, map[string]string{
		"containers/services/web/config.json":  `{}`,
		"containers/services/web/runtime.json": `{"namespace":"/run/netns/x"}`,
	})
	_, warn := gen(t, root)
	if len(warn) != 1 || !strings.Contains(warn[0], "web") || !strings.Contains(warn[0], "namespace") {
		t.Errorf("warnings = %v", warn)
	}
}

func TestGenerateDefaultBundle(t *testing.T) {
	out, _ := gen(t, "testdata/basic")
	want := []string{"containerd", "lk-onboot", "lk-svc-rngd", "lk-svc-rngd-log"}
	if got := list(t, filepath.Join(out, "default/contents.d")); !reflect.DeepEqual(got, want) {
		t.Errorf("default contents = %v, want %v", got, want)
	}
	if got := read(t, filepath.Join(out, "default/type")); got != "bundle\n" {
		t.Errorf("type = %q", got)
	}
}

func TestGenerateDefaultUnknown(t *testing.T) {
	root := tree(t, map[string]string{"usr/share/s6/sources/default.d/ghost": ""})
	if _, err := Generate(root, filepath.Join(t.TempDir(), "src")); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("err = %v", err)
	}
}

func TestGenerateOnshutdownChain(t *testing.T) {
	out, _ := gen(t, tree(t, map[string]string{
		"containers/onshutdown/000-a/config.json": `{}`,
		"containers/onshutdown/001-b/config.json": `{}`,
		"containers/onshutdown/002-c/config.json": `{}`,
	}))
	if got := list(t, filepath.Join(out, "lk-onshutdown/contents.d")); !reflect.DeepEqual(got, []string{"lk-onshutdown-000-a", "lk-onshutdown-001-b", "lk-onshutdown-002-c"}) {
		t.Errorf("lk-onshutdown contents = %v", got)
	}
	if _, err := os.Stat(filepath.Join(out, "lk-onshutdown-000-a/dependencies.d")); !os.IsNotExist(err) {
		t.Errorf("000 must have no dependencies: %v", err)
	}
	for _, c := range [][2]string{{"001-b", "000-a"}, {"002-c", "001-b"}} {
		if got := list(t, filepath.Join(out, "lk-onshutdown-"+c[0], "dependencies.d")); !reflect.DeepEqual(got, []string{"lk-onshutdown-" + c[1]}) {
			t.Errorf("%s deps = %v", c[0], got)
		}
	}
	if got, want := read(t, filepath.Join(out, "lk-onshutdown-001-b/up")), "foreground { foreground { mkdir -p /var/log/onshutdown/001-b } pipeline -w { s6-log -b -- T s1000000 n10 /var/log/onshutdown/001-b p001-b: 1 } fdmove -c 2 1 /usr/bin/service oneshot /containers/onshutdown/001-b } exit 0\n"; got != want {
		t.Errorf("up = %q, want %q", got, want)
	}
	for _, n := range list(t, filepath.Join(out, "default/contents.d")) {
		if strings.HasPrefix(n, "lk-onshutdown") {
			t.Errorf("%s in default", n)
		}
	}
}

func TestGenerateOnshutdownEmpty(t *testing.T) {
	out, _ := gen(t, "testdata/basic")
	if got := read(t, filepath.Join(out, "lk-onshutdown/type")); got != "bundle\n" {
		t.Errorf("type = %q", got)
	}
	// s6-rc-compile needs contents.d even when empty
	if got := list(t, filepath.Join(out, "lk-onshutdown/contents.d")); len(got) != 0 {
		t.Errorf("contents = %v", got)
	}
}

func TestGenerateOneshotService(t *testing.T) {
	root := tree(t, map[string]string{
		"containers/services/pool/config.json":  `{"annotations":{"org.linuxkit.s6.type":"oneshot"}}`,
		"containers/services/media/config.json": `{"annotations":{"org.linuxkit.s6.requires":"lk-svc-pool"}}`,
		"containers/services/net/config.json":   `{}`,
	})
	out, _ := gen(t, root)
	if got := read(t, filepath.Join(out, "lk-svc-pool/type")); got != "oneshot\n" {
		t.Errorf("type = %q", got)
	}
	// the exit status of the container is kept, unlike onboot steps, so dependents see a failure
	want := "foreground { mkdir -p /var/log/pool } pipeline -w { s6-log -b -- T s1000000 n10 /var/log/pool ppool: 1 } fdmove -c 2 1 /usr/bin/service run pool\n"
	if got := read(t, filepath.Join(out, "lk-svc-pool/up")); got != want {
		t.Errorf("up = %q, want %q", got, want)
	}
	if got := list(t, filepath.Join(out, "lk-svc-pool/dependencies.d")); !reflect.DeepEqual(got, []string{"lk-onboot"}) {
		t.Errorf("pool deps = %v", got)
	}
	if _, err := os.Stat(filepath.Join(out, "lk-svc-pool-log")); !os.IsNotExist(err) {
		t.Errorf("oneshot service has a logger longrun: %v", err)
	}
	exists(t, filepath.Join(out, "lk-svc-media/dependencies.d/lk-svc-pool"))
	if got := list(t, filepath.Join(out, "lk-svc-net/dependencies.d")); !reflect.DeepEqual(got, []string{"lk-onboot"}) {
		t.Errorf("net deps = %v", got)
	}
	d := list(t, filepath.Join(out, "default/contents.d"))
	for _, n := range []string{"lk-svc-pool", "lk-svc-media", "lk-svc-net"} {
		if sort.SearchStrings(d, n) == len(d) || d[sort.SearchStrings(d, n)] != n {
			t.Errorf("default lacks %s: %v", n, d)
		}
	}
}

func TestGenerateServiceTypeErrors(t *testing.T) {
	for files, want := range map[string]string{
		`{"annotations":{"org.linuxkit.s6.type":"bundle"}}`: `"bundle"`,
	} {
		root := tree(t, map[string]string{"containers/services/x/config.json": files})
		_, err := Generate(root, filepath.Join(t.TempDir(), "src"))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %s", err, want)
		}
	}
	root := tree(t, map[string]string{
		"containers/services/pool/config.json": `{"annotations":{"org.linuxkit.s6.type":"oneshot"}}`,
		"containers/services/b/config.json":    `{"annotations":{"org.linuxkit.s6.requires":"lk-svc-pool-log"}}`,
	})
	if _, err := Generate(root, filepath.Join(t.TempDir(), "src")); err == nil || !strings.Contains(err.Error(), "lk-svc-pool-log") {
		t.Errorf("requiring a oneshot's logger: err = %v", err)
	}
}
