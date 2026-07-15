//go:build !windows

package mixer

import (
	"os"
	"syscall"
)

func execInterrupt() os.Signal { return syscall.SIGINT }
