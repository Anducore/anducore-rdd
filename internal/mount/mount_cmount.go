//go:build cmount

package mount

import (
	// registers the "cmount" MountFn into mountlib
	_ "github.com/rclone/rclone/cmd/cmount"
	"github.com/rclone/rclone/cmd/mountlib"
)

func resolveMountFn() mountlib.MountFn {
	_, fn := mountlib.ResolveMountMethod("cmount")
	return fn
}
