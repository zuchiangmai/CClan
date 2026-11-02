package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/spec"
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

// blockNames lists an owner's blocks, apps by name.
func blockNames(o *spec.Owner) []string {
	b := o.Blocks
	var out []string
	if b.PDS != nil {
		out = append(out, "pds")
	}
	if b.Portal != nil {
		out = append(out, "portal")
	}
	if b.PLC != nil {
		out = append(out, "plc")
	}
	if b.Backup != nil && o.Kind == spec.KindCommons {
		out = append(out, "backup")
	}
	if b.Monitoring != nil {
		out = append(out, "monitoring")
	}
	if b.Mesh != nil {
		out = append(out, "mesh")
	}
	for _, a := range b.Apps {
		out = append(out, a.Name)
	}
	return out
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

// installed reports whether clan has installed the machine: clan records
// installedAt in inventory.json after `clan machines install`.
func installed(root, id string) bool {
	data, err := os.ReadFile(filepath.Join(root, "inventory.json"))
	if err != nil {
		return false
	}
	var inv struct {
		Machines map[string]struct {
			InstalledAt *int64 `json:"installedAt"`
		} `json:"machines"`
	}
	if json.Unmarshal(data, &inv) != nil {
		return false
	}
	m, ok := inv.Machines[id]
	return ok && m.InstalledAt != nil
}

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
