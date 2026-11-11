package cli

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/spec"
)

var nodeCmd = &command{
	name:    "node",
	summary: "Inspect the sibian nodes and move existing ones in",
	about: "A node is one serve.py: a shared node ([nodes.<name>] in cclan.toml) hosts many\n" +
		"cities on their own domains, a dedicated node ([node] in a city file) one. Every\n" +
		"node keeps a transparency log and cosigns every other node's.",
	subs: []*command{nodeLsCmd, nodeShowCmd, nodeImportCmd},
}

var nodeLsCmd = &command{
	name:    "ls",
	summary: "Lists nodes and peers: domain, machine, cities, log keys",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		reg := compile.BuildRegistry(repo)
		if c.JSON {
			return c.UI.JSON(map[string]any{"nodes": reg.Nodes, "peers": reg.Peers})
		}
		if len(reg.Nodes) == 0 && len(reg.Peers) == 0 {
			c.UI.Println("no nodes yet: declare [nodes.<name>] in cclan.toml, or a dedicated city")
			return nil
		}
		u := c.UI
		var rows [][]string
		for _, rn := range reg.Nodes {
			n := repo.Node(rn.Name)
			machine := "-"
			if m := n.Host(); m != nil {
				machine = m.ID
			}
			cities := fmt.Sprint(len(rn.Cities))
			if n.Capacity > 0 {
				cities += "/" + fmt.Sprint(n.Capacity)
			}
			keys := u.Status("pending")
			if rn.Log != "" {
				keys = keyID(rn.Log)
			}
			rows = append(rows, []string{rn.Name, rn.Hosting, rn.URL, machine, dash(rn.Region), cities, keys})
		}
		for _, p := range reg.Peers {
			rows = append(rows, []string{p.Name, "peer", p.URL, "-", "-", "-", keyID(p.Log)})
		}
		u.Table([]string{"Name", "Hosting", "URL", "Machine", "Region", "Cities", "Log key"}, rows)
		return nil
	},
}

// keyID is the short id in a vkey, "<name>+<id>+<key>".
func keyID(vkey string) string {
	parts := strings.SplitN(vkey, "+", 3)
	if len(parts) < 3 {
		return "-"
	}
	return parts[1]
}

var nodeShowCmd = &command{
	name:    "show",
	args:    "{node}",
	summary: "Shows one node: what its hub-data will say, and whom it cosigns",
	run: func(c *Ctx, _ *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return errors.New("usage: cclan node show {node}")
		}
		n := repo.Node(args[0])
		if n == nil {
			return fmt.Errorf("(%s) is not a node here; nodes: %s", args[0], nodeList(repo))
		}
		a, err := compile.Compile(repo)
		if err != nil {
			return err
		}
		m := n.Host()
		var settings map[string]any
		if m != nil {
			var doc map[string]any
			raw, _ := json.Marshal(a.Clan)
			_ = json.Unmarshal(raw, &doc)
			settings = obj(doc, "inventory", "instances", "cclan-sibian", "roles", "node", "machines", m.ID, "settings")
		}
		if c.JSON {
			return c.UI.JSON(settings)
		}
		u := c.UI
		u.Header("node " + n.Name)
		u.Println()
		hosting := spec.HostShared
		if !n.Shared() {
			hosting = spec.HostDedicated + " to (" + n.City.Name + ")"
		}
		kv := [][2]string{{"url", n.URL()}, {"hosting", hosting}}
		if m != nil {
			kv = append(kv, [2]string{"machine", m.ID + "  " + dash(m.Target())})
		}
		kv = append(kv, [2]string{"log origin", n.Origin})
		if m != nil {
			if k, ok := compile.NodeKeys(repo.Root, m.ID); ok {
				kv = append(kv, [2]string{"log key", k.Log}, [2]string{"witness key", k.Witness})
			} else {
				kv = append(kv, [2]string{"log key", u.Status("pending") + " (clan vars generate " + m.ID + ")"})
			}
		}
		var cities []string
		for _, city := range repo.CitiesOn(n) {
			cities = append(cities, city.Name)
		}
		kv = append(kv, [2]string{"cities", dash(strings.Join(cities, " "))})
		show := func(file, key string) {
			v, ok := settings[key]
			if !ok {
				kv = append(kv, [2]string{file, u.Dim("(none)")})
				return
			}
			switch x := v.(type) {
			case []any:
				var items []string
				for _, i := range x {
					items = append(items, fmt.Sprint(i))
				}
				if len(items) == 0 {
					kv = append(kv, [2]string{file, u.Dim("(none)")})
					return
				}
				kv = append(kv, [2]string{file, strings.Join(shortIDs(items), " ")})
			default:
				kv = append(kv, [2]string{file, fmt.Sprint(x)})
			}
		}
		show("base.txt", "base")
		show("home.txt", "home")
		show("founders.txt", "founders")
		show("reserved.txt", "reserved")
		show("blocked.txt", "blocked")
		show("ai.txt", "ai")
		show("stt.txt", "stt")
		show("pages.txt", "pages")
		if ws, ok := settings["witnesses"].([]any); ok {
			var names []string
			for _, w := range ws {
				names = append(names, fmt.Sprint(obj(w)["name"]))
			}
			kv = append(kv, [2]string{"witnesses.json", fmt.Sprintf("%v of %s", settings["quorum"], dash(strings.Join(names, " ")))})
		}
		if ws, ok := settings["watch"].([]any); ok {
			var names []string
			for _, w := range ws {
				names = append(names, fmt.Sprint(obj(w)["origin"]))
			}
			kv = append(kv, [2]string{"watch.json", dash(strings.Join(names, " "))})
		}
		kv = append(kv, [2]string{"file", n.File})
		u.KV(kv)
		return nil
	},
}

