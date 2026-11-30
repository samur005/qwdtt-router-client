package profiles

import (
	"fmt"
	"net"
	"strconv"
)

func errf(format string, args ...any) error { return fmt.Errorf(format, args...) }

func fmtJoin(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}
