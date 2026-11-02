// Package clan is how cclan hands work to clan. cclan never connects to a
// machine, encrypts a secret or switches a system itself: every such step is
// a `clan` command, printed before it runs so the user can always see (and
// repeat) exactly what happened.
package clan

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Cmd is one command line.
type Cmd struct {
	Name string
	Args []string
	Env  []string // extra KEY=VALUE pairs
	Why  string   // shown next to the command in plans
}

// String renders the command for display, quoting where a shell would need it.
func (c Cmd) String() string {
	parts := []string{c.Name}
	for _, a := range c.Args {
		parts = append(parts, quote(a))
	}
	return strings.Join(parts, " ")
}

func quote(s string) string {
	if s == "" {
		return "''"
	}
	if strings.ContainsAny(s, " \t\n\"'`$\\*?[]{}()<>|&;#~") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

// Runner executes commands.
type Runner interface {
	// Run executes cmd with the terminal attached.
	Run(ctx context.Context, cmd Cmd) error
	// Output executes cmd and returns its standard output.
	Output(ctx context.Context, cmd Cmd) ([]byte, error)
	// LookPath reports whether a program can be found.
	LookPath(name string) (string, error)
}

// Exec runs commands for real, in Dir.
type Exec struct {
	Dir    string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func (e *Exec) command(ctx context.Context, c Cmd) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = e.Dir
	cmd.Env = append(os.Environ(), c.Env...)
	return cmd
}

// Run implements Runner.
func (e *Exec) Run(ctx context.Context, c Cmd) error {
	cmd := e.command(ctx, c)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = e.Stdin, e.Stdout, e.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", c.String(), err)
	}
	return nil
}

// Output implements Runner.
func (e *Exec) Output(ctx context.Context, c Cmd) ([]byte, error) {
	cmd := e.command(ctx, c)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("%s: %s", c.String(), msg)
	}
	return out, nil
}

// LookPath implements Runner.
func (e *Exec) LookPath(name string) (string, error) { return exec.LookPath(name) }

// Bin is the clan executable; CCLAN_CLAN overrides it (tests, wrappers).
func Bin() string {
	if b := os.Getenv("CCLAN_CLAN"); b != "" {
		return b
	}
	return "clan"
}

// The commands cclan composes. Each mirrors the clan CLI reference.

// VarsGenerate creates the vars that are missing on the given machines.
func VarsGenerate(machines []string) Cmd {
	return Cmd{Name: Bin(), Args: append([]string{"vars", "generate"}, machines...), Why: "create missing secrets"}
}

// Update builds and switches the given machines.
func Update(machines []string) Cmd {
	return Cmd{Name: Bin(), Args: append([]string{"machines", "update"}, machines...), Why: "build and switch"}
}

// InitHardware records the hardware of a machine reachable at target.
func InitHardware(machine, target string) Cmd {
	return Cmd{Name: Bin(), Args: []string{"machines", "init-hardware-config", machine, "--target-host", target}, Why: "detect hardware"}
}

// ApplyDisk writes a single-disk layout for machine.
func ApplyDisk(machine, disk string) Cmd {
	return Cmd{Name: Bin(), Args: []string{"templates", "apply", "disk", "ext4-single-disk", machine, "--set", "mainDisk", disk}, Why: "partition plan"}
}

// Install wipes target and installs machine on it.
func Install(machine, target string) Cmd {
	return Cmd{Name: Bin(), Args: []string{"machines", "install", machine, "--target-host", target, "--yes"}, Why: "install NixOS (wipes the disk)"}
}

// BackupsCreate takes a backup of machine now.
func BackupsCreate(machine string) Cmd {
	return Cmd{Name: Bin(), Args: []string{"backups", "create", machine}, Why: "final backup"}
}

// VarsGet reads one var.
func VarsGet(machine, generator, file string) Cmd {
	return Cmd{Name: Bin(), Args: []string{"vars", "get", machine, generator + "/" + file}}
}

// SSH opens a shell on machine.
func SSH(machine string) Cmd {
	return Cmd{Name: Bin(), Args: []string{"ssh", machine}}
}

// AgeIdentityEnv returns AGE_KEYFILE pointing at the user's ssh key when no
// age identity is configured anywhere clan looks, so that the ssh key that
// opens the machines also decrypts their secrets. It returns nil otherwise.
func AgeIdentityEnv(home string) ([]string, string) {
	if os.Getenv("AGE_KEY") != "" || os.Getenv("AGE_KEYFILE") != "" {
		return nil, ""
	}
	for _, p := range []string{
		".config/age/identities",
		".config/sops/age/keys.txt",
		".age/key.txt",
	} {
		if _, err := os.Stat(filepath.Join(home, p)); err == nil {
			return nil, ""
		}
	}
	key := filepath.Join(home, ".ssh", "id_ed25519")
	if _, err := os.Stat(key); err != nil {
		return nil, ""
	}
	return []string{"AGE_KEYFILE=" + key}, key
}

// Recorder is a Runner for tests: it records commands and answers Output
// from a table keyed by the command string.
type Recorder struct {
	Ran     []string
	Outputs map[string]string
	Fail    map[string]error
	Missing map[string]bool
}

// Run implements Runner.
func (r *Recorder) Run(_ context.Context, c Cmd) error {
	r.Ran = append(r.Ran, c.String())
	return r.Fail[c.String()]
}

// Output implements Runner.
func (r *Recorder) Output(_ context.Context, c Cmd) ([]byte, error) {
	r.Ran = append(r.Ran, c.String())
	if err := r.Fail[c.String()]; err != nil {
		return nil, err
	}
	return []byte(r.Outputs[c.String()]), nil
}

// LookPath implements Runner.
func (r *Recorder) LookPath(name string) (string, error) {
	if r.Missing[name] {
		return "", exec.ErrNotFound
	}
	return "/usr/bin/" + name, nil
}
