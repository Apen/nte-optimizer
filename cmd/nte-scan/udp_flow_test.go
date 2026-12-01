package main

import (
	"bytes"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestReadSelectedPCAPNGFindsWiFiUDPFlow(t *testing.T) {
	payload := []byte("synthetic Wi-Fi payload")
	ethernet := udpFrame(t, "192.168.0.2", "198.51.100.1", 51000, 30031, payload)
	binary.BigEndian.PutUint16(ethernet[16:18], uint16(len(ethernet)-14))
	wifi := make([]byte, 26)
	wifi[0], wifi[1] = 0x88, 0x02
	wifi = append(wifi, 0xaa, 0xaa, 0x03, 0, 0, 0, 0x08, 0)
	wifi = append(wifi, ethernet[14:]...)

	block := func(kind uint32, body []byte) []byte {
		size := uint32(12 + ((len(body) + 3) &^ 3))
		data := make([]byte, size)
		binary.LittleEndian.PutUint32(data, kind)
		binary.LittleEndian.PutUint32(data[4:], size)
		copy(data[8:], body)
		binary.LittleEndian.PutUint32(data[size-4:], size)
		return data
	}
	section := block(0x0a0d0d0a, []byte{0x4d, 0x3c, 0x2b, 0x1a, 1, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255})
	intf := block(1, []byte{1, 0, 0, 0, 255, 255, 0, 0}) // Ethernet link type.
	packet := make([]byte, 20)
	binary.LittleEndian.PutUint32(packet[12:], uint32(len(wifi)))
	binary.LittleEndian.PutUint32(packet[16:], uint32(len(wifi)))
	capture := append(append(section, intf...), block(6, append(packet, wifi...))...)
	path := filepath.Join(t.TempDir(), "wifi.pcapng")
	if err := os.WriteFile(path, capture, 0o600); err != nil {
		t.Fatal(err)
	}
	packets, summary, err := readSelectedPCAPNG(path)
	if err != nil {
		t.Fatal(err)
	}
	key, selected, _ := selectPrimaryUDPFlow(packets, 30031)
	if summary.SourcePackets != 1 || summary.SelectedPackets != 1 || key.dport != 30031 ||
		len(selected) != 1 || !bytes.Equal(selected[0].data, payload) {
		t.Fatalf("expected Wi-Fi UDP flow, got selection %+v, port %d and %d UDP packets", summary, key.dport, len(selected))
	}
}

func TestSelectPrimaryUDPFlowFiltersNoiseAndChoosesLargest(t *testing.T) {
	packets := []packet{
		{ts: 1, data: udpFrame(t, "10.0.0.2", "8.8.8.8", 51000, 53, []byte("ignored dns"))},
		{ts: 2, data: udpFrame(t, "10.0.0.2", "20.1.1.1", 51000, 30031, []byte("small"))},
		{ts: 3, data: udpFrame(t, "10.0.0.2", "20.1.1.2", 51001, 30032, []byte("largest payload"))},
	}
	key, selected, payloadBytes := selectPrimaryUDPFlow(packets, 0)
	if key.dport != 30032 || len(selected) != 1 || payloadBytes != len("largest payload") {
		t.Fatalf("unexpected selected flow: %#v, packets=%d bytes=%d", key, len(selected), payloadBytes)
	}
}

func TestSelectPrimaryUDPFlowPrefersUnrealGameFlowOverLargerNoise(t *testing.T) {
	// Zero bits parse as empty Unreal bunches; the final set bit terminates the packet.
	unreal := make([]byte, 16)
	unreal[15] = 0x80
	noise := make([]byte, 400)
	for index := range noise {
		noise[index] = 0xff
	}
	packets := []packet{
		{ts: 1, data: udpFrame(t, "10.0.0.2", "104.0.0.1", 51000, 19318, noise)},
		{ts: 2, data: udpFrame(t, "10.0.0.2", "35.0.0.1", 51001, 30140, unreal)},
	}
	key, selected, _ := selectPrimaryUDPFlow(packets, 0)
	if key.dport != 30140 || len(selected) != 1 {
		t.Fatalf("selected %#v with %d packets, want the Unreal flow", key, len(selected))
	}
}

func TestMeasureUDPFlow(t *testing.T) {
	packets := []timedUDPPacket{{ts: 10, data: make([]byte, 4)}, {ts: 10.05, data: make([]byte, 7)}, {ts: 10.2, data: make([]byte, 2)}}
	largest, peak, at := measureUDPFlow(packets)
	if largest != 7 || peak != 11 || at != 0 {
		t.Fatalf("measureUDPFlow() = largest %d, peak %d at %f", largest, peak, at)
	}
}

func TestScannerPacketSelectionPreservesSupportedTransports(t *testing.T) {
	udp := udpFrame(t, "10.0.0.2", "20.1.1.1", 51000, 30031, []byte("synthetic"))
	if !scannerPacket(udp) {
		t.Fatal("game UDP filtered out")
	}
	tcp := append([]byte(nil), udp...)
	tcp[23] = 6
	if !scannerPacket(tcp) {
		t.Fatal("game TCP filtered out")
	}
	binary.BigEndian.PutUint16(tcp[34:36], 443)
	binary.BigEndian.PutUint16(tcp[36:38], 51000)
	if scannerPacket(tcp) {
		t.Fatal("unrelated HTTPS retained")
	}
	if scannerPacket([]byte{1, 2, 3}) {
		t.Fatal("truncated frame retained")
	}
}

func udpFrame(t *testing.T, source, destination string, sourcePort, destinationPort uint16, payload []byte) []byte {
	t.Helper()
	frame := make([]byte, 14+20+8+len(payload))
	binary.BigEndian.PutUint16(frame[12:14], 0x0800)
	ip := frame[14:]
	ip[0], ip[9] = 0x45, 17
	copy(ip[12:16], net.ParseIP(source).To4())
	copy(ip[16:20], net.ParseIP(destination).To4())
	udp := ip[20:]
	binary.BigEndian.PutUint16(udp[0:2], sourcePort)
	binary.BigEndian.PutUint16(udp[2:4], destinationPort)
	binary.BigEndian.PutUint16(udp[4:6], uint16(8+len(payload)))
	copy(udp[8:], payload)
	return frame
}
