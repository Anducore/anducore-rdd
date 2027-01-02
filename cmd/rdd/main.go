// Command rdd is the end-user CLI for Remote Data Drive.
// It talks to rdd-daemon over authenticated loopback HTTP.
package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/anducore/anducore-rdd/internal/ipc"
	"github.com/anducore/anducore-rdd/internal/mount"
	"github.com/anducore/anducore-rdd/internal/updater"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "rdd:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Printf("rdd %s\n", ipc.Version)
		return nil
	case "status":
		c, err := ipc.DialOrSpawn()
		if err != nil {
			return err
		}
		st, err := c.Status()
		if err != nil {
			return err
		}
		fmt.Printf("daemon %s (pid %d), %d mount(s)\n", st.Version, st.PID, len(st.Mounts))
		if st.Update != nil && st.Update.Available {
			fmt.Printf("update available: v%s — run `rdd update` to install\n", st.Update.Latest)
		}
		printMounts(st.Mounts)
		return nil
	case "mounts":
		c, err := ipc.DialOrSpawn()
		if err != nil {
			return err
		}
		m, err := c.Mounts()
		if err != nil {
			return err
		}
		printMounts(m)
		return nil
	case "mount":
		return cmdMount(args[1:])
	case "unmount":
		return cmdUnmount(args[1:])
	case "conn":
		return cmdConn(args[1:])
	case "backends":
		c, err := ipc.DialOrSpawn()
		if err != nil {
			return err
		}
		list, err := c.Backends()
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tDESCRIPTION")
		for _, b := range list {
			fmt.Fprintf(w, "%s\t%s\n", b.Name, b.Description)
		}
		w.Flush()
		return nil
	case "update":
		return cmdUpdate(args[1:])
	case "help", "--help", "-h":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

// rdd mount <remote> <mountpoint> [flags]
// rdd mount --conn <name> <mountpoint> [flags]
func cmdMount(args []string) error {
	var req ipc.MountRequest
	var positional []string
	for i := 0; i < len(args); i++ {
		v := func() string { i++; return args[i] }
		switch args[i] {
		case "--conn", "-c":
			req.Connection = v()
		case "--volname":
			req.VolumeName = v()
		case "--cache":
			req.CacheMode = v()
		case "--ro":
			req.ReadOnly = true
		case "--net":
			req.NetworkMode = true
		case "--id":
			req.ID = v()
		case "--save":
			req.Persist = true
		default:
			positional = append(positional, args[i])
		}
	}
	if req.Connection == "" {
		if len(positional) != 2 {
			return fmt.Errorf("usage: rdd mount <remote> <mountpoint> [flags]  or  rdd mount --conn <name> <mountpoint>")
		}
		req.Remote = positional[0]
		req.MountPoint = positional[1]
	} else {
		if len(positional) != 1 {
			return fmt.Errorf("usage: rdd mount --conn <name> <mountpoint>")
		}
		req.MountPoint = positional[0]
	}

	c, err := ipc.DialOrSpawn()
	if err != nil {
		return err
	}
	info, err := c.Mount(req)
	if err != nil {
		return err
	}
	fmt.Printf("mounted %q at %s (id %q)\n", info.Remote, info.MountPoint, info.ID)
	return nil
}

func cmdUnmount(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: rdd unmount <id>")
	}
	c, err := ipc.DialOrSpawn()
	if err != nil {
		return err
	}
	if err := c.Unmount(args[0]); err != nil {
		return err
	}
	fmt.Println("unmounted", args[0])
	return nil
}

