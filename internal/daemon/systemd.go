package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const userUnit = "sho-rt.service"
const oldInstall = "[Install]\nWantedBy=multi-user.target\n"
const userInstall = "[Install]\nWantedBy=default.target\n"

// Match the kardianos/service systemd template for the options we use,
// retaining its executable and argument escaping and restart policy.
const userSystemdScript = `[Unit]
Description={{Description}}
ConditionFileIsExecutable={{Path | cmdEscape}}

[Service]
StartLimitInterval=5
StartLimitBurst=10
ExecStart={{Path | cmdEscape}}{{range Arguments}} {{. | cmd}}{{end}}
Restart={{Restart}}
RestartSec=120
EnvironmentFile=-/etc/sysconfig/{{Name}}

` + userInstall

func userSystemctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("systemctl --user %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

func setUserStartup(auto bool) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("run daemon controls as your normal user, not root")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err := configureUserStartup(filepath.Join(home, ".config/systemd/user"), auto, userSystemctl); err != nil {
		return fmt.Errorf("configure user startup: %w", err)
	}
	return nil
}

func configureUserStartup(dir string, auto bool, ctl func(...string) (string, error)) error {
	path := filepath.Join(dir, userUnit)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to modify non-regular unit %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	unit := string(data)
	// Only replace the known install stanza. Leave other directives and drop-ins intact.
	switch {
	case strings.Count(unit, "[Install]") != 1:
		return fmt.Errorf("unexpected install section in %s; review it manually", path)
	case strings.HasSuffix(unit, oldInstall):
		f, err := os.CreateTemp(dir, ".sho-rt-unit-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		err = f.Chmod(info.Mode().Perm())
		if err == nil {
			_, err = f.WriteString(strings.TrimSuffix(unit, oldInstall) + userInstall)
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if err := os.Rename(f.Name(), path); err != nil {
			return err
		}
	case strings.HasSuffix(unit, userInstall):
	default:
		return fmt.Errorf("unexpected install section in %s; review it manually", path)
	}
	oldLink := filepath.Join(dir, "multi-user.target.wants", userUnit)
	if target, err := os.Readlink(oldLink); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(oldLink), target)
		}
		if filepath.Clean(target) != path {
			return fmt.Errorf("unexpected enablement link %s", oldLink)
		}
		if err := os.Remove(oldLink); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	action := "disable"
	if auto {
		action = "enable"
	}
	if _, err := ctl(action, userUnit); err != nil {
		return err
	}
	// enable/disable reloads the manager. Verify the effective target wiring,
	// not just whether systemctl considers the unit enabled somewhere.
	if auto {
		out, err := ctl("show", "--property=Wants", "--value", "default.target")
		if err != nil {
			return err
		}
		for _, name := range strings.Fields(out) {
			if name == userUnit {
				return nil
			}
		}
		return fmt.Errorf("default.target does not want %s", userUnit)
	}
	return nil
}
