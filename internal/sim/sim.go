package sim

import (
	"fmt"
	"sort"

	"github.com/kyonshi0104/deeds-pbs-cli/internal/netlist"
	"github.com/kyonshi0104/deeds-pbs-cli/internal/pbs"
)

type TruthRow struct {
	Inputs  map[string]int `json:"inputs"`
	Outputs map[string]int `json:"outputs"`
}

// SimulateCombinational evaluates all combinational outputs given input switch values.
func SimulateCombinational(c *pbs.Circuit, inputs map[string]int) (map[string]int, error) {
	g := netlist.Extract(c)
	byID := c.ByID()

	// Map (objID, pin) -> driver objID (the terminal on the same net with pin==0 and not output LED)
	type pinKey struct {
		oid uint32
		pin int32
	}
	driverOf := make(map[pinKey]uint32)
	for _, n := range g.Nets {
		var driver uint32
		for _, t := range n.Terminals {
			if t.Pin == 0 && t.TypeID != pbs.TypeOutput1Bit {
				driver = t.ObjectID
				break
			}
		}
		if driver != 0 {
			for _, t := range n.Terminals {
				driverOf[pinKey{oid: t.ObjectID, pin: t.Pin}] = driver
			}
		}
	}

	memo := make(map[uint32]int)
	visiting := make(map[uint32]bool)

	var eval func(oid uint32) (int, error)
	eval = func(oid uint32) (int, error) {
		if v, ok := memo[oid]; ok {
			return v, nil
		}
		if visiting[oid] {
			return 0, fmt.Errorf("combinational loop detected at object 0x%04x", oid)
		}
		visiting[oid] = true
		defer delete(visiting, oid)

		o, ok := byID[oid]
		if !ok {
			return 0, fmt.Errorf("object 0x%04x not found", oid)
		}

		switch o.TypeID {
		case pbs.TypeInputSw:
			name := o.Label
			if name == "" {
				name = fmt.Sprintf("0x%04x", o.ID)
			}
			v := inputs[name]
			memo[oid] = v
			return v, nil
		case 0x03D0: // Constant '0'
			memo[oid] = 0
			return 0, nil
		case 0x03C0: // Constant '1'
			memo[oid] = 1
			return 1, nil
		}

		// Gather input pin values
		inVals := make([]int, 0)
		for _, p := range o.Pins {
			if p.LocalPin == 0 && o.TypeID != pbs.TypeOutput1Bit {
				continue
			}
			drv, ok := driverOf[pinKey{oid: oid, pin: p.LocalPin}]
			if !ok {
				return 0, fmt.Errorf("floating input on 0x%04x (%s) pin %d", oid, o.TypeName, p.LocalPin)
			}
			v, err := eval(drv)
			if err != nil {
				return 0, err
			}
			inVals = append(inVals, v)
		}

		var res int
		switch {
		case o.TypeID == pbs.TypeOutput1Bit:
			if len(inVals) == 0 {
				return 0, fmt.Errorf("output 0x%04x has no input", oid)
			}
			res = inVals[0]
		case o.TypeID == 0x1000: // BUF
			res = inVals[0]
		case o.TypeID == 0x1010: // NOT
			res = 1 - inVals[0]
		case o.TypeID >= 0x1120 && o.TypeID <= 0x1180: // AND
			res = 1
			for _, v := range inVals {
				if v == 0 {
					res = 0
					break
				}
			}
		case o.TypeID >= 0x1220 && o.TypeID <= 0x1280: // NAND
			res = 0
			for _, v := range inVals {
				if v == 0 {
					res = 1
					break
				}
			}
		case o.TypeID >= 0x1320 && o.TypeID <= 0x1380: // OR
			res = 0
			for _, v := range inVals {
				if v != 0 {
					res = 1
					break
				}
			}
		case o.TypeID >= 0x1420 && o.TypeID <= 0x1480: // NOR
			res = 1
			for _, v := range inVals {
				if v != 0 {
					res = 0
					break
				}
			}
		case o.TypeID >= 0x1520 && o.TypeID <= 0x1580: // XOR
			res = 0
			for _, v := range inVals {
				res ^= v
			}
		case o.TypeID >= 0x7820 && o.TypeID <= 0x7880: // XNOR
			res = 1
			for _, v := range inVals {
				res ^= v
			}
		default:
			return 0, fmt.Errorf("unsupported component for simulation: 0x%04x (%s)", o.TypeID, o.TypeName)
		}

		memo[oid] = res
		return res, nil
	}

	outputs := make(map[string]int)
	for _, o := range c.Objects {
		if o.TypeID == pbs.TypeOutput1Bit {
			name := o.Label
			if name == "" {
				name = fmt.Sprintf("0x%04x", o.ID)
			}
			v, err := eval(o.ID)
			if err != nil {
				return nil, err
			}
			outputs[name] = v
		}
	}
	return outputs, nil
}

// TruthTable enumerates all 2^N input combinations for circuits with Input Switch components.
func TruthTable(c *pbs.Circuit) ([]string, []string, []TruthRow, error) {
	var inNames, outNames []string
	for _, o := range c.Objects {
		if o.TypeID == pbs.TypeInputSw {
			name := o.Label
			if name == "" {
				name = fmt.Sprintf("0x%04x", o.ID)
			}
			inNames = append(inNames, name)
		} else if o.TypeID == pbs.TypeOutput1Bit {
			name := o.Label
			if name == "" {
				name = fmt.Sprintf("0x%04x", o.ID)
			}
			outNames = append(outNames, name)
		}
	}
	sort.Strings(inNames)
	sort.Strings(outNames)
	if len(inNames) > 12 {
		return nil, nil, nil, fmt.Errorf("too many inputs (%d) for full truth table", len(inNames))
	}

	total := 1 << len(inNames)
	rows := make([]TruthRow, 0, total)
	for mask := 0; mask < total; mask++ {
		inMap := make(map[string]int, len(inNames))
		for i, name := range inNames {
			bit := (mask >> (len(inNames) - 1 - i)) & 1
			inMap[name] = bit
		}
		outMap, err := SimulateCombinational(c, inMap)
		if err != nil {
			return nil, nil, nil, err
		}
		rows = append(rows, TruthRow{Inputs: inMap, Outputs: outMap})
	}
	return inNames, outNames, rows, nil
}
