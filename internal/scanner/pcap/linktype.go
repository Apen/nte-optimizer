package pcap

import "encoding/binary"

// NormalizePacketMonitorFrame applies the same link-layer handling used for
// Packet Monitor files to a frame from its live stream.
func NormalizePacketMonitorFrame(data []byte) []byte {
	frame, _ := normalizeFrame(linkTypeEthernet, data, nil)
	return frame
}

// On Wi-Fi adapters pktmon can record native 802.11 frames while labelling the
// interface as Ethernet. The decoders expect Ethernet II, so 802.11 data and
// raw IP frames are rewritten with an Ethernet header. Invalid raw IP is
// discarded. Pktmon can retain the Protected flag after decrypting a frame.

const (
	linkTypeEthernet  = 1
	linkTypeRaw       = 101
	linkTypeIEEE80211 = 105
	linkTypeIPv4      = 228
	linkTypeIPv6      = 229
)

func linkTypeFormatKey(linkType uint16) string {
	switch linkType {
	case linkTypeEthernet:
		return "link_type_ethernet"
	case linkTypeIEEE80211:
		return "link_type_ieee80211"
	case linkTypeRaw, linkTypeIPv4, linkTypeIPv6:
		return "link_type_raw_ip"
	}
	return "link_type_other"
}

func plausibleEtherType(t uint16) bool {
	switch t {
	case 0x0800, 0x86dd, 0x0806, 0x8100, 0x88a8, 0x88cc, 0x888e:
		return true
	}
	return false
}

const (
	frameEthernet     = "frame_ethernet"
	frameIEEE80211    = "frame_ieee80211"
	frameRawIP        = "frame_raw_ip"
	frameUnrecognised = "frame_unrecognised"
)

// normalizeFrame returns the frame as Ethernet II, using scratch for any copy,
// and its format counter key. Invalid raw IP has no frame to pass to the decoder.
func normalizeFrame(linkType uint16, data []byte, scratch []byte) (frame []byte, kind string) {
	switch linkType {
	case linkTypeRaw, linkTypeIPv4, linkTypeIPv6:
		etherType := validIPHeader(data)
		if etherType == 0 || (linkType == linkTypeIPv4 && etherType != 0x0800) || (linkType == linkTypeIPv6 && etherType != 0x86dd) {
			return nil, frameUnrecognised
		}
		return withEthernetHeader(scratch, nil, nil, etherType, data), frameRawIP
	case linkTypeIEEE80211:
		if out, ok := ieee80211ToEthernet(data, scratch, false); ok {
			return out, frameIEEE80211
		}
	case linkTypeEthernet:
		var etherType uint16
		if len(data) >= 14 {
			etherType = binary.BigEndian.Uint16(data[12:14])
			if validIPHeader(data[14:]) == etherType && etherType != 0 {
				return data, frameEthernet
			}
		}
		// In a native Wi-Fi frame, bytes 12-13 belong to a MAC address.
		// An EtherType alone is not enough to rule out a Wi-Fi frame.
		if out, ok := ieee80211ToEthernet(data, scratch, true); ok {
			return out, frameIEEE80211
		}
		if plausibleEtherType(etherType) {
			return data, frameEthernet
		}
		if etherType := validIPHeader(data); etherType != 0 {
			return withEthernetHeader(scratch, nil, nil, etherType, data), frameRawIP
		}
	}
	return data, frameUnrecognised
}

func validIPHeader(data []byte) uint16 {
	if len(data) < 20 {
		return 0
	}
	switch data[0] >> 4 {
	case 4:
		headerLength := int(data[0]&0x0f) * 4
		totalLength := int(binary.BigEndian.Uint16(data[2:4]))
		if headerLength >= 20 && totalLength >= headerLength && totalLength <= len(data) {
			return 0x0800
		}
	case 6:
		if len(data) >= 40 && 40+int(binary.BigEndian.Uint16(data[4:6])) <= len(data) {
			return 0x86dd
		}
	}
	return 0
}

// ieee80211ToEthernet converts an unencrypted 802.11 data frame carrying an
// LLC/SNAP header into Ethernet II.
func ieee80211ToEthernet(d []byte, scratch []byte, pktmon bool) ([]byte, bool) {
	if len(d) < 24 {
		return nil, false
	}
	fc0, fc1 := d[0], d[1]
	protected := fc1&0x40 != 0
	if fc0&0x0f != 0x08 || (protected && !pktmon) {
		return nil, false
	}
	subtype := fc0 >> 4
	if subtype&4 != 0 { // null / no-data subtypes
		return nil, false
	}
	toDS, fromDS := fc1&1 != 0, fc1&2 != 0
	hdr := 24
	if toDS && fromDS {
		hdr += 6
	}
	if subtype&8 != 0 { // QoS
		hdr += 2
		if fc1&0x80 != 0 { // HT control
			hdr += 4
		}
	}
	if len(d) < hdr+8 {
		return nil, false
	}
	llc := d[hdr : hdr+8]
	if llc[0] != 0xaa || llc[1] != 0xaa || llc[2] != 0x03 || llc[3] != 0 || llc[4] != 0 || (llc[5] != 0 && llc[5] != 0xf8) {
		return nil, false
	}
	etherType := binary.BigEndian.Uint16(llc[6:8])
	if !plausibleEtherType(etherType) {
		return nil, false
	}
	// An Ethernet-labelled Pktmon frame may already contain decrypted IP data.
	// Require both the SNAP header and a complete matching IP header in this case.
	if protected && (etherType != 0x0800 && etherType != 0x86dd || validIPHeader(d[hdr+8:]) != etherType) {
		return nil, false
	}
	addr1, addr2, addr3 := d[4:10], d[10:16], d[16:22]
	dst, src := addr1, addr2
	switch {
	case toDS && !fromDS:
		dst = addr3
	case !toDS && fromDS:
		src = addr3
	case toDS && fromDS:
		dst, src = addr3, d[24:30]
	}
	return withEthernetHeader(scratch, dst, src, etherType, d[hdr+8:]), true
}

func withEthernetHeader(scratch, dst, src []byte, etherType uint16, payload []byte) []byte {
	n := 14 + len(payload)
	if cap(scratch) < n {
		scratch = make([]byte, n)
	}
	out := scratch[:n]
	for i := 0; i < 12; i++ {
		out[i] = 0
	}
	copy(out[0:6], dst)
	copy(out[6:12], src)
	binary.BigEndian.PutUint16(out[12:14], etherType)
	copy(out[14:], payload)
	return out
}