func nodeList(repo *spec.Repo) string {
	var names []string
	for _, n := range repo.Nodes() {
		names = append(names, n.Name)
	}
	if len(names) == 0 {
		return "none yet"
	}
	return strings.Join(names, ", ")
}

var nodeImportCmd = &command{
	name:    "import",
	args:    "{node}",
	summary: "Moves an existing node's hub-data, log included, onto a clan machine",
	about: "For a node that runs outside clan today (scripts/node/setup.sh on exe.dev, say):\n" +
		"its log keys go into clan vars, so the federation cosigns the log it already has,\n" +
		"then hub-data is copied over ssh while the new serve.py is stopped (the new node's\n" +
		"own hub-data is kept aside as hub-data.before-import-<time>). The node must keep\n" +
		"the old log's origin: set log_origin to it (the command tells you). Install the\n" +
		"machine first; point DNS at it afterwards, and stop the old node.",
	example: []string{"cclan node import chiangmai --from sibian-os.exe.xyz --write"},
	write:   true,
	flags: func(fs *flag.FlagSet) {
		fs.String("from", "", "ssh destination of the old node (default: the node's import key)")
		fs.String("dir", "~/hub-data", "hub-data on the old node")
	},
	run: runNodeImport,
}

func runNodeImport(c *Ctx, fs *flag.FlagSet, args []string) error {
	repo, err := c.Repo()
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return errors.New("usage: cclan node import {node} --from <ssh host>")
	}
	n := repo.Node(args[0])
	if n == nil {
		return fmt.Errorf("(%s) is not a node here; nodes: %s", args[0], nodeList(repo))
	}
	from := fs.Lookup("from").Value.String()
	if from == "" {
		from = n.Import
	}
	if from == "" {
		return errors.New("--from is required: the ssh destination of the old node")
	}
	dir := fs.Lookup("dir").Value.String()
	m := n.Host()
	if m == nil || m.Host == "" {
		return fmt.Errorf("(%s) needs a machine with a public host", n.Name)
	}
	if !compile.Installed(repo.Root, m.ID) {
		return fmt.Errorf("(%s) is not installed yet: cclan up %s --install --write first", m.ID, n.Owner.Label())
	}
	u := c.UI

	// The old node's log decides the origin; a different one would be a new log.
	readLog := clan.Cmd{Name: "ssh", Args: []string{from, "cat " + dir + "/tlog/log.json"}}
	raw, err := c.Runner.Output(c.Context, readLog)
	if err != nil {
		return fmt.Errorf("reading the old node's log keys: %w", err)
	}
	logKeys, err := vkeysOf(raw)
	if err != nil {
		return err
	}
	if logKeys.origin != n.Origin {
		return fmt.Errorf("(%s) the old log is %s; set log_origin = %q in %s so the node keeps it", n.Name, logKeys.origin, logKeys.origin, n.File)
	}
	to := sshTarget(m)
	keep := "/var/lib/sibian/hub-data"
	set := func(file, value string) clan.Cmd {
		return clan.Cmd{Name: "sh", Args: []string{"-c", fmt.Sprintf("printf '%%s' %s | %s vars set %s %s/%s", shellQuote(value), clan.Bin(), m.ID, compile.LogGenerator, file)},
			Why: "clan vars: " + file}
	}
	steps := []clan.Cmd{
		{Name: "sh", Args: []string{"-c", fmt.Sprintf("ssh %s 'cat %s/tlog/log.json' | %s vars set %s %s/log.json", from, dir, clan.Bin(), m.ID, compile.LogGenerator)}, Why: "the log's keys into clan vars"},
		set("log.vkey", logKeys.log),
		set("witness.vkey", logKeys.witness),
		{Name: "ssh", Args: []string{to, "systemctl stop sibian"}, Why: "nothing writes hub-data while it moves"},
		{Name: "ssh", Args: []string{to, fmt.Sprintf("set -e; [ ! -e %[1]s ] || mv %[1]s %[1]s.before-import-$(date +%%s); install -d -o sibian -g sibian -m 700 %[1]s", keep)},
			Why: "keep the new node's own hub-data aside"},
		{Name: "sh", Args: []string{"-c", fmt.Sprintf("ssh %s 'tar -C %s -cf - .' | ssh %s 'tar -C %s -xf - && chown -R sibian:sibian %s'", from, dir, to, keep, keep)}, Why: "copy hub-data"},
		{Name: "ssh", Args: []string{to, "systemctl start sibian"}, Why: "serve.py reads the old records and log"},
	}
	u.Header("node import " + n.Name)
	u.Println()
	u.KV([][2]string{{"from", from + ":" + dir}, {"to", to + ":" + keep}, {"log", logKeys.log}})
	u.Println()
	var rows [][]string
	for i, s := range steps {
		rows = append(rows, []string{fmt.Sprint(i + 1), u.Cmd(s.String()), s.Why})
	}
	u.Table([]string{"#", "Run", "Why"}, rows)
	if !c.Write {
		u.Notice()
		return nil
	}
	for i, s := range steps {
		u.Println()
		u.Printf("%s %s\n", u.Dim(fmt.Sprintf("[%d/%d]", i+1, len(steps))), u.Cmd(s.String()))
		if err := c.Runner.Run(c.Context, s); err != nil {
			return fmt.Errorf("step %d failed: %w", i+1, err)
		}
	}
	u.Println()
	u.Println("next: point the node's domains at " + m.Host + " (`cclan dns`), then")
	u.Example("cclan gen --write && cclan up --write", "every node cosigns "+n.Origin)
	return nil
}

