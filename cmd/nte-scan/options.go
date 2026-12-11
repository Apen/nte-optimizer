package main

import (
	"flag"

	"nte-optimizer/internal/scanner"
)

func bindScannerFlags(flags *flag.FlagSet, o *scanner.Options) {
	flags.StringVar(&o.Input, "input", "nte-login.pcapng", "capture PCAPNG")
	flags.BoolVar(&o.JSON, "json", false, "print JSON output")
	flags.StringVar(&o.Capture, "capture", "", "start an interactive capture with this name")
	flags.StringVar(&o.DumpUDP, "dump-udp", "", "directory for reconstructed UDP messages")
	flags.StringVar(&o.EquipmentCatalog, "catalog", "equipment.json", "NTE equipment.json catalog")
	flags.StringVar(&o.InventoryOutput, "inventory-out", "", "write decoded equipment to this JSON file")
	flags.StringVar(&o.CharactersOutput, "characters-out", "", "write decoded characters to this JSON file")
	flags.StringVar(&o.CharacterProbeOutput, "character-probe-out", "", "write unknown character fields to this JSON file")
	flags.StringVar(&o.CharacterCatalog, "character-catalog", "characters.json", "NTE characters.json catalog")
	flags.StringVar(&o.ArcsOutput, "weapons-out", "", "write decoded Arcs to this JSON file")
	flags.StringVar(&o.ArcCatalog, "fork-catalog", "forks.json", "NTE forks.json catalog")
	flags.StringVar(&o.ResourceCatalog, "resource-catalog", "resources.json", "NTE resources.json catalog")
	flags.StringVar(&o.OutputDir, "output-dir", "", "write all domain JSON files to this directory")
	flags.BoolVar(&o.LoginCapture, "login-capture", false, "capture login traffic and export all JSON files")
	flags.StringVar(&o.CaptureRoot, "capture-root", "", "place temporary guided capture files in the input subdirectory of this directory")
	flags.BoolVar(&o.ReplayGuided, "replay-guided", false, "validate an existing PCAPNG using guided UDP recovery and write only the diagnostic log")
	flags.BoolVar(&o.RetainCapture, "retain-capture", false, "keep a private PCAPNG copy outside temporary input for offline diagnosis")
	flags.BoolVar(&o.StopPktmonFirst, "stop-pktmon-first", false, "stop all Pktmon collection before a user-requested recovery scan")
	flags.IntVar(&o.LoginSeconds, "login-seconds", 30, "maximum guided capture duration")
	flags.StringVar(&o.CancelFile, "cancel-file", "", "file used to signal capture cancellation")
	flags.StringVar(&o.ScanLog, "scan-log", "", "local privacy-safe scan diagnostic file")
}
