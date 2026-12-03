package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/profile"
	"github.com/Khaymah/vpswatch/internal/update"
)

const releaseBase = "https://github.com/Khaymah/vpswatch/releases"

type sshFunc func(ctx context.Context, interactive bool, stdin io.Reader, args ...string) (string, error)

type wizard struct {
	in        *bufio.Reader
	out       io.Writer
	ssh       sshFunc
	keygen    func(ctx context.Context, path string) error
	installer func(ctx context.Context, tag string) ([]byte, error)
	home      string
	exe       string
	goos      string
	version   string
}

func (w *wizard) say(format string, args ...any) { _, _ = fmt.Fprintf(w.out, format+"\n", args...) }

func (w *wizard) ask(question, def string) string {
	if def != "" {
		_, _ = fmt.Fprintf(w.out, "%s [%s]: ", question, def)
	} else {
		_, _ = fmt.Fprintf(w.out, "%s: ", question)
	}
	line, _ := w.in.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func (w *wizard) yes(question string, def bool) bool {
	d := "Y/n"
	if !def {
		d = "y/N"
	}
	switch strings.ToLower(w.ask(question+" ("+d+")", "")) {
	case "":
		return def
	case "y", "yes":
		return true
	}
	return false
}

func baseSSHArgs(s profile.Server) []string {
	return append(s.SSHArgs(), "-o", "ConnectTimeout=15")
}

func (w *wizard) keyWorks(ctx context.Context, s profile.Server) bool {
	args := append(baseSSHArgs(s), "-o", "BatchMode=yes", "--", s.Target(), "true")
	_, err := w.ssh(ctx, false, nil, args...)
	return err == nil
}

func (w *wizard) publicKey(ctx context.Context) (string, error) {
	dir := filepath.Join(w.home, ".ssh")
	for _, name := range []string{"id_ed25519.pub", "id_ecdsa.pub", "id_rsa.pub"} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			return strings.TrimSpace(string(b)), nil
		}
	}
	w.say("No SSH key on this computer yet. Creating one. It stays on this computer and has no passphrase, so anyone who can use this computer account can reach the server.")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := w.keygen(ctx, filepath.Join(dir, "id_ed25519")); err != nil {
		return "", fmt.Errorf("could not create an SSH key: %w", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "id_ed25519.pub"))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

const addKeyScript = `umask 077; mkdir -p ~/.ssh; f=~/.ssh/authorized_keys; k=$(cat); grep -qxF "$k" "$f" 2>/dev/null || { [ ! -s "$f" ] || [ -z "$(tail -c1 "$f")" ] || echo >>"$f"; echo "$k" >>"$f"; }`

func (w *wizard) installKey(ctx context.Context, s profile.Server) error {
	pub, err := w.publicKey(ctx)
	if err != nil {
		return err
	}
	w.say("If this is the first connection, SSH shows the server's fingerprint and asks you to confirm it.")
	w.say("Compare it with the one your hosting provider shows for this server, then type yes.")
	w.say("After that, type the server password once so this computer can connect without it next time.")
	args := append(baseSSHArgs(s), "-o", "PreferredAuthentications=publickey,password,keyboard-interactive", "--", s.Target(), addKeyScript)
	if _, err := w.ssh(ctx, true, strings.NewReader(pub+"\n"), args...); err != nil {
		return fmt.Errorf("could not log in to the server: %w", err)
	}
	if !w.keyWorks(ctx, s) {
		return errors.New("the key was added but the server still refuses it; check that key login is allowed on the server")
	}
	return nil
}

const (
	installerAsset = "install.sh"
	uploadScript   = `umask 077; t=$(mktemp) && cat >"$t" && echo "$t"`
)

var remoteTemp = regexp.MustCompile(`^/[A-Za-z0-9._/-]{1,200}$`)

func signedInstaller(ctx context.Context, tag string) ([]byte, error) {
	base := releaseBase + "/latest/download/"
	if _, ok := update.ParseVersion(tag); ok {
		base = releaseBase + "/download/" + tag + "/"
	}
	rel := update.Release{Tag: tag}
	for _, name := range []string{installerAsset, update.ChecksumsAsset, update.SigAsset} {
		rel.Assets = append(rel.Assets, update.Asset{Name: name, URL: base + name})
	}
	trusted, err := update.ParseTrustedKeys(update.TrustedKeys)
	if err != nil {
		return nil, err
	}
	return update.Updater{Client: update.SafeClient(time.Minute), Trusted: trusted}.SignedAsset(ctx, rel, installerAsset)
}

