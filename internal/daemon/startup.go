package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
)

// LegacyServiceActive checks the system manager, never the user manager.
func LegacyServiceActive() bool {
	for _, state := range []string{"is-active", "is-enabled"} {
		if exec.Command("systemctl", state, "sho-rt.service").Run() == nil {
			return true
		}
	}
	return false
}

// SetupCommand delegates authentication to sudo on the controlling terminal.
// No password is read or retained by the application.
func SetupCommand(action string) (*exec.Cmd, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("this setup action requires Linux with systemd")
	}
	if os.Geteuid() == 0 {
		return nil, fmt.Errorf("run sho-rt as your normal user, not root")
	}
	switch action {
	case "enable boot startup":
		u, err := user.Current()
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(u.Username, "-") {
			return nil, fmt.Errorf("invalid username")
		}
		// Avoid asking for administrator access when lingering is already enabled.
		if lingerEnabled(u.Uid) {
			return lingerCommand(u.Uid), nil
		}
		return exec.Command("sudo", "--", "loginctl", "enable-linger", u.Username), nil
	case "disable legacy service":
		return exec.Command("sudo", "--", "systemctl", "disable", "--now", "sho-rt.service"), nil
	default:
		return nil, fmt.Errorf("unknown setup action")
	}
}

func lingerCommand(uid string) *exec.Cmd {
	return exec.Command("loginctl", "show-user", uid, "--property=Linger", "--value")
}

func lingerEnabled(uid string) bool {
	out, err := lingerCommand(uid).Output()
	return err == nil && strings.TrimSpace(string(out)) == "yes"
}

func EnableBootService() error {
	if !lingerEnabled(fmt.Sprint(os.Getuid())) {
		return fmt.Errorf("cannot verify lingering is enabled; boot startup is not ready")
	}
	return setUserStartup(true)
}
