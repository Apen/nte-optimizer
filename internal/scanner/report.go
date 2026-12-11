package scanner

import (
	"fmt"
	"io"
	"strings"

	"nte-optimizer/internal/nte"
	"nte-optimizer/internal/scanlog"
)

type blockReport struct {
	Frame           int      `json:"frame"`
	CompressedBytes int      `json:"compressedBytes"`
	DecodedBytes    int      `json:"decodedBytes"`
	Markers         []string `json:"markers,omitempty"`
	Records         []string `json:"records,omitempty"`
}
type report struct {
	Input                string        `json:"input"`
	RawPackets           int           `json:"rawPackets"`
	UniquePackets        int           `json:"uniquePackets"`
	DuplicateAppearances int           `json:"duplicateAppearances"`
	TCPFlow              string        `json:"tcpFlow"`
	TCPSegments          int           `json:"tcpSegments"`
	TCPReassembledBytes  int           `json:"tcpReassembledBytes"`
	Frames               int           `json:"frames"`
	LZ4BlocksDecoded     int           `json:"lz4BlocksDecoded"`
	LargestDecodedBlock  int           `json:"largestDecodedBlock"`
	Blocks               []blockReport `json:"blocks"`
	UDP                  udpReport     `json:"udp"`
}

type udpReport struct {
	writeDiagnostic      func(scanlog.Event) error
	diagnosticErr        error
	Diagnostics          []scanlog.Event      `json:"-"`
	FurnitureLevels      []nte.FurnitureLevel `json:"furnitureLevels,omitempty"`
	PukaTrainingRank     *uint32              `json:"pukaTrainingRank,omitempty"`
	Flow                 string               `json:"flow"`
	Packets              int                  `json:"packets"`
	PayloadBytes         int                  `json:"payloadBytes"`
	LargestPacket        int                  `json:"largestPacket"`
	PeakBurstBytes       int                  `json:"peakBurstBytes100ms"`
	PeakAtSeconds        float64              `json:"peakAtSeconds"`
	Readable             []string             `json:"readableStrings,omitempty"`
	UnrealPackets        int                  `json:"unrealPackets"`
	UnrealBunches        int                  `json:"unrealBunches"`
	PartialBunches       int                  `json:"partialBunches"`
	Channels             []uint32             `json:"channels,omitempty"`
	Assemblies           int                  `json:"reassembledMessages"`
	AssemblyBytes        int                  `json:"reassembledBytes"`
	AssemblyHints        []string             `json:"reassembledHints,omitempty"`
	UniqueAssemblies     int                  `json:"uniqueReassembledMessages"`
	UniqueAssemblyBytes  int                  `json:"uniqueReassembledBytes"`
	ExportNames          []string             `json:"exportNames,omitempty"`
	ExportBunches        int                  `json:"exportBunches"`
	ExportParseSuccess   int                  `json:"exportParseSuccess"`
	InventoryGUIDs       []uint32             `json:"inventoryGuids,omitempty"`
	InventoryPayloads    int                  `json:"inventoryPayloads"`
	InventoryBytes       int                  `json:"inventoryPayloadBytes"`
	RPC256               int                  `json:"rpc256"`
	RPC256Decoded        int                  `json:"rpc256Decoded"`
	RPC256Owners         []uint32             `json:"rpc256Owners,omitempty"`
	InventoryProperties  []string             `json:"inventoryProperties,omitempty"`
	InventoryGUIDHits    int                  `json:"inventoryGuidBitHits"`
	InventoryHitChannels []uint32             `json:"inventoryHitChannels,omitempty"`
	AtkAddValues         []int                `json:"atkAddValues,omitempty"`
	InventoryContainers  int                  `json:"inventoryContainers"`
	InventoryChildren    []string             `json:"inventoryChildren,omitempty"`
	DecodedItems         int                  `json:"decodedItems"`
	Items                []inventoryItem      `json:"items,omitempty"`
	Characters           []characterItem      `json:"characters,omitempty"`
	Weapons              []weaponItem         `json:"weapons,omitempty"`
	Resources            []resourceItem       `json:"resources,omitempty"`
	CharacterProbes      []characterProbe     `json:"characterProbes,omitempty"`
}

