package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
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
	if c.android.ADBPath() == "" {
		return []model.MDNSService{}
	}
	mdnsCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	svcs, err := c.androidConnect().DiscoverMDNS(mdnsCtx)
	c.setMDNSError(err)
	out := make([]model.MDNSService, 0, len(svcs))
	for _, s := range svcs {
		out = append(out, model.MDNSService{Name: s.Name, Type: s.Type, Address: s.Address})
	}
	return out
}

// NetworkInfo reports the current local network, default gateway, and likely
// phone hotspot/tethering addresses for the direct-connect UI.
func (c *Core) NetworkInfo(ctx context.Context) connect.NetworkInfo {
	nctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return connect.DetectNetwork(nctx)
}

// EnableAndroidWireless switches a USB-connected Android phone to ADB over
// Wi-Fi: it finds the phone's Wi-Fi IP, restarts adbd in TCP mode on port
// 5555, and connects to it over the network. Both devices must share a Wi-Fi
// network or phone hotspot.
func (c *Core) EnableAndroidWireless(ctx context.Context, deviceID string) (map[string]any, error) {
	if err := requireFeature(c.features().Wireless, "Wireless connections"); err != nil {
		return nil, err
	}
	if deviceID == "" {
		return nil, errors.New("device_id is required")
	}
	dev, err := c.deviceByID(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	if dev.Driver != model.DriverAndroid {
		return nil, errors.New("this action is for Android devices")
	}
	if dev.Transport == model.TransportWiFi {
		return map[string]any{"ok": true, "message": "Already connected over Wi-Fi", "wireless": true}, nil
	}
	if dev.State != model.StateOnline {
		return nil, fmt.Errorf("device is %s; unlock the phone and accept the USB debugging prompt", dev.State)
	}
	ip, err := c.android.WirelessAddress(ctx, dev.Serial)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(ip, "5555")
	// Already listening on the network? Skip restarting adbd again.
	if existing, derr := c.android.Discover(ctx); derr == nil {
		for _, d := range existing {
			if d.Serial == addr || d.Address == addr {
				_ = c.addSaved(addr)
				c.rememberAndroid(addr, "", dev.Name)
				c.Devices(ctx, true)
				return map[string]any{
					"ok": true, "message": fmt.Sprintf("%s is already connected over Wi-Fi at %s — you can unplug the cable", dev.Name, addr),
					"wireless": true, "address": addr,
				}, nil
			}
		}
	}
	msg, err := c.android.EnableTCPIP(ctx, dev.Serial, 5555)
	if err != nil {
		return nil, err
	}
	var connected bool
	var lastErr error
	for attempt := 0; attempt < 8; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, connErr := c.androidConnect().Connect(ctx, addr); connErr == nil {
			connected = true
			break
		} else {
			lastErr = connErr
		}
	}
	if !connected {
		hint := "keep the phone on the same Wi-Fi network (or hotspot) as this computer"
		if lastErr != nil {
			hint = lastErr.Error()
		}
		return nil, fmt.Errorf("adbd is now listening on %s (%s), but PhoneGlide could not connect: %s", addr, msg, hint)
	}
	_ = c.addSaved(addr)
	c.rememberAndroid(addr, "", dev.Name)
	c.Devices(ctx, true)
	return map[string]any{
		"ok": true, "message": fmt.Sprintf("%s is now connected over Wi-Fi at %s — you can unplug the cable. Note: legacy ADB port 5555 is unencrypted on your LAN until the phone reboots or adb usb is run; prefer Wireless debugging pairing when available.", dev.Name, addr),
		"wireless": true, "address": addr,
	}, nil
}

// EnableIOSWireless turns on Wi-Fi connections and bootstraps RemotePairing
// for a USB-connected iPhone, so the same phone stays reachable after the
// cable is unplugged. It then waits briefly for the wireless entry to appear.
func (c *Core) EnableIOSWireless(ctx context.Context, deviceID string) (map[string]any, error) {
	if err := requireFeature(c.features().Wireless, "Wireless connections"); err != nil {
		return nil, err
	}
	if err := requireFeature(c.features().IOSCoreDevice, "iPhone CoreDevice"); err != nil {
		return nil, err
	}
	if deviceID == "" {
		return nil, errors.New("device_id is required")
	}
	dev, err := c.deviceByID(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	if dev.Driver != model.DriverIOS {
		return nil, errors.New("wireless setup over USB is only for iPhones")
	}
	if dev.Transport == model.TransportWiFi {
		return map[string]any{"ok": true, "message": "Already connected over Wi-Fi", "wireless": true}, nil
	}
	msg, err := c.ios.EnableWireless(ctx, dev.Serial)
	if err != nil {
		return nil, err
	}
	// Force a fresh discovery a few times; Bonjour can take a moment to
	// advertise the device after RemotePairing pairing completes. Check the
	// raw wireless list because the USB entry intentionally hides the Wi-Fi
	// duplicate while the cable is still plugged in.
	foundWireless := false
	rememberedAddress := ""
	for attempt := 0; attempt < 5; attempt++ {
		infos := c.ios.WirelessInfosFresh(ctx)
		for _, info := range infos {
			if strings.EqualFold(info.Name, dev.Name) || info.UDID == dev.Serial {
				foundWireless = true
				break
			}
		}
		if foundWireless {
			rememberedAddress = c.ios.WirelessEndpoint(dev.Serial)
			if rememberedAddress == "" {
				for _, info := range infos {
					if info.UDID == dev.Serial {
						rememberedAddress = c.ios.WirelessEndpoint(info.UDID)
						break
					}
				}
			}
			if rememberedAddress == "" {
				for _, info := range infos {
					if strings.EqualFold(info.Name, dev.Name) {
						rememberedAddress = c.ios.WirelessEndpoint(info.UDID)
						break
					}
				}
			}
			break
		}
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(700 * time.Millisecond):
		}
	}
	c.Devices(ctx, true)
	c.rememberIOS(dev.Serial, dev.Name, rememberedAddress)
	if !foundWireless {
		return map[string]any{
			"ok": true, "message": msg + "; waiting for the iPhone to appear on Wi-Fi (keep both on the same network and press Refresh)", "wireless": false,
		}, nil
	}
	return map[string]any{
		"ok": true, "message": msg + "; Wi-Fi is ready — unplug the cable and " + dev.Name + " stays available over Wi-Fi or hotspot", "wireless": true,
	}, nil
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
	c.syncToolPaths()
	connectMsg, connErr := c.androidConnect().Connect(ctx, adbAddr)
	if connErr != nil {
		return adbAddr, msg, fmt.Errorf("Bluetooth network is up at %s (%s), but ADB wireless connect failed: %v. Enable Wireless debugging or run adb tcpip 5555 over USB first", adbAddr, msg, connErr)
	}
	_ = c.addSaved(adbAddr)
	c.rememberAndroid(adbAddr, "", "")
	c.Devices(ctx, true)
	return adbAddr, connectMsg, nil
}
