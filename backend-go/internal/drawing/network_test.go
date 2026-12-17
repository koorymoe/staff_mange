package drawing

import (
	"strings"
	"testing"
)

func sampleNet() NetSpec {
	return NetSpec{
		Project: "Head Office — LAN & CCTV / مكتب شركة",
		Devices: []NetDevice{
			{ID: "WAN", Type: "isp", Name: "FTTH 500 Mbps"},
			{ID: "ONT", Type: "ont", Uplink: "WAN", Link: "fiber"},
			{ID: "FW", Type: "firewall", Model: "FortiGate 60F", Uplink: "ONT", Speed: "1G"},
			{ID: "CORE", Type: "core_switch", Model: "L3 24P SFP+", Uplink: "FW", Speed: "1G"},
			{ID: "SW-CCTV", Type: "poe_switch", Ports: 24, Uplink: "CORE", Link: "fiber", Speed: "10G", Location: "IT room"},
			{ID: "CAM", Type: "dome", Model: "4MP IR", Count: 14, Uplink: "SW-CCTV"},
			{ID: "PTZ", Type: "ptz", Count: 2, Uplink: "SW-CCTV"},
			{ID: "NVR", Type: "nvr", Model: "32ch 4×8TB", Uplink: "SW-CCTV"},
			{ID: "SW-DATA", Type: "switch", Ports: 48, Uplink: "CORE", Link: "fiber", Speed: "10G"},
			{ID: "PC", Type: "pc", Count: 22, Uplink: "SW-DATA"},
			{ID: "PRN", Type: "printer", Count: 2, Uplink: "SW-DATA"},
			{ID: "TEL", Type: "phone", Count: 8, Uplink: "SW-DATA"},
			{ID: "SW-WIFI", Type: "poe_switch", Ports: 8, Uplink: "CORE", Speed: "1G"},
			{ID: "AP", Type: "ap", Model: "Wi-Fi 6 AX3000", Count: 6, Uplink: "SW-WIFI"},
			{ID: "SRV", Type: "server", Uplink: "CORE", Speed: "10G", Link: "cat6a"},
			{ID: "UPS", Type: "ups", Name: "UPS 3kVA"},
		},
	}
}

func TestNetwork(t *testing.T) {
	d, err := Network(sampleNet())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sheets) != 2 {
		t.Fatalf("أوراق %d", len(d.Sheets))
	}
	for _, s := range d.SVGs() {
		validSVG(t, s)
	}
	validDXF(t, d.DXF())
	all := strings.Join(d.SVGs(), "")
	for _, want := range []string{"192.168.30.", "CCTV", "RACK ELEVATION", "×14"} {
		if !strings.Contains(all, want) {
			t.Fatalf("ناقص %q", want)
		}
	}
	dump(t, "network", d)
}

func TestNetworkChecks(t *testing.T) {
	_, err := Network(NetSpec{Devices: []NetDevice{{ID: "a", Type: "switch", Uplink: "b"}, {ID: "b", Type: "switch", Uplink: "a"}}})
	if err == nil || !strings.Contains(err.Error(), "دائري") {
		t.Fatalf("الربط الدائري لازم ينرفض: %v", err)
	}
	d, err := Network(NetSpec{Devices: []NetDevice{
		{ID: "sw", Type: "poe_switch", Ports: 8},
		{ID: "cam", Type: "ptz", Count: 9, Uplink: "sw"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	w := strings.Join(d.Warnings, " | ")
	if !strings.Contains(w, "المنافذ") || !strings.Contains(w, "PoE") {
		t.Fatalf("لازم ينبّه على المنافذ والـPoE: %s", w)
	}
}

func TestFloorPlanDeterministic(t *testing.T) {
	a, _ := FloorPlan(sampleVilla())
	for i := 0; i < 5; i++ {
		b, _ := FloorPlan(sampleVilla())
		if a.SVGs()[0] != b.SVGs()[0] {
			t.Fatal("نفس المدخلات طلعت رسمة مختلفة")
		}
	}
}
