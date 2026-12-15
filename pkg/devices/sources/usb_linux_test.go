//go:build linux

package sources

import (
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/devices/events"
)

func TestParseUSBEventAddFullProps(t *testing.T) {
	ev := parseUSBEvent("add", map[string]string{
		"SUBSYSTEM":       "usb",
		"DEVTYPE":         "usb_device",
		"ID_VENDOR":       "SanDisk",
		"ID_MODEL":        "Cruzer",
		"ID_SERIAL_SHORT": "SN123",
		"DEVPATH":         "/devices/pci0000:00/usb1/1-2",
		"ID_USB_CLASS":    "08",
	})
	if ev == nil {
		t.Fatal("parseUSBEvent returned nil")
	}
	if ev.Action != events.ActionAdd || ev.Kind != events.KindUSB {
		t.Fatalf("action/kind = %q/%q, want add/usb", ev.Action, ev.Kind)
	}
	if ev.Vendor != "SanDisk" || ev.Product != "Cruzer" || ev.Serial != "SN123" {
		t.Fatalf("vendor/product/serial = %q/%q/%q", ev.Vendor, ev.Product, ev.Serial)
	}
	if ev.DeviceID != "/devices/pci0000:00/usb1/1-2" {
		t.Fatalf("DeviceID = %q", ev.DeviceID)
	}
	if ev.Capabilities != "Mass Storage (USB Flash Drive/Hard Disk)" {
		t.Fatalf("Capabilities = %q", ev.Capabilities)
	}
}

func TestParseUSBEventRemoveFallbackIDsAndBusNum(t *testing.T) {
	ev := parseUSBEvent("remove", map[string]string{
		"SUBSYSTEM":    "usb",
		"ID_VENDOR_ID": "0781",
		"ID_MODEL_ID":  "5567",
		"BUSNUM":       "001",
		"DEVNUM":       "004",
	})
	if ev == nil {
		t.Fatal("parseUSBEvent returned nil")
	}
	if ev.Action != events.ActionRemove {
		t.Fatalf("Action = %q, want remove", ev.Action)
	}
	if ev.Vendor != "0781" || ev.Product != "5567" {
		t.Fatalf("fallback vendor/product = %q/%q", ev.Vendor, ev.Product)
	}
	if ev.DeviceID != "001:004" {
		t.Fatalf("DeviceID = %q, want %q", ev.DeviceID, "001:004")
	}
	if ev.Capabilities != "USB Device" {
		t.Fatalf("Capabilities = %q, want default", ev.Capabilities)
	}
}

func TestParseUSBEventSkipsNonDevices(t *testing.T) {
	cases := []struct {
		name   string
		action string
		props  map[string]string
	}{
		{"wrong subsystem", "add", map[string]string{"SUBSYSTEM": "pci"}},
		{"interface", "add", map[string]string{"SUBSYSTEM": "usb", "DEVTYPE": "usb_interface"}},
		{"other devtype", "add", map[string]string{"SUBSYSTEM": "usb", "DEVTYPE": "usb_port"}},
		{"change action", "change", map[string]string{"SUBSYSTEM": "usb", "DEVTYPE": "usb_device"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if ev := parseUSBEvent(tc.action, tc.props); ev != nil {
				t.Fatalf("parseUSBEvent = %+v, want nil", ev)
			}
		})
	}
}

func TestParseUSBEventDefaultsUnknownVendorProduct(t *testing.T) {
	ev := parseUSBEvent("add", map[string]string{"SUBSYSTEM": "usb"})
	if ev == nil {
		t.Fatal("parseUSBEvent returned nil")
	}
	if ev.Vendor != "Unknown Vendor" || ev.Product != "Unknown Device" {
		t.Fatalf("vendor/product = %q/%q", ev.Vendor, ev.Product)
	}
}
