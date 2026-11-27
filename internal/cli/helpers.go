package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/scaffold"
	"github.com/zuchiangmai/cclan/internal/spec"
)

// selection is what a command operates on: the commons and/or some cities.
type selection struct {
	commons bool
	cities  []*spec.City
}

// owners returns the selected owners, commons first.
func (s selection) owners(repo *spec.Repo) []*spec.Owner {
	var out []*spec.Owner
	if s.commons {
		out = append(out, &repo.Federation.Commons)
	}
	for _, c := range s.cities {
		out = append(out, &c.Owner)
	}
	return out
}

// labels returns the selected owners' labels, for filtering.
func (s selection) labels() map[string]bool {
	m := map[string]bool{}
	if s.commons {
		m["commons"] = true
	}
	for _, c := range s.cities {
		m[c.Name] = true
	}
	return m
}

// selectOwners resolves arguments ("commons" or city names) to a selection.
// No arguments selects the commons and every city.
func selectOwners(repo *spec.Repo, args []string) (selection, error) {
	if len(args) == 0 {
		return selection{commons: true, cities: repo.Cities}, nil
	}
	var s selection
	seen := map[string]bool{}
	for _, a := range args {
		if seen[a] {
			continue
		}
		seen[a] = true
		if a == "commons" || a == repo.Federation.Name {
			s.commons = true
			continue
		}
		c := repo.City(a)
		if c == nil {
			return s, fmt.Errorf("(%s) is not a city here; cities: %s", a, cityNames(repo))
		}
		s.cities = append(s.cities, c)
	}
	return s, nil
}

func cityNames(repo *spec.Repo) string {
	var names []string
	for _, c := range repo.Cities {
		names = append(names, c.Name)
	}
	if len(names) == 0 {
		return "none yet, see `cclan city new -h`"
	}
	return strings.Join(names, ", ")
}

// oneCity resolves a single required city argument.
func oneCity(repo *spec.Repo, args []string, usage string) (*spec.City, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("usage: %s", usage)
	}
	c := repo.City(args[0])
	if c == nil {
		return nil, fmt.Errorf("(%s) is not a city here; cities: %s", args[0], cityNames(repo))
	}
	return c, nil
}

// fileState compares a generated file with the one on disk.
type fileState struct {
	Path   string `json:"path"`
	Status string `json:"status"` // same, changed, new
	Old    []byte `json:"-"`
	New    []byte `json:"-"`
}

// compiled compiles the repo and compares every output with the disk.
func compiled(root string, repo *spec.Repo) (*compile.Artifacts, []fileState, error) {
	a, err := compile.Compile(repo)
	if err != nil {
		return nil, nil, err
	}
	files, err := a.Files()
	if err != nil {
		return nil, nil, err
	}
	var states []fileState
	for _, p := range []string{compile.ClanFile, compile.RegistryFile, compile.DNSFile} {
		st := fileState{Path: p, New: files[p], Status: "same"}
		old, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		switch {
		case err != nil:
			st.Status = "new"
		case !bytes.Equal(old, st.New):
			st.Status = "changed"
			st.Old = old
		default:
			st.Old = old
		}
		states = append(states, st)
	}
	return a, states, nil
}

func anyChanged(states []fileState) bool {
	for _, s := range states {
		if s.Status != "same" {
			return true
		}
	}
	return false
}

