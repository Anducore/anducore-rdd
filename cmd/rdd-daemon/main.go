// Command rdd-daemon is the system service that owns remote connections
// and filesystem mounts on behalf of all users of the machine.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "rdd-daemon: scaffold only — service manager, IPC and mount engine not implemented yet")
	os.Exit(1)
}
