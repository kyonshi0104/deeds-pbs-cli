package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed catalog.json
var catalogJSON []byte

//go:embed pins.json
var pinsJSON []byte

type Entry struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

type PinOffset struct {
	Pin   int32  `json:"pin"`
	DX    int32  `json:"dx"`
	DY    int32  `json:"dy"`
	IsIn  bool   `json:"is_in"`
	IsBus bool   `json:"is_bus,omitempty"`
	Label string `json:"label"`
}

// Rect represents a component's bounding box relative to its (x, y) origin.
type Rect struct {
	MinX int32 `json:"min_x"`
	MinY int32 `json:"min_y"`
	MaxX int32 `json:"max_x"`
	MaxY int32 `json:"max_y"`
}

type Catalog struct {
	VersionsSeen []string               `json:"versions_seen"`
	Types        map[string]Entry       `json:"types"`
	byID         map[uint16]Entry
	byAlias      map[string]uint16
	pinsByID     map[uint16][]PinOffset
}

var defaultCatalog *Catalog

func Default() *Catalog {
	if defaultCatalog != nil {
		return defaultCatalog
	}
	c := &Catalog{
		byID:     make(map[uint16]Entry),
		byAlias:  make(map[string]uint16),
		pinsByID: make(map[uint16][]PinOffset),
	}
	if err := json.Unmarshal(catalogJSON, c); err != nil {
		panic(fmt.Sprintf("failed to parse embedded catalog.json: %v", err))
	}
	if err := c.LoadPinsJSON(pinsJSON); err != nil {
		panic(fmt.Sprintf("failed to parse embedded pins.json: %v", err))
	}
	// Populate rule-generated multi-input gates (2,3,4,5,6,8 inputs)
	gateFamilies := []struct {
		name string
		base uint16
	}{
		{"AND", 0x1100},
		{"NAND", 0x1200},
		{"OR", 0x1300},
		{"NOR", 0x1400},
		{"XOR", 0x1500},
		{"XNOR", 0x7800},
	}
	for _, gf := range gateFamilies {
		for _, n := range []uint16{2, 3, 4, 5, 6, 8} {
			id := gf.base + (n << 4)
			key := fmt.Sprintf("0x%04x", id)
			if _, ok := c.Types[key]; !ok {
				c.Types[key] = Entry{Name: fmt.Sprintf("%s%d", gf.name, n), Category: "gate"}
			}
			// Generate verified symmetric multi-input gate pin layout
			if _, ok := c.pinsByID[id]; !ok {
				c.pinsByID[id] = makeMultiInputGatePins(int(n))
			}
		}
	}
	// Populate rule-generated bus gates & tristate
	busWidths := []struct {
		bits int
		off  uint16
	}{{4, 0x00}, {8, 0x20}, {16, 0x40}, {32, 0x80}}
	for _, bf := range []struct {
		name string
		base uint16
	}{{"NOT", 0x7300}, {"AND", 0x7400}, {"OR", 0x7500}, {"XOR", 0x7600}} {
		for _, w := range busWidths {
			id := bf.base + w.off
			key := fmt.Sprintf("0x%04x", id)
			if _, ok := c.Types[key]; !ok {
				c.Types[key] = Entry{Name: fmt.Sprintf("%s %dbit bus", bf.name, w.bits), Category: "gate"}
			}
		}
	}

	for hexKey, entry := range c.Types {
		var id uint16
		if _, err := fmt.Sscanf(hexKey, "0x%x", &id); err == nil {
			c.byID[id] = entry
			c.byAlias[strings.ToUpper(entry.Name)] = id
		}
	}
	// Convenient short aliases for netlist builder
	shortAliases := map[string]uint16{
		"INPUT":      0x03b0,
		"SWITCH":     0x03b0,
		"CLOCK":      0x03a0,
		"PUSHBUTTON": 0x0fa0,
		"RESET":      0x0fb0,
		"DIP4":       0x0af0,
		"DIP8":       0x0ab0,
		"HEX4":       0x6000,
		"HEX8":       0x6020,
		"OUTPUT":     0x03e0,
		"LED":        0x03e0,
		"7SEG":       0x0480,
		"HEXDISP4":   0x0400,
		"HEXDISP8":   0x0ad0,
		"NOT":        0x1010,
		"BUF":        0x1000,
		"TSBUF":      0x1700,
		"TSNOT":      0x1800,
		"TSBIDIR":    0x1900,
		"AND":        0x1120,
		"NAND":       0x1220,
		"OR":         0x1320,
		"NOR":        0x1420,
		"XOR":        0x1520,
		"XNOR":       0x7820,
		"WIRE":       0x0380,
		"JUNC":       0x0390,
		"BUS":        0x0c80,
		"TAP":        0x0cb0,
		"SPLIT":      0x0cc0,
		"CONST0":     0x03d0,
		"CONST1":     0x03c0,
		"DPET":       0x2100,
		"D_PET":      0x2100,
		"DFF":        0x2100,
		"DNET":       0x2110,
		"D_NET":      0x2110,
		"EPET":       0x2120,
		"E_PET":      0x2120,
		"ENET":       0x2130,
		"E_NET":      0x2130,
		"JKPET":      0x2150,
		"JK_PET":     0x2150,
		"JKFF":       0x2150,
		"JKNET":      0x2160,
		"JK_NET":     0x2160,
		"SR":         0x2220,
		"SRFF":       0x2220,
		"SRLATCH":    0x2230,
		"SR_LATCH":   0x2230,
		"DLATCH":     0x2250,
		"D_LATCH":    0x2250,
		"MUX2":       0x4010,
		"MUX4":       0x4020,
		"MUX16":      0x4040,
		"DMX2":       0x4110,
		"DEMUX2":     0x4110,
		"DMX4":       0x4120,
		"DEMUX4":     0x4120,
		"DMX8":       0x4130,
		"DEMUX8":     0x4130,
		"DMX16":      0x4140,
		"DEMUX16":    0x4140,
		"DMX32":      0x4150,
		"DEMUX32":    0x4150,
		"DEC32":      0x4250,
		"HA":         0x46e0,
		"FA":         0x46f0,
	}
	for k, v := range shortAliases {
		c.byAlias[k] = v
	}
	defaultCatalog = c
	return c
}