type logVkeys struct{ origin, log, witness string }

// vkeysOf derives a node's verifier keys from its tlog/log.json, the way
// server/tlog.py does: key ids are SHA-256(name "\n" type || key)[:4].
func vkeysOf(raw []byte) (logVkeys, error) {
	var meta struct {
		Origin     string `json:"origin"`
		Key        string `json:"key"`
		WitnessKey string `json:"witness_key"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil || meta.Origin == "" || meta.Key == "" {
		return logVkeys{}, errors.New("tlog/log.json has no origin and key: has serve.py run there?")
	}
	if meta.WitnessKey == "" {
		return logVkeys{}, errors.New("tlog/log.json has no witness_key yet: start the old node once with a current serve.py")
	}
	vk := func(name string, typ byte, seedB64 string) (string, error) {
		seed, err := base64.StdEncoding.DecodeString(seedB64)
		if err != nil || len(seed) != ed25519.SeedSize {
			return "", errors.New("tlog/log.json: a key is not a 32-byte Ed25519 seed")
		}
		pk := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
		h := sha256.Sum256(append(append([]byte(name+"\n"), typ), pk...))
		return name + "+" + hex.EncodeToString(h[:4]) + "+" + base64.StdEncoding.EncodeToString(append([]byte{typ}, pk...)), nil
	}
	out := logVkeys{origin: meta.Origin}
	var err error
	if out.log, err = vk(meta.Origin, 0x01, meta.Key); err != nil {
		return out, err
	}
	host, _, _ := strings.Cut(meta.Origin, "/")
	out.witness, err = vk(host+"/witness", 0x04, meta.WitnessKey)
	return out, err
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

var peerCmd = &command{
	name:    "peer",
	summary: "Witness sibian nodes that run outside this repository",
	about: "A peer is a node someone else operates. Every node of the federation cosigns its\n" +
		"log and asks it to cosign theirs; its operator adds the federation's nodes to\n" +
		"tlog/watch.json in return (`cclan peer add` prints the lines).",
	subs: []*command{peerAddCmd},
}

var peerAddCmd = &command{
	name:    "add",
	args:    "{url}",
	summary: "Adds a node outside the repo as a peer, with its keys from /log/key",
	example: []string{"cclan peer add https://localfirst-city.exe.xyz --write"},
	write:   true,
	flags: func(fs *flag.FlagSet) {
		fs.String("name", "", "the peer's name in cclan.toml (default: from its domain)")
	},
	run: func(c *Ctx, fs *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return errors.New("usage: cclan peer add {url}")
		}
		raw := args[0]
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		pu, err := url.Parse(raw)
		if err != nil || pu.Host == "" {
			return fmt.Errorf("(%s) is not a node address", args[0])
		}
		base := "https://" + pu.Host
		var key struct {
			Origin  string `json:"origin"`
			Vkey    string `json:"vkey"`
			Witness struct {
				Vkey string `json:"vkey"`
			} `json:"witness"`
		}
		if err := getJSON(c, base+"/log/key", &key); err != nil {
			return fmt.Errorf("(%s) did not answer /log/key: %w", pu.Host, err)
		}
		if !spec.ValidVkey(key.Vkey) || !spec.ValidVkey(key.Witness.Vkey) {
			return fmt.Errorf("(%s) /log/key has no log and witness keys; is it a current sibian node?", pu.Host)
		}
		name := fs.Lookup("name").Value.String()
		if name == "" {
			name = sanitize(strings.ReplaceAll(pu.Host, ".", "-"))
		}
		for _, p := range repo.Federation.Peers {
			if p.Name == name {
				return fmt.Errorf("(%s) is already a peer", name)
			}
		}
		block := fmt.Sprintf("\n[peers.%s]\nurl = %q\nlog = %q\nwitness = %q\n", name, base, key.Vkey, key.Witness.Vkey)
		path := filepath.Join(repo.Root, spec.FederationFile)
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		data := append(append([]byte{}, old...), block...)
		if _, err := spec.LoadWith(repo.Root, map[string][]byte{spec.FederationFile: data}); err != nil {
			return fmt.Errorf("(%s) would not be valid:\n%v", name, err)
		}
		u := c.UI
		u.Printf("(%s) log %s\n", name, key.Vkey)
		u.Println()
		u.Println("its operator adds these to " + pu.Host + ":~/hub-data/tlog/watch.json, so it cosigns back:")
		for _, n := range repo.Nodes() {
			if m := n.Host(); m != nil {
				if k, ok := compile.NodeKeys(repo.Root, m.ID); ok {
					u.Println(u.Dim(fmt.Sprintf(`  {"origin": %q, "vkey": %q}`, n.Origin, k.Log)))
				}
			}
		}
		if !c.Write {
			u.Printf("\n(%s) would append to %s:%s", name, spec.FederationFile, block)
			u.Notice()
			return nil
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
		u.Printf("\n(%s) peer written to %s\n", name, spec.FederationFile)
		u.Example("cclan up --write", "every node cosigns "+key.Origin)
		return nil
	},
}
