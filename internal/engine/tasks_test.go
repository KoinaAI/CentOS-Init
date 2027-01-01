// SPDX-License-Identifier: AGPL-3.0-only
package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseGuard(t *testing.T) {
	target := "NAME=\"CentOS Stream\"\nID=\"centos\"\nVERSION_ID=\"10\"\n"
	if !isStream10(target) {
		t.Fatal("expected Stream 10")
	}
	for _, other := range []string{"", strings.Replace(target, "10", "9", 1), strings.Replace(target, "Stream", "Linux", 1), strings.Replace(target, "centos", "rocky", 1)} {
		if isStream10(other) {
			t.Fatalf("accepted %q", other)
		}
	}
}

func TestHostname(t *testing.T) {
	if err := ValidateHostname("web-01.example.net"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "-name", "host..example", "host.", "foo;bar", "a\nb", strings.Repeat("a", 64)} {
		if ValidateHostname(name) == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

// Run the embedded worker against a temporary repo file. A failing DNF must
// restore the exact previous file, including an already configured baseurl.
func TestMirrorRollback(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "centos.repo")
	original := "[baseos]\nmetalink=old\ngpgcheck=1\n[appstream]\nbaseurl=old\n[crb]\nmetalink=old\n[baseos-source]\nmetalink=keep\n"
	if err := os.WriteFile(repo, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(dir, "backup")
	if err := os.Mkdir(backups, 0700); err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(actions, "/etc/yum.repos.d/centos.repo", "\"$TEST_REPO\"")
	script = "dnf() { return \"$TEST_STATUS\"; }\nrestorecon() { :; }\n" + script
	for _, status := range []string{"1", "0", "0"} {
		cmd := exec.Command("bash", "-c", script, "centos-init", "mirror", "清华 TUNA", backups)
		cmd.Env = append(os.Environ(), "TEST_REPO="+repo, "TEST_STATUS="+status)
		out, err := cmd.CombinedOutput()
		if (err != nil) != (status == "1") {
			t.Fatalf("status %s: %v %s", status, err, out)
		}
		data, err := os.ReadFile(repo)
		if err != nil {
			t.Fatal(err)
		}
		if status == "1" && string(data) != original {
			t.Fatalf("rollback lost original: %s", data)
		}
		if status == "0" && (strings.Count(string(data), "/10-stream/") != 3 || !strings.Contains(string(data), "metalink=keep") || !strings.Contains(string(data), "gpgcheck=1")) {
			t.Fatalf("incorrect repo: %s", data)
		}
	}
}
