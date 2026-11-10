package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/spec"
)

var doctorCmd = &command{
	name:    "doctor",
	summary: "Checks the toolchain, your identity and the repo",
	run:     runDoctor,
}

func runDoctor(c *Ctx, _ *flag.FlagSet, _ []string) error {
	type check struct {
		Name   string `json:"check"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	}
	var checks []check
	add := func(name, status, detail string) { checks = append(checks, check{name, status, detail}) }

	root, rootErr := c.Root()
	var repo *spec.Repo
	if rootErr != nil {
		add("repo", "fail", rootErr.Error())
	} else {
		add("repo", "ok", root)
		r, err := spec.Load(root)
		var ps spec.Problems
		switch {
		case errors.As(err, &ps):
			add("specs", "fail", plural(len(ps), "problem", "problems")+", run `cclan check`")
		case err != nil:
			add("specs", "fail", err.Error())
		default:
			repo = r
			add("specs", "ok", fmt.Sprintf("%s, %s", r.Federation.Name, plural(len(r.Cities), "city", "cities")))
			if _, states, err := compiled(root, r); err == nil {
				if anyChanged(states) {
					add("generated", "stale", "run `cclan gen --write`")
				} else {
					add("generated", "ok", "cclan/ matches the specs")
				}
			}
		}
	}

	if _, err := c.Runner.LookPath("nix"); err != nil {
		add("nix", "fail", "install Nix: https://nixos.org/download")
	} else if out, err := c.Runner.Output(c.Context, clan.Cmd{Name: "nix", Args: []string{"--version"}}); err == nil {
		add("nix", "ok", strings.TrimSpace(string(out)))
	} else {
		add("nix", "warn", err.Error())
	}
	if _, err := c.Runner.LookPath(clan.Bin()); err != nil {
		add("clan", "fail", "not on PATH, run `nix develop` in the federation repo")
	} else {
		add("clan", "ok", clan.Bin())
	}
	if _, err := c.Runner.LookPath("git"); err != nil {
		add("git", "fail", "clan keeps vars in git; install git")
	} else if root != "" {
		if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
			add("git", "warn", "the repo is not a git repository yet: git init && git add -A")
		} else {
			add("git", "ok", "repository found")
		}
	}

	key := defaultKey(c.Home)
	switch {
	case key == "":
		add("ssh key", "warn", "no ~/.ssh/id_ed25519.pub; operators and stewards are identified by their ssh key")
	case repo != nil:
		if who := whoIs(repo, key); who != "" {
			add("ssh key", "ok", "~/.ssh/id_ed25519.pub is "+who)
		} else {
			add("ssh key", "warn", "~/.ssh/id_ed25519.pub is not an operator or steward here")
		}
	default:
		add("ssh key", "ok", "~/.ssh/id_ed25519.pub")
	}

	if repo == nil || repo.Federation.Secrets.Store == "age" {
		switch env, keyPath := clan.AgeIdentityEnv(c.Home); {
		case os.Getenv("AGE_KEY") != "" || os.Getenv("AGE_KEYFILE") != "":
			add("age identity", "ok", "from AGE_KEY / AGE_KEYFILE")
		case env != nil:
			add("age identity", "ok", keyPath+" (cclan passes it to clan as AGE_KEYFILE)")
		case keyPath == "" && hasAgeFile(c.Home):
			add("age identity", "ok", "found where clan looks")
		default:
			add("age identity", "fail", "no age identity and no ~/.ssh/id_ed25519 to use instead")
		}
	}

	if root != "" {
		flake, _ := os.ReadFile(filepath.Join(root, "flake.nix"))
		if strings.Contains(string(flake), "cclan.url") {
			add("flake", "ok", "has the cclan input")
		} else {
			add("flake", "fail", "flake.nix has no `cclan` input, the @cclan services will not resolve")
		}
		clanNix, _ := os.ReadFile(filepath.Join(root, "clan.nix"))
		if strings.Contains(string(clanNix), "cclan/clan.json") {
			add("clan.nix", "ok", "imports cclan/clan.json")
		} else {
			add("clan.nix", "fail", "clan.nix does not import cclan/clan.json")
		}
		if repo, err := c.Repo(); err == nil {
			doctorSibian(c, repo, add)
		}
	}

	failed := 0
	for _, ch := range checks {
		if ch.Status == "fail" {
			failed++
		}
	}
	if c.JSON {
		if err := c.UI.JSON(checks); err != nil {
			return err
		}
	} else {
		var rows [][]string
		for _, ch := range checks {
			rows = append(rows, []string{ch.Name, c.UI.Status(ch.Status), ch.Detail})
		}
		c.UI.Table([]string{"Check", "Status", "Detail"}, rows)
	}
	if failed > 0 {
		return exitError{code: 1}
	}
	return nil
}

func hasAgeFile(home string) bool {
	for _, p := range []string{".config/age/identities", ".config/sops/age/keys.txt", ".age/key.txt"} {
		if _, err := os.Stat(filepath.Join(home, p)); err == nil {
			return true
		}
	}
	return false
}

// whoIs names the operator or stewards that own an ssh key.
func whoIs(repo *spec.Repo, key string) string {
	blob := func(k string) string {
		f := strings.Fields(k)
		if len(f) >= 2 {
			return f[1]
		}
		return k
	}
	want := blob(key)
	var who []string
	for _, p := range repo.Federation.Operators {
		if blob(p.SSH) == want {
			who = append(who, "operator "+p.Name)
		}
	}
	for _, city := range repo.Cities {
		for _, p := range city.Stewards {
			if blob(p.SSH) == want {
				who = append(who, "steward "+p.Name+" of "+city.Name)
			}
		}
	}
	return strings.Join(who, ", ")
}

var sshCmd = &command{
	name:    "ssh",
	args:    "{city}[/{machine}]",
	summary: "Opens a shell on a machine through clan",
	about:   "A shared city opens the node it lives on; `commons/<machine>` a commons machine.",
	example: []string{"cclan ssh chiangmai", "cclan ssh tokyo", "cclan ssh commons/hub"},
	run: func(c *Ctx, _ *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return errors.New("usage: cclan ssh {city}[/{machine}]")
		}
		ownerName, machineName, _ := strings.Cut(args[0], "/")
		var owner *spec.Owner
		switch city := repo.City(ownerName); {
		case ownerName == "commons" || ownerName == repo.Federation.Name:
			owner = &repo.Federation.Commons
		case city != nil && len(city.Machines) == 0 && machineName == "" && city.Node != nil && city.Node.Host() != nil:
			// A shared city lives on a commons machine: open its node.
			return c.Runner.Run(c.Context, clan.SSH(city.Node.Host().ID))
		case city != nil:
			owner = &city.Owner
		default:
			// A full clan machine name works too: cclan ssh 4seas-pol.
			if _, m := repo.Machine(args[0]); m != nil {
				return c.Runner.Run(c.Context, clan.SSH(m.ID))
			}
			return fmt.Errorf("(%s) is neither a city nor a machine", args[0])
		}
		if machineName == "" {
			if len(owner.Machines) != 1 {
				return fmt.Errorf("(%s) has %s, name one: %s", owner.Label(), plural(len(owner.Machines), "machine", "machines"), strings.Join(machineIDs(owner), ", "))
			}
			machineName = owner.Machines[0].Name
		}
		m := owner.Machine(machineName)
		if m == nil {
			return fmt.Errorf("(%s) has no machine (%s)", owner.Label(), machineName)
		}
		return c.Runner.Run(c.Context, clan.SSH(m.ID))
	},
}

func readRepoFile(root, rel string) ([]byte, error) {
	return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
}

// doctorSibian checks what the nodes run: the flake has the sibian-os input
// and pins it, the pinned revision is one sibian-os itself has published
// (its rule: only commits on rad/main go live), and no node's log origin
// drifted from the keys clan vars hold for it (a new origin is a new log).
func doctorSibian(c *Ctx, repo *spec.Repo, add func(name, status, detail string)) {
	input := repo.Federation.Sibian.Input
	flake, _ := os.ReadFile(filepath.Join(repo.Root, "flake.nix"))
	if strings.Contains(string(flake), input+".url") {
		add("sibian-os", "ok", "flake input "+input)
	} else {
		add("sibian-os", "fail", "flake.nix has no `"+input+"` input, the nodes have nothing to run")
	}
	rev := pinnedRev(repo)
	if rev == "" {
		add("sibian pin", "warn", "flake.lock does not pin "+input+" yet: nix flake lock")
	} else {
		add("sibian pin", "ok", rev[:12])
	}
	if co := sibianCheckout(c, repo); co != "" && rev != "" {
		git := func(args ...string) error {
			_, err := c.Runner.Output(c.Context, clan.Cmd{Name: "git", Args: append([]string{"-C", co}, args...)})
			return err
		}
		switch {
		case git("cat-file", "-e", rev+"^{commit}") != nil:
			add("sibian rev", "warn", "the checkout "+co+" does not have "+rev[:12]+": git fetch there")
		case git("rev-parse", "-q", "--verify", "rad/main") != nil:
			add("sibian rev", "ok", "in "+co)
		case git("merge-base", "--is-ancestor", rev, "rad/main") != nil:
			add("sibian rev", "fail", rev[:12]+" is not on rad/main: sibian-os only goes live from commits pushed to Radicle")
		default:
			add("sibian rev", "ok", "on rad/main")
		}
	}
	for _, n := range repo.Nodes() {
		m := n.Host()
		if m == nil {
			continue
		}
		k, ok := compile.NodeKeys(repo.Root, m.ID)
		if !ok {
			continue
		}
		if origin, _, _ := strings.Cut(k.Log, "+"); origin != n.Origin {
			add("log "+n.Name, "fail", "clan vars hold the log "+origin+" but the spec says "+n.Origin+"; set log_origin back, a node's log never moves")
		}
	}
}
