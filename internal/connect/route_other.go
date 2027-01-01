//go:build !windows

package connect

func windowsDefaultRoute() (gateway, iface string) {
	return "", ""
}
