// Command rdd is the end-user CLI for Remote Data Drive.
// It talks to rdd-daemon over local IPC to manage connections and mounts.
package main

import (
	"fmt"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version", "--version", "-v":
		fmt.Printf("rdd %s\n", version)
	case "connections", "mount", "unmount", "status":
		fmt.Fprintf(os.Stderr, "rdd: %q not implemented yet (daemon IPC pending)\n", os.Args[1])
		os.Exit(1)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println(`Remote Data Drive — Anducore

Usage:
  rdd <command>

Commands:
  connections   list/manage remote storage connections
  mount         mount a connection as a drive
  unmount       unmount a drive
  status        daemon and mount status
  version       print version`)
}
