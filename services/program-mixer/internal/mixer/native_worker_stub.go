//go:build !libopus

package mixer

import (
	"context"
	"errors"
	"time"
)

var ErrNativeOpusUnavailable = errors.New("native Opus worker was built without the libopus build tag")

func RunNativeWorker(context.Context, string, string, string, string, time.Duration) error {
	return ErrNativeOpusUnavailable
}
