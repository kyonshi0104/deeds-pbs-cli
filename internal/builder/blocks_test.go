package builder_test

import (
	"testing"

	"github.com/kyonshi0104/deeds-pbs-cli/internal/builder"
	"github.com/kyonshi0104/deeds-pbs-cli/internal/pbs"
	"github.com/kyonshi0104/deeds-pbs-cli/internal/validate"
)

func i32p(v int32) *int32 { return &v }

func TestBuildFlipFlopToggleAndBlocks(t *testing.T) {
	// 1-bit D-FF toggle (qn -> d feedback) + MUX2 + HA + FA wiring smoke test
	spec := &builder.CircuitSpec{
		Components: []builder.ComponentSpec{
			{Name: "CLK", Type: "CLOCK", Label: "CLK", X: i32p(8), Y: i32p(24)},
			{Name: "HI", Type: "CONST1", X: i32p(8), Y: i32p(44)},
			{Name: "FF1", Type: "DFF", Label: "Q0", X: i32p(44), Y: i32p(28)},
			{Name: "Q", Type: "OUTPUT", Label: "Q", X: i32p(84), Y: i32p(24)},
		},
		Connections: []builder.ConnectionSpec{
			{From: "CLK.out", To: "FF1.ck"},
			{From: "HI.out", To: "FF1.pr"},
			{From: "HI.out", To: "FF1.cl"},
			{From: "FF1.qn", To: "FF1.d"},
			{From: "FF1.q", To: "Q.in"},
		},
	}

	c, err := builder.Build(spec)
	if err != nil {
		t.Fatalf("Build D-FF toggle failed: %v", err)
	}
	if issues := validate.Check(c); len(issues) != 0 {
		t.Fatalf("D-FF validation failed: %+v", issues)
	}
	raw, err := pbs.Marshal(c)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if _, err := pbs.Parse(raw); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Test MUX2 + DMX2 + HA + FA build & validate
	spec2 := &builder.CircuitSpec{
		Components: []builder.ComponentSpec{
			{Name: "A", Type: "INPUT", Label: "A", X: i32p(8), Y: i32p(20)},
			{Name: "B", Type: "INPUT", Label: "B", X: i32p(8), Y: i32p(44)},
			{Name: "SEL", Type: "INPUT", Label: "SEL", X: i32p(8), Y: i32p(68)},
			{Name: "M1", Type: "MUX2", X: i32p(44), Y: i32p(32)},
			{Name: "D1", Type: "DMX2", X: i32p(80), Y: i32p(32)},
			{Name: "U_HA", Type: "HA", X: i32p(116), Y: i32p(32)},
			{Name: "U_FA", Type: "FA", X: i32p(156), Y: i32p(32)},
			{Name: "S", Type: "OUTPUT", Label: "S", X: i32p(200), Y: i32p(36)},
		},
		Connections: []builder.ConnectionSpec{
			{From: "A.out", To: "M1.i0"},
			{From: "B.out", To: "M1.i1"},
			{From: "SEL.out", To: "M1.s0"},
			{From: "M1.q", To: "D1.in"},
			{From: "SEL.out", To: "D1.s0"},
			{From: "D1.q0", To: "U_HA.a"},
			{From: "D1.q1", To: "U_HA.b"},
			{From: "U_HA.s", To: "U_FA.a"},
			{From: "U_HA.co", To: "U_FA.b"},
			{From: "SEL.out", To: "U_FA.ci"},
			{From: "U_FA.s", To: "S.in"},
		},
	}
	c2, err := builder.Build(spec2)
	if err != nil {
		t.Fatalf("Build MUX/DMX/HA/FA failed: %v", err)
	}
	if issues := validate.Check(c2); len(issues) != 0 {
		t.Fatalf("MUX/DMX/HA/FA validation failed: %+v", issues)
	}
}