func runInstaller(path, tag string) string {
	args := ""
	if _, ok := update.ParseVersion(tag); ok {
		args = " --version " + tag
	}
	return `if [ "$(id -u)" = 0 ]; then sh ` + path + args + `; else sudo sh ` + path + args + `; fi; rc=$?; rm -f ` + path + `; exit $rc`
}

func (w *wizard) ensureServer(ctx context.Context, s profile.Server) error {
	out, err := w.ssh(ctx, false, nil, append(baseSSHArgs(s), "-o", "BatchMode=yes", "--", s.Target(), "vpswatch version 2>/dev/null || true")...)
	if err != nil {
		return fmt.Errorf("could not reach the server: %w", err)
	}
	have := strings.TrimSpace(out)
	if have != "" && have == w.version {
		w.say("vpswatch %s is already on the server.", have)
		return nil
	}
	if have == "" {
		w.say("Installing vpswatch on the server. It may ask for your sudo password.")
	} else {
		w.say("Server has %s, this computer has %s. Updating the server.", have, w.version)
	}
	script, err := w.installer(ctx, w.version)
	if err != nil {
		return fmt.Errorf("could not get a signed installer, nothing was run on the server: %w", err)
	}
	out, err = w.ssh(ctx, false, bytes.NewReader(script), append(baseSSHArgs(s), "-o", "BatchMode=yes", "--", s.Target(), uploadScript)...)
	if err != nil {
		return fmt.Errorf("could not copy the installer to the server: %w", err)
	}
	path := strings.TrimSpace(out)
	if !remoteTemp.MatchString(path) {
		return errors.New("could not copy the installer to the server: unexpected reply")
	}
	if _, err := w.ssh(ctx, true, nil, append(baseSSHArgs(s), "-t", "--", s.Target(), runInstaller(path, w.version))...); err != nil {
		return fmt.Errorf("the installer on the server failed: %w", err)
	}
	return nil
}

