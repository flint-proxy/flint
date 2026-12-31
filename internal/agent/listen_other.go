//go:build !darwin

package agent

import (
	"errors"
	"net"
)

// Listen is for the app of macOS. The hosts of the other systems listen on
// their own: they answer their window there too.
func Listen() (net.Listener, error) { return nil, errors.New("the host listens itself") }
