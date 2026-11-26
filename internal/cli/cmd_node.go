package cli

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/spec"
)

var nodeCmd = &command{
	name:    "node",
	summary: "Inspect the machines that run cities",
	about: "A node is a machine that runs pol V0.3 hosts, one per city placed on it: a shared\n" +
		"node ([nodes.<name>] in cclan.toml) runs many side by side, each with its own port,\n" +
		"data directory, iroh relay and domain; a dedicated node ([node] in a city file) one.",
	subs: []*command{nodeLsCmd, nodeShowCmd},
}

var nodeLsCmd = &command{
	name:    "ls",
	summary: "Lists nodes: machine, region, cities and room left",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		reg := compile.BuildRegistry(repo)
		if c.JSON {
			return c.UI.JSON(reg.Nodes)
		}
		if len(reg.Nodes) == 0 {
			c.UI.Println("no nodes yet: declare [nodes.<name>] in cclan.toml, or a dedicated city")
			return nil
		}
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
			rows = append(rows, []string{rn.Name, rn.Hosting, machine, dash(rn.Region), cities, dash(strings.Join(rn.Cities, " "))})
		}
		c.UI.Table([]string{"Name", "Hosting", "Machine", "Region", "Cities", "Names"}, rows)
		return nil
	},
}

var nodeShowCmd = &command{
	name:    "show",
	args:    "{node}",
	summary: "Shows one node: every city host on it, its ports and the layer it starts with",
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
		cities := repo.CitiesOn(n)
		if c.JSON {
			out := map[string]any{}
			for _, city := range cities {
				out[city.Name] = compile.Layer(repo.Federation, city)
			}
			return c.UI.JSON(out)
		}
		u := c.UI
		u.Header("node " + n.Name)
		u.Println()
		hosting := spec.HostShared
		if !n.Shared() {
			hosting = spec.HostDedicated + " to (" + n.City.Name + ")"
		}
		kv := [][2]string{{"hosting", hosting}}
		if m := n.Host(); m != nil {
			kv = append(kv, [2]string{"machine", m.ID + "  " + dash(m.Target())})
		}
		if n.Region != "" {
			kv = append(kv, [2]string{"region", n.Region})
		}
		if n.Capacity > 0 {
			kv = append(kv, [2]string{"capacity", fmt.Sprintf("%d of %d used", len(cities), n.Capacity)})
		}
		kv = append(kv, [2]string{"directory", repo.Federation.Pol.Directory}, [2]string{"file", n.File})
		u.KV(kv)
		if len(cities) == 0 {
			u.Println()
			u.Println("no cities yet")
			return nil
		}
		u.Println()
		var rows [][]string
		for _, city := range cities {
			did := "-"
			if city.Founded() {
				did = city.DID
			}
			rows = append(rows, []string{
				city.Name, city.Domain, fmt.Sprint(city.Port), fmt.Sprint(city.RelayPort()),
				dash(strings.Join(city.Services, " ")), city.Admit, did,
			})
		}
		u.Table([]string{"City", "Domain", "Port", "Relay", "Services", "Admit", "DID"}, rows)
		u.Println()
		u.Println(u.Dim("systemd units pol-<city> and pol-<city>-relay; data in /var/lib/pol/<city>; `cclan node show " + n.Name + " --json` prints every layer"))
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
