package daemon

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallUserUnit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "systemctl"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(home, "links with spaces.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	if s.Platform() != "linux-systemd" {
		t.Skip("systemd not detected")
	}
	if err := s.Install(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".config/systemd/user", userUnit))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{userInstall, `"--internal-service" "` + filepath.Join(home, "links with spaces.db") + `"`, "Restart=always"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("unit missing %q:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), oldInstall) {
		t.Fatal("installed old target")
	}
}

func TestMigrateUserStartup(t *testing.T) {
	for _, action := range []string{"enable", "disable"} {
		t.Run(action, func(t *testing.T) {
			dir := t.TempDir()
			unit := filepath.Join(dir, userUnit)
			custom := "[Service]\nRestartSec=8\n\n"
			if err := os.WriteFile(unit, []byte(custom+oldInstall), 0644); err != nil {
				t.Fatal(err)
			}
			oldDir := filepath.Join(dir, "multi-user.target.wants")
			if err := os.Mkdir(oldDir, 0755); err != nil {
				t.Fatal(err)
			}
			oldLink := filepath.Join(oldDir, userUnit)
			if err := os.Symlink("../"+userUnit, oldLink); err != nil {
				t.Fatal(err)
			}
			ctl := func(args ...string) (string, error) {
				switch strings.Join(args, " ") {
				case action + " " + userUnit:
					return "", nil
				case "show --property=Wants --value default.target":
					if action == "enable" {
						return "other.service " + userUnit, nil
					}
				}
				t.Fatalf("unexpected command: %v", args)
				return "", nil
			}
			for range 2 {
				if err := configureUserStartup(dir, action == "enable", ctl); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(oldLink); !os.IsNotExist(err) {
					t.Fatalf("old link remains: %v", err)
				}
				data, err := os.ReadFile(unit)
				if err != nil || string(data) != custom+userInstall {
					t.Fatalf("unit %q: %v", data, err)
				}
			}
		})
	}
}
