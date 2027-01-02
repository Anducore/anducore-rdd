// Command rdd-daemon is the system service that owns remote connections
// and filesystem mounts on behalf of all users of the machine.
//
// Build with -tags cmount and CGO enabled to get real mount support.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/rclone/rclone/fs/config/obscure"

	"github.com/anducore/anducore-rdd/internal/config"
	"github.com/anducore/anducore-rdd/internal/ipc"
	"github.com/anducore/anducore-rdd/internal/mount"
	"github.com/anducore/anducore-rdd/internal/providers" // registers rclone backends
	"github.com/anducore/anducore-rdd/internal/service"
	"github.com/anducore/anducore-rdd/internal/updater"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		if err := cmdServe(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "rdd-daemon:", err)
			os.Exit(1)
		}
	case "service":
		if err := cmdService(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "rdd-daemon:", err)
			os.Exit(1)
		}
	case "mount":
		if err := cmdMount(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "rdd-daemon:", err)
			os.Exit(1)
		}
	case "apply-update":
		if err := cmdApplyUpdate(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "rdd-daemon:", err)
			os.Exit(1)
		}
	case "version", "--version", "-v":
		fmt.Println("rdd-daemon", ipc.Version)
	case "obscure":
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: rdd-daemon obscure <password>")
			os.Exit(2)
		}
		fmt.Println(obscure.MustObscure(os.Args[2]))
	default:
		usage()
		os.Exit(2)
	}
}

// cmdMount mounts one remote and blocks until interrupted.
// Temporary debug entry point until the IPC layer lands.
//
//	rdd-daemon mount <remote> <mountpoint> [-volname NAME] [-ro] [-net] [-cache MODE]
func cmdMount(args []string) error {
	var spec mount.Spec
	var point string
	positional := 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-volname":
			i++
			spec.VolumeName = args[i]
		case "-ro":
			spec.ReadOnly = true
		case "-net":
			spec.NetworkMode = true
		case "-cache":
			i++
			spec.CacheMode = args[i]
		default:
			if positional == 0 {
				spec.Remote = args[i]
			} else {
				point = args[i]
			}
			positional++
		}
	}
	if positional < 2 {
		return fmt.Errorf("usage: rdd-daemon mount <remote> <mountpoint> [-volname NAME] [-ro] [-net] [-cache MODE]")
	}
	spec.ID = "manual"
	spec.MountPoint = point

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mgr := mount.NewManager()
	info, err := mgr.Mount(ctx, spec)
	if err != nil {
		return err
	}
	fmt.Printf("mounted %q at %s (volume %q) — Ctrl+C to unmount\n", info.Remote, info.MountPoint, info.VolumeName)

	<-ctx.Done()
	stop()
	fmt.Println("unmounting...")
	return mgr.Unmount(spec.ID)
}

// cmdServe runs the IPC API server until interrupted.
// --system uses the machine-wide data dir (ProgramData) — for the
// system service "local disk" mode.
func cmdServe(args []string) error {
	system := false
	for _, a := range args {
		if a == "--system" {
			system = true
		} else {
			return fmt.Errorf("unknown serve flag %q", a)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serveAll(ctx, system)
}

// serveAll is shared between interactive serve and Windows service run.
func serveAll(ctx context.Context, system bool) error {
	var store *providers.Store
	var err error
	if system {
		p, perr := config.SystemFile("connections.json")
		if perr != nil {
			return perr
		}
		store = providers.NewStoreAt(p)
	} else {
		store, err = providers.NewStore()
	}
	if err != nil {
		return err
	}
	mgr := mount.NewManager()
	srv := ipc.NewServer(mgr, store)
	srv.SetSystemMode(system)
	mp, mperr := mountsPath(system)
	if mperr != nil {
		return mperr
	}
	srv.SetMountsFile(mp)
	if dir, derr := dataDir(system); derr == nil {
		updater.CleanStaging(dir)
		uf, _ := fileIn(system, "update.json")
		srv.SetUpdateCheck(uf, dir)
	}
	if err := srv.Listen(); err != nil {
		return err
	}

	fmt.Printf("rdd-daemon %s listening on %s (system=%v)\n", ipc.Version, srv.Addr(), system)
	return srv.Serve(ctx)
}

// mountsPath picks the persisted-mounts file for the current mode.
func mountsPath(system bool) (string, error) {
	return fileIn(system, "mounts.json")
}

func fileIn(system bool, name string) (string, error) {
	if system {
		return config.SystemFile(name)
	}
	return config.File(name)
}

func dataDir(system bool) (string, error) {
	if system {
		return config.SystemDir()
	}
	return config.Dir()
}

// cmdApplyUpdate is invoked by the staged new binary: waits for the old
// daemon to exit, swaps binaries into --target and relaunches `serve`.
func cmdApplyUpdate(args []string) error {
	var target, staging string
	var pid int
	var rest []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--target":
			i++
			target = args[i]
		case "--staging":
			i++
			staging = args[i]
		case "--pid":
			i++
			fmt.Sscanf(args[i], "%d", &pid)
		case "--":
			rest = args[i+1:]
			i = len(args)
		}
	}
	if target == "" || staging == "" || pid == 0 {
		return fmt.Errorf("usage: rdd-daemon apply-update --target D --staging S --pid N -- <args>")
	}
	if len(rest) == 0 {
		rest = []string{"serve"}
	}
	return updater.RunApply(target, pid, staging, rest)
}

// cmdService manages the OS service: install/remove/run (Windows).
func cmdService(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: rdd-daemon service <install|remove|run>")
	}
	switch args[0] {
	case "install":
		if err := service.Install(); err != nil {
			return err
		}
		fmt.Println("service installed:", service.Name)
		return nil
	case "remove":
		if err := service.Remove(); err != nil {
			return err
		}
		fmt.Println("service removed:", service.Name)
		return nil
	case "run":
		if !service.IsService() {
			return fmt.Errorf("service run must be started by the service manager")
		}
		return service.Run(func(ctx context.Context) error {
			// system mode: mounts visible to all users, data in ProgramData
			return serveAll(ctx, true)
		})
	default:
		return fmt.Errorf("unknown service subcommand %q", args[0])
	}
}

func usage() {
	fmt.Println(`rdd-daemon — Remote Data Drive system service

Usage:
  rdd-daemon serve [--system]     run the IPC API server (mounts, connections)
  rdd-daemon service install      register the system service (admin)
  rdd-daemon service remove       unregister the system service (admin)
  rdd-daemon service run          invoked by the service manager
  rdd-daemon mount <remote> <mountpoint> [-volname NAME] [-ro] [-net] [-cache MODE]
  rdd-daemon obscure <password>  obscure a password for connection strings
  rdd-daemon version

remote is an rclone remote spec: a local path, a configured "name:path",
or a connection string like ":sftp,host=h,user=u,pass=OBSCURED:/path"`)
}