func (c *Catalog) Lookup(typeID uint16) (Entry, bool) {
	e, ok := c.byID[typeID]
	return e, ok
}

func (c *Catalog) Name(typeID uint16) string {
	if e, ok := c.byID[typeID]; ok {
		return e.Name
	}
	return fmt.Sprintf("UNKNOWN_0x%04x", typeID)
}

func (c *Catalog) ResolveAlias(name string) (uint16, bool) {
	u := strings.ToUpper(strings.TrimSpace(name))
	if id, ok := c.byAlias[u]; ok {
		return id, true
	}
	var id uint16
	if strings.HasPrefix(u, "0X") {
		if _, err := fmt.Sscanf(u, "0X%X", &id); err == nil {
			return id, true
		}
	}
	return 0, false
}

// LoadPinsJSON merges pin definitions from JSON bytes (map of "0xXXXX" -> []PinOffset).
func (c *Catalog) LoadPinsJSON(raw []byte) error {
	var m map[string][]PinOffset
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	for hexKey, pins := range m {
		var id uint16
		if _, err := fmt.Sscanf(hexKey, "0x%x", &id); err != nil {
			return fmt.Errorf("invalid type key %q in pins json", hexKey)
		}
		c.pinsByID[id] = pins
	}
	return nil
}

// AllPins returns a copy of all registered pin layouts keyed by "0xXXXX".
func (c *Catalog) AllPins() map[string][]PinOffset {
	out := make(map[string][]PinOffset, len(c.pinsByID))
	for id, pins := range c.pinsByID {
		cp := make([]PinOffset, len(pins))
		copy(cp, pins)
		out[fmt.Sprintf("0x%04x", id)] = cp
	}
	return out
}

