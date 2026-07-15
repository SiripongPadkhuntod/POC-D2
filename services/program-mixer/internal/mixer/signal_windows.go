//go:build windows

package mixer

import "os"

func execInterrupt() os.Signal { return os.Interrupt }