func writeStates(root string, states []fileState) error {
	for _, s := range states {
		if s.Status == "same" {
			continue
		}
		if err := writeFile(root, s.Path, s.New); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(root, rel string, data []byte) error {
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

// installed reports whether clan has installed the machine.
func installed(root, id string) bool { return compile.Installed(root, id) }

// hasHardware reports whether clan knows the machine's hardware.
func hasHardware(root, id string) bool {
	for _, f := range []string{"facter.json", "hardware-configuration.nix"} {
		if _, err := os.Stat(filepath.Join(root, "machines", id, f)); err == nil {
			return true
		}
	}
	return false
}

// hasDisk reports whether clan has a disk layout for the machine.
func hasDisk(root, id string) bool {
	_, err := os.Stat(filepath.Join(root, "machines", id, "disko.nix"))
	return err == nil
}

// readKey returns an ssh public key given inline or as a path to a .pub file.
func readKey(home, v string) (string, error) {
	if strings.HasPrefix(v, "ssh-") || strings.HasPrefix(v, "ecdsa-") || strings.HasPrefix(v, "sk-") {
		return strings.TrimSpace(v), nil
	}
	p := v
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home, p[2:])
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("ssh key: %w", err)
	}
	line := strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0])
	if !strings.HasPrefix(line, "ssh-") && !strings.HasPrefix(line, "ecdsa-") && !strings.HasPrefix(line, "sk-") {
		return "", fmt.Errorf("%s is not an ssh public key", v)
	}
	return line, nil
}

// defaultKey is the user's ed25519 public key, if there is one.
func defaultKey(home string) string {
	k, err := readKey(home, filepath.Join(home, ".ssh", "id_ed25519.pub"))
	if err != nil {
		return ""
	}
	return k
}

// sanitize turns a user name into a spec name.
func sanitize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == ' ':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "me"
	}
	return out
}

func sortedMachines(owners []*spec.Owner) []*spec.Machine {
	var out []*spec.Machine
	for _, o := range owners {
		out = append(out, o.Machines...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func machineIDs(o *spec.Owner) []string {
	out := []string{}
	for _, m := range o.Machines {
		out = append(out, m.ID)
	}
	return out
}

// sshTarget is the destination plain ssh understands for a machine; a port
// other than 22 goes into ssh's -p by way of the ssh:// form.
func sshTarget(m *spec.Machine) string {
	if m.Port != 0 && m.Port != 22 {
		return fmt.Sprintf("ssh://%s@%s:%d", m.User, m.Host, m.Port)
	}
	return m.User + "@" + m.Host
}

// tomlList renders strings as a TOML array.
func tomlList(items []string) string {
	var parts []string
	for _, s := range items {
		parts = append(parts, scaffold.Quote(s))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// setTableKey sets key = value inside [table] of a TOML file, keeping every
// other line as it was: an existing assignment is replaced (a commented-out
// one too), otherwise the key goes after the table's last assignment.
func setTableKey(data []byte, table, key, value string) []byte {
	lines := strings.Split(string(data), "\n")
	start, end := -1, len(lines)
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if start < 0 {
			if t == "["+table+"]" {
				start = i
			}
			continue
		}
		if strings.HasPrefix(t, "[") {
			end = i
			break
		}
	}
	line := key + " = " + value
	if start < 0 {
		return []byte(strings.TrimRight(string(data), "\n") + "\n\n[" + table + "]\n" + line + "\n")
	}
	isKey := func(l string) bool {
		k, _, ok := strings.Cut(strings.TrimSpace(l), "=")
		return ok && strings.TrimSpace(k) == key
	}
	last, commented := start, -1
	for i := start + 1; i < end; i++ {
		t := strings.TrimSpace(lines[i])
		switch {
		case isKey(lines[i]):
			stop := i
			if strings.Contains(t, "[") && !strings.Contains(t, "]") {
				for stop < end-1 && !strings.Contains(lines[stop], "]") {
					stop++
				}
			}
			out := append(append(append([]string{}, lines[:i]...), line), lines[stop+1:]...)
			return []byte(strings.Join(out, "\n"))
		case strings.HasPrefix(t, "#") && commented < 0 && isKey(strings.TrimLeft(strings.TrimPrefix(t, "#"), " ")):
			commented = i
		case t != "" && !strings.HasPrefix(t, "#"):
			last = i
		}
	}
	if commented >= 0 {
		lines[commented] = line
		return []byte(strings.Join(lines, "\n"))
	}
	out := append(append(append([]string{}, lines[:last+1]...), line), lines[last+1:]...)
	return []byte(strings.Join(out, "\n"))
}