// rdd update [--check]
// With --check, only queries the latest release. Without it, applies
// the update: the daemon downloads the new binaries, exits, swaps and
// restarts itself.
func cmdUpdate(args []string) error {
	checkOnly := len(args) > 0 && args[0] == "--check"
	c, err := ipc.DialOrSpawn()
	if err != nil {
		return err
	}
	info, err := c.UpdateStatus()
	if err != nil {
		return err
	}
	switch {
	case info.Err != "":
		return fmt.Errorf("update check failed: %s", info.Err)
	case !info.Available:
		fmt.Printf("up to date%s\n", latestSuffix(info))
		return nil
	default:
		fmt.Printf("update available: v%s (%s)\n", info.Latest, info.URL)
	}
	if checkOnly {
		return nil
	}
	if info.AssetURL == "" {
		return fmt.Errorf("release v%s has no build for this platform", info.Latest)
	}
	if err := c.ApplyUpdate(); err != nil {
		return err
	}
	fmt.Println("updating — daemon will restart on v" + info.Latest)
	return nil
}

func latestSuffix(info *updater.Info) string {
	if info.Latest == "" {
		return ""
	}
	return " (latest release: v" + info.Latest + ")"
}

// rdd conn list
// rdd conn add <name> --type <t> [--root path] [--opt k=v]... [--secret k=v]...
// rdd conn remove <name>
func cmdConn(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: rdd conn <list|add|remove> ...")
	}
	c, err := ipc.DialOrSpawn()
	if err != nil {
		return err
	}
	switch args[0] {
	case "list":
		list, err := c.Connections()
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tTYPE\tROOT\tSECRETS")
		for _, p := range list {
			var keys []string
			for k := range p.Secrets {
				keys = append(keys, k)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Name, p.Type, p.Root, strings.Join(keys, ","))
		}
		w.Flush()
		return nil
	case "add":
		if len(args) < 2 {
			return fmt.Errorf("usage: rdd conn add <name> --type <t> [--root p] [--opt k=v]... [--secret k=v]...")
		}
		name := args[1]
		req := ipc.ConnectionRequest{
			Options: map[string]string{},
			Secrets: map[string]string{},
		}
		for i := 2; i < len(args); i++ {
			v := func() string { i++; return args[i] }
			switch args[i] {
			case "--type", "-t":
				req.Type = v()
			case "--root":
				req.Root = v()
			case "--opt", "-o":
				kv := v()
				k, val, ok := strings.Cut(kv, "=")
				if !ok {
					return fmt.Errorf("--opt expects key=value, got %q", kv)
				}
				req.Options[k] = val
			case "--secret", "-s":
				kv := v()
				k, val, ok := strings.Cut(kv, "=")
				if !ok {
					return fmt.Errorf("--secret expects key=value, got %q", kv)
				}
				req.Secrets[k] = val
			default:
				return fmt.Errorf("unknown flag %q", args[i])
			}
		}
		p, err := c.SaveConnection(name, req)
		if err != nil {
			return err
		}
		fmt.Printf("saved connection %q (type %s)\n", p.Name, p.Type)
		return nil
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("usage: rdd conn remove <name>")
		}
		if err := c.DeleteConnection(args[1]); err != nil {
			return err
		}
		fmt.Println("removed connection", args[1])
		return nil
	default:
		return fmt.Errorf("unknown conn subcommand %q", args[0])
	}
}

func printMounts(m []mount.Info) {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tMOUNTPOINT\tREMOTE\tSINCE")
	for _, mi := range m {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", mi.ID, mi.MountPoint, mi.Remote, mi.MountedOn.Format(time.DateTime))
	}
	w.Flush()
}

func usage() {
	fmt.Println(`Remote Data Drive — Anducore

Usage:
  rdd status                                  daemon health + mounts
  rdd mounts                                  list active mounts
  rdd mount <remote> <mountpoint> [flags]     mount a remote spec
  rdd mount --conn <name> <mountpoint>        mount a saved connection
  rdd unmount <id>                            unmount
  rdd update [--check]                        check for / apply a new release
  rdd backends                                list supported providers
  rdd conn list                               list saved connections
  rdd conn add <name> -t <type> [-o k=v]... [-s k=v]...
  rdd conn remove <name>
  rdd version

Mount flags: --volname NAME  --ro  --net  --cache off|minimal|writes|full  --id ID  --save
  --save persists the mount to mounts.json and remounts it on daemon start`)
}
