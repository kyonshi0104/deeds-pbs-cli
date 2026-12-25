package pbs

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestMarshalParseRoundTripV1026(t *testing.T) {
	ex := int32(7)
	orig := &Circuit{
		Version:    "1.026",
		HeaderText: "d-DcS Circuit File (V= 1.026)\r\n",
		Objects: []Object{
			{
				TypeID: TypeInputSw,
				ID:     0x0010,
				Orient: 0,
				X1:     4, Y1: 16, X2: -1, Y2: -1, U1: -1,
				PadHex: "0000ffff",
				Label:  "15_char_label!!", // 15 bytes: triggers 00 00 ff ff 0f 00 00 00 boundary edge case
				Pins:   []PinConn{{LocalPin: 0, RemotePin: 1, Flags: 0x00, RemoteType: TypeWire, RemoteID: 0x0020}},
			},
			{
				TypeID: TypeWire,
				ID:     0x0020,
				Orient: 4,
				X1:     18, Y1: 12, X2: 30, Y2: 12, U1: 1,
				PadHex: "0000ffff",
				Pins: []PinConn{
					{LocalPin: 1, RemotePin: 0, Flags: 0x00, RemoteType: TypeInputSw, RemoteID: 0x0010},
					{LocalPin: 2, RemotePin: 1, Flags: 0x00, RemoteType: TypeJunction, RemoteID: 0x0030},
				},
			},
			{
				TypeID:    TypeJunction,
				ID:        0x0030,
				Orient:    3,
				JuncExtra: &ex,
				X1:        30, Y1: 12, X2: -1, Y2: -1, U1: -1,
				PadHex: "0000ffff",
				Pins:   []PinConn{{LocalPin: 1, RemotePin: 2, Flags: 0x00, RemoteType: TypeWire, RemoteID: 0x0020}},
			},
		},
	}

	b1, err := Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	parsed, err := Parse(b1)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(parsed.Objects) != 3 {
		t.Fatalf("got %d objects, want 3", len(parsed.Objects))
	}
	if parsed.Objects[0].Label != "15_char_label!!" {
		t.Fatalf("label mismatch: got %q", parsed.Objects[0].Label)
	}
	b2, err := Marshal(parsed)
	if err != nil {
		t.Fatalf("re-Marshal failed: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("round-trip bytes mismatch: len %d vs %d", len(b1), len(b2))
	}
}

func TestMarshalParseRoundTripV1043AndBusHelpers(t *testing.T) {
	sig := hex.EncodeToString(make([]byte, 33))
	tail := hex.EncodeToString(make([]byte, 20))
	orig := &Circuit{
		Version:    "1.043",
		HeaderText: "d-DcS Circuit File (V= 1.043)\r\n",
		Objects: []Object{
			{
				TypeID:   TypeBusWire,
				ID:       0x0010,
				SigV1043: sig,
				Orient:   4,
				X1:       20, Y1: 12, X2: 60, Y2: 12,
				U1:       int32((4 << 16) | 8), // range 04..11 (start=4, width=8)
				PadHex:   "0000fdff",
				Label:    "Clock Generator", // 15 chars in V=1.043
				TailHex:  tail,
			},
			{
				TypeID:   TypeBusTap,
				ID:       0x0020,
				SigV1043: sig,
				Orient:   0,
				X1:       24, Y1: 20, X2: -1, Y2: -1,
				U1:       int32((3 << 16) | 0xFFFF), // tap bit 3
				PadHex:   "0000ffff",
				TailHex:  tail,
			},
		},
	}

	b1, err := Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal V=1.043 failed: %v", err)
	}
	parsed, err := Parse(b1)
	if err != nil {
		t.Fatalf("Parse V=1.043 failed: %v", err)
	}
	start, width, ok := parsed.Objects[0].BusRange()
	if !ok || start != 4 || width != 8 {
		t.Fatalf("BusRange got (%d, %d, %v), want (4, 8, true)", start, width, ok)
	}
	bit, ok := parsed.Objects[1].TapBit()
	if !ok || bit != 3 {
		t.Fatalf("TapBit got (%d, %v), want (3, true)", bit, ok)
	}
	b2, err := Marshal(parsed)
	if err != nil {
		t.Fatalf("re-Marshal V=1.043 failed: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("V=1.043 round-trip bytes mismatch")
	}
}

func TestExtractPinsRotatedNOT(t *testing.T) {
	// NOT gate (0x1010) at (24,30) orient=1 (pointing UP):
	// output pin 0 at (20,20) -> unrotated (+10,-4), input pin 1 at (20,32) -> unrotated (-2,-4)
	c := &Circuit{
		Version: "1.026",
		Objects: []Object{
			{
				TypeID: 0x1010, ID: 0x0010, Orient: 1,
				X1: 24, Y1: 30, X2: -1, Y2: -1, U1: -1,
				Pins: []PinConn{
					{LocalPin: 0, RemotePin: 2, Flags: 0x00, RemoteType: TypeWire, RemoteID: 0x0020},
					{LocalPin: 1, RemotePin: 1, Flags: 0x00, RemoteType: TypeWire, RemoteID: 0x0030},
				},
			},
			{
				TypeID: TypeWire, ID: 0x0020, Orient: 5,
				X1: 20, Y1: 16, X2: 20, Y2: 20, U1: 1,
				Pins: []PinConn{{LocalPin: 2, RemotePin: 0, Flags: 0x00, RemoteType: 0x1010, RemoteID: 0x0010}},
			},
			{
				TypeID: TypeWire, ID: 0x0030, Orient: 5,
				X1: 20, Y1: 32, X2: 20, Y2: 40, U1: 1,
				Pins: []PinConn{{LocalPin: 1, RemotePin: 1, Flags: 0x04, RemoteType: 0x1010, RemoteID: 0x0010}},
			},
		},
	}

	pins := ExtractPins(c)
	notPins := pins["0x1010"]
	if len(notPins) != 2 {
		t.Fatalf("expected 2 pins for 0x1010, got %d", len(notPins))
	}
	if notPins[0].Pin != 0 || notPins[0].DX != 10 || notPins[0].DY != -4 || notPins[0].IsIn {
		t.Fatalf("unexpected pin 0: %+v", notPins[0])
	}
	if notPins[1].Pin != 1 || notPins[1].DX != -2 || notPins[1].DY != -4 || !notPins[1].IsIn {
		t.Fatalf("unexpected pin 1: %+v", notPins[1])
	}
}
