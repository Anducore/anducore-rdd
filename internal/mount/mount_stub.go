//go:build !cmount

package mount

import "github.com/rclone/rclone/cmd/mountlib"

func resolveMountFn() mountlib.MountFn { return nil }
