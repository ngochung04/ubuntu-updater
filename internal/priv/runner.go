package priv

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"ubuntu-updater/internal/model"
)

const SafeAptPath = "/usr/local/sbin/safe-apt"

var (
	// Matches exact DENY list from /usr/local/sbin/safe-apt.
	SafeAptDenyRegex = regexp.MustCompile(`^(network-manager|networkd|netplan|sssd|freeipa|ipa-|polkit|openssh|sudo|systemd|ufw|iptables|nftables|hostapd|dnsmasq|openvpn|wireguard|wpasupplicant|krb5|libpam|linux-|ubuntu-desktop|ubuntu-minimal|gdm3|gnome-shell|ansible|chrony)`)
	SafeAptPkgRegex  = regexp.MustCompile(`^[a-z0-9][a-z0-9.+:-]*$`)
)

func HasSafeApt() bool {
	return HasSafeAptAt(SafeAptPath)
}

func HasSafeAptAt(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

func IsSafeAptDenied(pkg string) bool {
	return SafeAptDenyRegex.MatchString(pkg)
}

func IsValidSafeAptPkg(pkg string) bool {
	return SafeAptPkgRegex.MatchString(pkg)
}

// ShellQuote safely single-quotes a string for POSIX sh/bash.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// BuildBatchScript wraps shell commands in a fail-fast bash script.
func BuildBatchScript(commands []string) string {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -euo pipefail\n")
	for _, c := range commands {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		b.WriteString(c)
		b.WriteByte('\n')
	}
	return b.String()
}

// StreamExec executes name(args...) streaming merged stdout+stderr line-by-line
// to logFn. If stdin != "", it is written to the process stdin (never logged).
func StreamExec(ctx context.Context, logFn model.LogFunc, dir, stdin, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}

	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return err
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 4096), 256*1024)
		for sc.Scan() {
			line := cleanLine(sc.Text())
			if line != "" && logFn != nil {
				logFn(line)
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()

	waitErr := cmd.Wait()
	_ = pw.Close()
	wg.Wait()
	_ = pr.Close()
	return waitErr
}

func cleanLine(s string) string {
	if idx := strings.LastIndex(s, "\r"); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.TrimRight(s, " \t")
}

// RunSafeApt executes `/usr/local/sbin/safe-apt <args...>` via sudo.
// It tries non-interactive `sudo -n` first; if a password is required, it invokes
// askPass and re-runs with `sudo -S -p ""` piping the password via stdin.
func RunSafeApt(ctx context.Context, askPass model.PasswordProvider, logFn model.LogFunc, args ...string) error {
	return RunSafeAptAt(ctx, SafeAptPath, askPass, logFn, args...)
}

func RunSafeAptAt(ctx context.Context, safeAptPath string, askPass model.PasswordProvider, logFn model.LogFunc, args ...string) error {
	if logFn != nil {
		logFn(fmt.Sprintf("$ sudo safe-apt %s", strings.Join(args, " ")))
	}
	fullArgs := append([]string{"-n", safeAptPath}, args...)
	var outBuf bytes.Buffer
	err := StreamExec(ctx, func(line string) {
		outBuf.WriteString(line)
		outBuf.WriteByte('\n')
		if !isSudoPasswordPromptError(line) && logFn != nil {
			logFn(line)
		}
	}, "", "", "sudo", fullArgs...)
	if err == nil {
		return nil
	}
	if !isSudoPasswordPromptError(outBuf.String()) {
		return err
	}
	if askPass == nil {
		return errors.New("cần mật khẩu sudo để chạy safe-apt")
	}
	pass, ok := askPass()
	if !ok || pass == "" {
		return errors.New("đã hủy nhập mật khẩu sudo")
	}
	sudoSArgs := append([]string{"-S", "-p", "", safeAptPath}, args...)
	return StreamExec(ctx, logFn, "", pass+"\n", "sudo", sudoSArgs...)
}

func isSudoPasswordPromptError(out string) bool {
	low := strings.ToLower(out)
	return strings.Contains(low, "password is required") ||
		strings.Contains(low, "terminal is required") ||
		strings.Contains(low, "no tty present")
}

// RunPkexecBatch runs one or more shell commands inside a single pkexec elevation.
func RunPkexecBatch(ctx context.Context, logFn model.LogFunc, commands []string) error {
	if len(commands) == 0 {
		return nil
	}
	f, err := os.CreateTemp("", "ubuntu-updater-root-*.sh")
	if err != nil {
		return err
	}
	scriptPath := f.Name()
	defer os.Remove(scriptPath)

	if _, err := f.WriteString(BuildBatchScript(commands)); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0o700); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if logFn != nil {
		logFn("$ pkexec /bin/bash (batch quyền quản trị)")
	}
	return StreamExec(ctx, logFn, "", "", "pkexec", "/bin/bash", scriptPath)
}
