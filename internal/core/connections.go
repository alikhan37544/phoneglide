package core

import (
	"context"
	"fmt"
	"time"

	"github.com/alikhan37544/phoneglide/internal/connect"
	"github.com/alikhan37544/phoneglide/internal/model"
)

func (c *Core) setMDNSError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.mdnsError = ""
		return
	}
	c.mdnsError = err.Error()
}

func (c *Core) mdnsServices(ctx context.Context) []model.MDNSService {
	if c.android.ADB == "" {
		return []model.MDNSService{}
	}
	mdnsCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	svcs, err := c.androidConn.DiscoverMDNS(mdnsCtx)
	c.setMDNSError(err)
	out := make([]model.MDNSService, 0, len(svcs))
	for _, s := range svcs {
		out = append(out, model.MDNSService{Name: s.Name, Type: s.Type, Address: s.Address})
	}
	return out
}

func (c *Core) BluetoothStatus(ctx context.Context) connect.BTStatus {
	return c.bluetooth.Status(ctx)
}

func (c *Core) BluetoothScan(ctx context.Context, seconds int) (connect.BTStatus, error) {
	if err := requireFeature(c.features().Bluetooth, "Bluetooth"); err != nil {
		return connect.BTStatus{}, err
	}
	if _, err := c.bluetooth.Scan(ctx, seconds); err != nil {
		return connect.BTStatus{}, err
	}
	return c.bluetooth.Status(ctx), nil
}

func (c *Core) BluetoothPair(ctx context.Context, address string) error {
	if err := requireFeature(c.features().Bluetooth, "Bluetooth"); err != nil {
		return err
	}
	return c.bluetooth.Pair(ctx, address)
}

// BluetoothConnect brings up Bluetooth networking (or verifies it), then
// performs the ADB wireless connect once the phone/gateway address is known.
func (c *Core) BluetoothConnect(ctx context.Context, address string, port int) (string, string, error) {
	if err := requireFeature(c.features().Bluetooth, "Bluetooth"); err != nil {
		return "", "", err
	}
	if err := requireFeature(c.features().Wireless, "Wireless connections"); err != nil {
		return "", "", err
	}
	adbAddr, msg, err := c.bluetooth.ConnectPAN(ctx, address, port)
	if err != nil {
		return adbAddr, "", err
	}
	connectMsg, connErr := c.androidConn.Connect(ctx, adbAddr)
	if connErr != nil {
		return adbAddr, msg, fmt.Errorf("Bluetooth network is up at %s (%s), but ADB wireless connect failed: %v. Enable Wireless debugging or run adb tcpip 5555 over USB first", adbAddr, msg, connErr)
	}
	_ = c.saved.Add(adbAddr)
	c.Devices(ctx, true)
	return adbAddr, connectMsg, nil
}
