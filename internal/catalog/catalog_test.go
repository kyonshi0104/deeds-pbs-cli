package catalog

import "testing"

func TestRotateUnrotateRoundTrip(t *testing.T) {
	cases := [][2]int32{{14, -4}, {-2, -6}, {10, -4}, {4, 0}, {-6, -4}}
	for _, pt := range cases {
		for ori := uint32(0); ori < 4; ori++ {
			rx, ry := RotateOffset(pt[0], pt[1], ori)
			ux, uy := UnrotateOffset(rx, ry, ori)
			if ux != pt[0] || uy != pt[1] {
				t.Fatalf("ori=%d: (%d,%d) -> (%d,%d) -> (%d,%d)", ori, pt[0], pt[1], rx, ry, ux, uy)
			}
		}
	}
}

func TestMultiInputGatePins(t *testing.T) {
	cat := Default()
	for _, alias := range []string{"AND2", "AND3", "AND4", "AND5", "AND6", "AND8", "OR4", "XOR3", "XNOR8"} {
		id, ok := cat.ResolveAlias(alias)
		if !ok {
			t.Fatalf("failed to resolve alias %q", alias)
		}
		pins, ok := PinOffsets(id, 0)
		if !ok {
			t.Fatalf("missing pin layout for %q (0x%04x)", alias, id)
		}
		expectedInputs := int((id >> 4) & 0xF)
		if len(pins) != expectedInputs+1 {
			t.Fatalf("%s: got %d pins, want %d", alias, len(pins), expectedInputs+1)
		}
		if pins[0].Pin != 0 || pins[0].IsIn {
			t.Fatalf("%s: pin 0 must be output", alias)
		}
	}
}

func TestSevenSegPinsAndBBox(t *testing.T) {
	id, ok := Default().ResolveAlias("7SEG")
	if !ok || id != 0x0480 {
		t.Fatalf("7SEG resolved to 0x%04x (ok=%v)", id, ok)
	}
	pins, ok := PinOffsets(id, 0)
	if !ok || len(pins) != 8 {
		t.Fatalf("7SEG pins count=%d (ok=%v)", len(pins), ok)
	}
	bb := BoundingBox(id, 0)
	for _, p := range pins {
		insideX := p.DX >= bb.MinX && p.DX <= bb.MaxX
		insideY := p.DY >= bb.MinY && p.DY <= bb.MaxY
		if insideX && insideY {
			t.Fatalf("7SEG pin %s (%d,%d) lies inside bbox %+v", p.Label, p.DX, p.DY, bb)
		}
	}
}

func TestAllRegisteredPinsOutsideBBox(t *testing.T) {
	cat := Default()
	aliases := []string{
		"DFF", "DNET", "EPET", "ENET", "JKFF", "JKNET", "SR", "SRLATCH", "DLATCH",
		"MUX2", "MUX4", "MUX16",
		"DMX2", "DMX4", "DMX8", "DMX16", "DMX32",
		"DEC32", "HA", "FA",
	}
	for _, a := range aliases {
		id, ok := cat.ResolveAlias(a)
		if !ok {
			t.Fatalf("failed to resolve alias %q", a)
		}
		pins, ok := PinOffsets(id, 0)
		if !ok || len(pins) == 0 {
			t.Fatalf("missing pin layout for %s (0x%04x)", a, id)
		}
		bb := BoundingBox(id, 0)
		for _, p := range pins {
			if p.DX >= bb.MinX && p.DX <= bb.MaxX && p.DY >= bb.MinY && p.DY <= bb.MaxY {
				t.Fatalf("%s (0x%04x) pin %s (%d,%d) lies inside bbox %+v", a, id, p.Label, p.DX, p.DY, bb)
			}
		}
	}
}