// BoundingBox returns the component's occupied body rectangle relative to (x, y) at the given orient.
// Pins sit just outside this rectangle so wires can attach to pins without crossing the component body.
func BoundingBox(typeID uint16, orient uint32) Rect {
	var base Rect
	switch {
	case typeID == 0x03b0 || typeID == 0x03a0 || typeID == 0x0fa0 || typeID == 0x0fb0:
		// 1-bit input switch / clock / push-button / reset (pin at +14, -4)
		base = Rect{MinX: -2, MinY: -10, MaxX: 12, MaxY: 2}
	case typeID == 0x03e0:
		// 1-bit output indicator (pin at -6, -4)
		base = Rect{MinX: -4, MinY: -10, MaxX: 8, MaxY: 2}
	case typeID == 0x0480:
		// 7-Segment Display (top pins at dy=-16, bottom pins at dy=0)
		base = Rect{MinX: 0, MinY: -14, MaxX: 10, MaxY: -2}
	case typeID == 0x0400:
		// Hex Display 4-bit (pins at dx=-2, dy=-8..-2)
		base = Rect{MinX: 0, MinY: -10, MaxX: 10, MaxY: 0}
	case typeID == 0x0ad0:
		// Dual Hex Display 8-bit (pins at dx=-2, dy=-16..-2)
		base = Rect{MinX: 0, MinY: -18, MaxX: 10, MaxY: 0}
	case typeID >= 0x2100 && typeID <= 0x2250:
		// Flip-Flops & Latches (left pins -2, right pins +14, top -14, bottom +2)
		base = Rect{MinX: 0, MinY: -12, MaxX: 12, MaxY: 0}
	case typeID == 0x46e0 || typeID == 0x46f0:
		// Half Adder / Full Adder (left Co -2, right Ci +18, top A/B -14, bottom S +2)
		base = Rect{MinX: 0, MinY: -12, MaxX: 16, MaxY: 0}
	case (typeID >= 0x4010 && typeID <= 0x4250):
		// MUX / DEMUX / Decoders (left pins -2, right pins maxX, bottom select/en +2)
		if pins, ok := PinOffsets(typeID, 0); ok && len(pins) > 0 {
			maxX, minY := pins[0].DX, pins[0].DY
			for _, p := range pins[1:] {
				if p.DX > maxX {
					maxX = p.DX
				}
				if p.DY < minY {
					minY = p.DY
				}
			}
			base = Rect{MinX: 0, MinY: minY - 2, MaxX: maxX - 2, MaxY: 0}
		} else {
			base = Rect{MinX: 0, MinY: -14, MaxX: 12, MaxY: 0}
		}
	case typeID == 0x03c0 || typeID == 0x03d0:
		// Constants '0' / '1'
		base = Rect{MinX: -2, MinY: -4, MaxX: 6, MaxY: 2}
	case typeID == 0x1000 || typeID == 0x1010 || typeID == 0x1700 || typeID == 0x1800 || typeID == 0x1900:
		// 1-input / 3-state 1-bit gates
		base = Rect{MinX: 0, MinY: -8, MaxX: 8, MaxY: -2}
	case (typeID >= 0x1120 && typeID <= 0x1580) || (typeID >= 0x7820 && typeID <= 0x7880):
		// Multi-input gates (2..8 inputs): output at +14,-4, inputs at -2, dy
		n := int((typeID >> 4) & 0xF)
		pairs := n / 2
		minY := int32(-4 - 2*pairs)
		maxY := int32(-4 + 2*pairs)
		if minY > -8 {
			minY = -8
		}
		if maxY < 0 {
			maxY = 0
		}
		base = Rect{MinX: 0, MinY: minY, MaxX: 12, MaxY: maxY}
	default:
		// Generic fallback from pin extents
		if pins, ok := PinOffsets(typeID, 0); ok && len(pins) > 0 {
			minX, maxX := pins[0].DX, pins[0].DX
			minY, maxY := pins[0].DY, pins[0].DY
			for _, p := range pins[1:] {
				if p.DX < minX {
					minX = p.DX
				}
				if p.DX > maxX {
					maxX = p.DX
				}
				if p.DY < minY {
					minY = p.DY
				}
				if p.DY > maxY {
					maxY = p.DY
				}
			}
			base = Rect{MinX: minX + 2, MinY: minY, MaxX: maxX - 2, MaxY: maxY}
			if base.MinX > base.MaxX {
				base.MinX, base.MaxX = 0, 8
			}
		} else {
			base = Rect{MinX: 0, MinY: -8, MaxX: 10, MaxY: 0}
		}
	}

	// Rotate all 4 corners and take axis-aligned bounds
	corners := [][2]int32{
		{base.MinX, base.MinY},
		{base.MaxX, base.MinY},
		{base.MinX, base.MaxY},
		{base.MaxX, base.MaxY},
	}
	rx0, ry0 := RotateOffset(corners[0][0], corners[0][1], orient)
	res := Rect{MinX: rx0, MinY: ry0, MaxX: rx0, MaxY: ry0}
	for _, c := range corners[1:] {
		rx, ry := RotateOffset(c[0], c[1], orient)
		if rx < res.MinX {
			res.MinX = rx
		}
		if rx > res.MaxX {
			res.MaxX = rx
		}
		if ry < res.MinY {
			res.MinY = ry
		}
		if ry > res.MaxY {
			res.MaxY = ry
		}
	}
	return res
}