func shortcutSafe(goos, exe string) bool {
	bad := "\"%$`\r\n"
	if goos != "windows" {
		bad += `\`
	}
	return !strings.ContainsAny(exe, bad)
}

func shortcutFile(goos, home, exe, name string) (path string, content string, mode os.FileMode) {
	desktop := filepath.Join(home, "Desktop")
	switch goos {
	case "windows":
		if fi, err := os.Stat(filepath.Join(home, "OneDrive", "Desktop")); err == nil && fi.IsDir() {
			desktop = filepath.Join(home, "OneDrive", "Desktop")
		}
		return filepath.Join(desktop, "vpswatch "+name+".cmd"), "@echo off\r\n\"" + exe + "\" open " + name + "\r\n", 0o644
	case "darwin":
		return filepath.Join(desktop, "vpswatch "+name+".command"), "#!/bin/sh\nexec \"" + exe + "\" open " + name + "\n", 0o755
	}
	return filepath.Join(desktop, "vpswatch-"+name+".desktop"), "[Desktop Entry]\nType=Application\nName=vpswatch " + name + "\nExec=\"" + exe + "\" open " + name + "\nTerminal=true\n", 0o755
}

func (w *wizard) shortcut(name string) {
	if !shortcutSafe(w.goos, w.exe) {
		w.say("No shortcut: the path of vpswatch on this computer has characters a shortcut cannot hold.")
		return
	}
	path, content, mode := shortcutFile(w.goos, w.home, w.exe, name)
	if fi, err := os.Stat(filepath.Dir(path)); err != nil || !fi.IsDir() {
		return
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		w.say("Could not create the desktop shortcut: %v", err)
		return
	}
	w.say("Shortcut created: %s", path)
}

func (w *wizard) askServer(book profile.Book) (profile.Server, error) {
	for attempt := 0; attempt < 3; attempt++ {
		host := w.ask("Server address (IP or domain)", "")
		user, rest, hasUser := strings.Cut(host, "@")
		if hasUser {
			host = rest
		} else {
			user = w.ask("SSH user", "root")
		}
		port, err := strconv.Atoi(w.ask("SSH port", "22"))
		if err != nil {
			port = -1
		}
		s := profile.Server{Host: host, User: user, Port: port, Stdio: w.goos == "windows"}
		s.Name = profile.NameFor(host)
		if _, taken := book.Get(s.Name); taken || s.Validate() != nil {
			s.Name = w.ask("A short name for this server", s.Name)
		}
		if err := s.Validate(); err != nil {
			w.say("That does not look right: %v", err)
			continue
		}
		return s, nil
	}
	return profile.Server{}, errors.New("setup: no valid server after three tries")
}

func (w *wizard) run(ctx context.Context, bookPath string) (profile.Server, error) {
	book, err := profile.Load(bookPath)
	if err != nil {
		return profile.Server{}, err
	}
	w.say("vpswatch setup: three questions, then your dashboard opens.\n")
	s, err := w.askServer(book)
	if err != nil {
		return s, err
	}
	w.say("\nConnecting to %s ...", s.Target())
	if !w.keyWorks(ctx, s) {
		if err := w.installKey(ctx, s); err != nil {
			return s, err
		}
	}
	w.say("Connected.")
	if err := w.ensureServer(ctx, s); err != nil {
		return s, err
	}
	if err := book.Put(s); err != nil {
		return s, err
	}
	if w.yes("Make this the default server", book.Default == s.Name || len(book.Servers) == 1) {
		book.Default = s.Name
	}
	if err := book.Save(bookPath); err != nil {
		return s, err
	}
	if w.yes("Create a desktop shortcut", true) {
		w.shortcut(s.Name)
	}
	w.say("\nDone. From now on, run:  vpswatch")
	return s, nil
}

func realSSH(ctx context.Context, interactive bool, stdin io.Reader, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Stdin = stdin
	if interactive {
		if stdin == nil {
			cmd.Stdin = os.Stdin
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return "", cmd.Run()
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	out, _ := io.ReadAll(io.LimitReader(pipe, maxSSHOutput+1))
	if len(out) > maxSSHOutput {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "", errors.New("the server sent too much data")
	}
	return string(out), cmd.Wait()
}

const maxSSHOutput = 4 << 20

func realKeygen(ctx context.Context, path string) error {
	cmd := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "vpswatch", "-f", path)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdSetup(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	noOpen := fs.Bool("no-open", false, "do not open the dashboard at the end")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := exec.LookPath("ssh"); err != nil {
		return errors.New("setup: the ssh command is missing. On Windows: Settings > Apps > Optional features > OpenSSH Client")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bookPath, err := profile.DefaultPath()
	if err != nil {
		return err
	}
	w := &wizard{in: bufio.NewReader(os.Stdin), out: os.Stdout, ssh: realSSH, keygen: realKeygen, installer: signedInstaller, home: home, exe: exe, goos: runtime.GOOS, version: version}
	s, err := w.run(ctx, bookPath)
	if err != nil {
		return err
	}
	if *noOpen {
		return nil
	}
	return openServer(ctx, s, nil, false)
}

func cmdServers(_ context.Context, args []string) error {
	bookPath, err := profile.DefaultPath()
	if err != nil {
		return err
	}
	book, err := profile.Load(bookPath)
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0 || args[0] == "list":
		if len(book.Servers) == 0 {
			fmt.Println("no servers yet. Run: vpswatch setup")
			return nil
		}
		for _, s := range book.Servers {
			mark := " "
			if s.Name == book.Default {
				mark = "*"
			}
			fmt.Printf("%s %-20s %s\n", mark, s.Name, s.Target())
		}
		return nil
	case len(args) == 2 && args[0] == "remove":
		if err := book.Remove(args[1]); err != nil {
			return err
		}
	case len(args) == 2 && args[0] == "default":
		if err := book.SetDefault(args[1]); err != nil {
			return err
		}
	case (len(args) == 3 || len(args) == 4) && args[0] == "cost":
		s, ok := book.Get(args[1])
		if !ok {
			return profile.ErrNoSuc
		}
		amount, err := strconv.ParseFloat(args[2], 64)
		if err != nil {
			return errors.New("servers cost: the amount must be a number, for example: vpswatch servers cost mail 12.5 USD")
		}
		s.MonthlyCost, s.Currency = amount, "USD"
		if len(args) == 4 {
			s.Currency = strings.ToUpper(args[3])
		}
		if err := book.Put(s); err != nil {
			return err
		}
	default:
		return errors.New("usage: vpswatch servers [list | remove NAME | default NAME | cost NAME AMOUNT [CURRENCY]]")
	}
	return book.Save(bookPath)
}
