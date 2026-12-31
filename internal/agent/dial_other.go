//go:build !darwin && !linux && !windows

package agent

import (
	"errors"
	"net"
	"time"
)

func dial(time.Duration) (net.Conn, error) { return nil, errors.New("no app on this system") }