func printReport(output io.Writer, r report) {
	fmt.Fprintf(output, "NTE scanner\nCapture: %s\npktmon packets: %d raw, %d unique (%d duplicates)\nFlow: %s\nReassembled TCP: %d bytes (%d segments)\nFrames: %d\nDecoded LZ4 blocks: %d\nLargest block: %d bytes\n", r.Input, r.RawPackets, r.UniquePackets, r.DuplicateAppearances, r.TCPFlow, r.TCPReassembledBytes, r.TCPSegments, r.Frames, r.LZ4BlocksDecoded, r.LargestDecodedBlock)
	fmt.Fprintf(output, "Primary UDP flow: %s\nUDP: %d packets, %d payload bytes; largest packet %d; 100 ms peak %d bytes at +%.3fs\n", r.UDP.Flow, r.UDP.Packets, r.UDP.PayloadBytes, r.UDP.LargestPacket, r.UDP.PeakBurstBytes, r.UDP.PeakAtSeconds)
	if len(r.UDP.Readable) > 0 {
		fmt.Fprintf(output, "UDP strings: %s\n", strings.Join(r.UDP.Readable, ", "))
	}
	fmt.Fprintf(output, "Recognized Unreal data: %d packets, %d bunches, %d fragments; channels: %v\n", r.UDP.UnrealPackets, r.UDP.UnrealBunches, r.UDP.PartialBunches, r.UDP.Channels)
	fmt.Fprintf(output, "Reassembled fragmented messages: %d (%d bytes), including %d unique (%d bytes); hints: %v\n", r.UDP.Assemblies, r.UDP.AssemblyBytes, r.UDP.UniqueAssemblies, r.UDP.UniqueAssemblyBytes, r.UDP.AssemblyHints)
	if len(r.UDP.ExportNames) > 0 {
		fmt.Fprintf(output, "Exports Unreal (%d): %s\n", len(r.UDP.ExportNames), strings.Join(r.UDP.ExportNames, ", "))
	}
	fmt.Fprintf(output, "Export-marked blocks: %d; decoded blocks: %d\n", r.UDP.ExportBunches, r.UDP.ExportParseSuccess)
	fmt.Fprintf(output, "InventoryComponent GUID: %v\n", r.UDP.InventoryGUIDs)
	fmt.Fprintf(output, "InventoryComponent payloads: %d blocks (%d bytes)\n", r.UDP.InventoryPayloads, r.UDP.InventoryBytes)
	fmt.Fprintf(output, "RPC PlayerState/256: %d, decoded containers: %d, owners: %v; inventory properties: %v\n", r.UDP.RPC256, r.UDP.RPC256Decoded, r.UDP.RPC256Owners, r.UDP.InventoryProperties)
	fmt.Fprintf(output, "Bit-exact inventory GUID references: %d; channels: %v\n", r.UDP.InventoryGUIDHits, r.UDP.InventoryHitChannels)
	fmt.Fprintf(output, "Decoded Hotta Inventory containers: %d\n", r.UDP.InventoryContainers)
	fmt.Fprintf(output, "InventoryComponent child export objects: %d\n", len(r.UDP.InventoryChildren))
	fmt.Fprintf(output, "Decoded equipment items: %d\n", r.UDP.DecodedItems)
	fmt.Fprintf(output, "Decoded characters: %d\n", len(r.UDP.Characters))
	fmt.Fprintf(output, "Decoded Arcs: %d\n", len(r.UDP.Weapons))
	fmt.Fprintf(output, "Decoded resources: %d\n", len(r.UDP.Resources))
	for _, b := range r.Blocks {
		if len(b.Markers) > 0 {
			fmt.Fprintf(output, "  frame %d: %d -> %d bytes; components: %s\n", b.Frame, b.CompressedBytes, b.DecodedBytes, strings.Join(b.Markers, ", "))
		}
		if len(b.Records) > 0 {
			fmt.Fprintf(output, "  records frame %d (%d): %s\n", b.Frame, len(b.Records), strings.Join(b.Records, ", "))
		}
	}
}
