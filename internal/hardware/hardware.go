// Package hardware describes machines and graphics cards independently of the
// vendor. Real readers (AMD, Nvidia) and the simulation both produce these types.
package hardware

// Card is one graphics card. Pointer fields are nil when the value cannot be
// read. The UI must then say "not available" and never show zero instead.
type Card struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Lost      bool     `json:"lost"`
	Asleep    bool     `json:"asleep"` // readings are missing because the card sleeps
	VRAMTotal *int64   `json:"vramTotalMiB"`
	VRAMUsed  *int64   `json:"vramUsedMiB"`
	TempC     *float64 `json:"tempC"`
	PowerW    *float64 `json:"powerW"`
	LoadPct   *float64 `json:"loadPct"`
	VoltageV  *float64 `json:"voltageV"` // voltage of the graphics chip
	FanRPM    *float64 `json:"fanRpm"`
	Link      string   `json:"link"`
	OtherMiB  int64    `json:"-"`         // memory used by programs that are not ours
	Promised  int64    `json:"-"`         // memory that a picture will take, also before it does
	Reserved  bool     `json:"reserved"`  // kept free for pictures
	Net       bool     `json:"net"`       // belongs to another computer in the home network
	Away      bool     `json:"away"`      // that computer does not answer
	Place     string   `json:"place"`     // name of that computer
	FanSet    bool     `json:"fanSet"`    // the fans may be set
	FanMin    int      `json:"fanMin"`    // least speed in percent, 0: the card decides
	FanFailed bool     `json:"fanFailed"` // the wish could not be set, the card decides
}

// Machine is one computer. Every card, model and job belongs to a machine, so
// that further computers can be added later without changing the data model.
type Machine struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	RAMTotal int64    `json:"ramTotalMiB"`
	RAMUsed  int64    `json:"ramUsedMiB"`
	RAMOther int64    `json:"-"` // of that used by programs that are not ours
	CPUName  string   `json:"cpuName"`
	CPUPct   *float64 `json:"cpuPct"` // load of all cores together, nil until measured
	Cards    []Card   `json:"cards"`
}
