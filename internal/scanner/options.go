package scanner

// Options controls a command-line capture or offline replay.
type Options struct {
	Input                string
	JSON                 bool
	Capture              string
	DumpUDP              string
	EquipmentCatalog     string
	InventoryOutput      string
	CharactersOutput     string
	CharacterProbeOutput string
	CharacterCatalog     string
	ArcsOutput           string
	ArcCatalog           string
	ResourceCatalog      string
	OutputDir            string
	LoginCapture         bool
	CaptureRoot          string
	ReplayGuided         bool
	RetainCapture        bool
	StopPktmonFirst      bool
	LoginSeconds         int
	CancelFile           string
	ScanLog              string
}