// PinOffsets returns verified (dx, dy) pin positions for orientation=0 (pointing right),
// rotated to the requested orient (0=Right, 1=Up, 2=Left, 3=Down).
func PinOffsets(typeID uint16, orient uint32) ([]PinOffset, bool) {
	c := Default()
	base, ok := c.pinsByID[typeID]
	if !ok {
		return nil, false
	}
	out := make([]PinOffset, len(base))
	for i, p := range base {
		dx, dy := RotateOffset(p.DX, p.DY, orient)
		out[i] = PinOffset{
			Pin:   p.Pin,
			DX:    dx,
			DY:    dy,
			IsIn:  p.IsIn,
			IsBus: p.IsBus,
			Label: p.Label,
		}
	}
	return out, true
}

// RotateOffset rotates an orient=0 (dx, dy) vector to the given orient (0=Right, 1=Up, 2=Left, 3=Down).
func RotateOffset(dx, dy int32, orient uint32) (int32, int32) {
	switch orient % 4 {
	case 0: // Right
		return dx, dy
	case 1: // Up (90 deg CCW in screen coords where +Y is down)
		return dy, -dx
	case 2: // Left (180 deg)
		return -dx, -dy
	case 3: // Down (90 deg CW)
		return -dy, dx
	default:
		return dx, dy
	}
}

// UnrotateOffset converts an offset measured at `orient` back to canonical orient=0.
func UnrotateOffset(dx, dy int32, orient uint32) (int32, int32) {
	return RotateOffset(dx, dy, (4-(orient%4))%4)
}

// makeMultiInputGatePins constructs the verified Deeds-DcS pin layout for 2,3,4,5,6,8-input gates.
// Output is pin 0 at (+14,-4); odd-input gates have center pin 1 at (-2,-4);
// pairs expand symmetrically outward: (2,3) at (-6,-2), (4,5) at (-8,0), (6,7) at (-10,+2), (8,9) at (-12,+4).
// Input labels in0..in(n-1) are assigned top-to-bottom (ascending dy).
func makeMultiInputGatePins(n int) []PinOffset {
	ins := make([]PinOffset, 0, n)
	if n%2 == 1 {
		ins = append(ins, PinOffset{Pin: 1, DX: -2, DY: -4, IsIn: true})
	}
	pairs := n / 2
	for k := 1; k <= pairs; k++ {
		ins = append(ins,
			PinOffset{Pin: int32(2 * k), DX: -2, DY: int32(-4 - 2*k), IsIn: true},
			PinOffset{Pin: int32(2*k + 1), DX: -2, DY: int32(-4 + 2*k), IsIn: true},
		)
	}
	sort.Slice(ins, func(i, j int) bool { return ins[i].DY < ins[j].DY })
	for i := range ins {
		ins[i].Label = fmt.Sprintf("in%d", i)
	}
	out := make([]PinOffset, 0, n+1)
	out = append(out, PinOffset{Pin: 0, DX: 14, DY: -4, IsIn: false, Label: "out"})
	out = append(out, ins...)
	return out
}
