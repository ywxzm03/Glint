//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	portalBusName         = "org.freedesktop.portal.Desktop"
	portalObjectPath      = "/org/freedesktop/portal/desktop"
	portalScreenshotIface = "org.freedesktop.portal.Screenshot"
	portalRequestIface    = "org.freedesktop.portal.Request"
	portalCloseTimeout    = 500 * time.Millisecond
)

var errPortalCancelled = errors.New("portal screenshot cancelled")

// capturePortalScreenshot asks the desktop portal for a full screenshot and
// returns its PNG bytes. The portal handles the permission prompt on desktops
// that require one and keeps the capture out of the app's own sandbox.
func capturePortalScreenshot(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("connect session bus: %w", err)
	}
	defer conn.Close()

	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(portalRequestIface),
		dbus.WithMatchMember("Response"),
	); err != nil {
		return nil, fmt.Errorf("watch portal response: %w", err)
	}
	defer conn.RemoveMatchSignal(
		dbus.WithMatchInterface(portalRequestIface),
		dbus.WithMatchMember("Response"),
	)

	signals := make(chan *dbus.Signal, 4)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)

	options := map[string]dbus.Variant{
		"interactive": dbus.MakeVariant(false),
	}
	var handle dbus.ObjectPath
	if err := conn.Object(portalBusName, portalObjectPath).
		CallWithContext(ctx, portalScreenshotIface+".Screenshot", 0, "", options).
		Store(&handle); err != nil {
		return nil, fmt.Errorf("call portal screenshot: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			closePortalRequest(conn, handle)
			return nil, ctx.Err()
		case signal := <-signals:
			if signal == nil || signal.Path != handle {
				continue
			}
			uri, err := portalScreenshotURI(signal.Body)
			if err != nil {
				return nil, err
			}
			return readPortalScreenshotFile(uri)
		}
	}
}

func closePortalRequest(conn *dbus.Conn, handle dbus.ObjectPath) {
	if handle == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), portalCloseTimeout)
	defer cancel()
	_ = conn.Object(portalBusName, handle).
		CallWithContext(ctx, portalRequestIface+".Close", 0).Err
}

func portalScreenshotURI(body []any) (string, error) {
	if len(body) < 2 {
		return "", errors.New("portal screenshot response is incomplete")
	}
	response, ok := body[0].(uint32)
	if !ok {
		return "", fmt.Errorf("portal screenshot response has unexpected type %T", body[0])
	}
	switch response {
	case 0:
	case 1:
		return "", errPortalCancelled
	default:
		return "", fmt.Errorf("portal screenshot failed with response %d", response)
	}

	results, ok := body[1].(map[string]dbus.Variant)
	if !ok {
		return "", fmt.Errorf("portal screenshot results have unexpected type %T", body[1])
	}
	value, ok := results["uri"]
	if !ok {
		return "", errors.New("portal screenshot response has no uri")
	}
	uri, ok := value.Value().(string)
	if !ok || strings.TrimSpace(uri) == "" {
		return "", errors.New("portal screenshot uri is empty")
	}
	return uri, nil
}

func readPortalScreenshotFile(rawURI string) ([]byte, error) {
	parsed, err := url.Parse(rawURI)
	if err != nil {
		return nil, fmt.Errorf("parse screenshot uri: %w", err)
	}
	if parsed.Scheme != "file" {
		return nil, fmt.Errorf("unsupported screenshot uri scheme %q", parsed.Scheme)
	}
	if parsed.Host != "" && parsed.Host != "localhost" {
		return nil, fmt.Errorf("unsupported screenshot host %q", parsed.Host)
	}
	if parsed.Path == "" {
		return nil, errors.New("screenshot uri has no path")
	}
	data, err := os.ReadFile(parsed.Path)
	if err != nil {
		return nil, fmt.Errorf("read screenshot file: %w", err)
	}
	if len(data) == 0 {
		return nil, errors.New("screenshot file is empty")
	}
	return data, nil
}
