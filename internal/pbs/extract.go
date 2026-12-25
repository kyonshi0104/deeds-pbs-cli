package pbs

import (
	"fmt"
	"sort"

	"github.com/kyonshi0104/deeds-pbs-cli/internal/catalog"
)

// ExtractPins inspects a wired Circuit and extracts canonical orient=0 pin offsets,
// internal pin indices, direction flags (is_in), and bus flags for every wired component type.
func ExtractPins(c *Circuit) map[string][]catalog.PinOffset {
	byID := c.ByID()
	extracted := make(map[string]map[int32]catalog.PinOffset)

	for _, o := range c.Objects {
		if o.TypeID == TypeWire || o.TypeID == TypeJunction || o.TypeID == TypeBusWire {
			continue
		}
		if len(o.Pins) == 0 {
			continue
		}
		key := fmt.Sprintf("0x%04x", o.TypeID)
		if extracted[key] == nil {
			extracted[key] = make(map[int32]catalog.PinOffset)
		}
		for _, p := range o.Pins {
			remote, ok := byID[p.RemoteID]
			if !ok {
				continue
			}
			if remote.TypeID != TypeWire && remote.TypeID != TypeBusWire {
				continue
			}
			var wx, wy int32
			if p.RemotePin == 1 {
				wx, wy = remote.X1, remote.Y1
			} else {
				wx, wy = remote.X2, remote.Y2
			}
			dx, dy := catalog.UnrotateOffset(wx-o.X1, wy-o.Y1, o.Orient)
			isIn := false
			for _, rp := range remote.Pins {
				if rp.RemoteID == o.ID && int32(rp.RemotePin) == p.LocalPin {
					isIn = (rp.Flags & 0x04) != 0
					break
				}
			}
			lbl := fmt.Sprintf("pin%d", p.LocalPin)
			if !isIn && p.LocalPin == 0 {
				lbl = "out"
			}
			extracted[key][p.LocalPin] = catalog.PinOffset{
				Pin:   p.LocalPin,
				DX:    dx,
				DY:    dy,
				IsIn:  isIn,
				IsBus: remote.TypeID == TypeBusWire,
				Label: lbl,
			}
		}
	}

	result := make(map[string][]catalog.PinOffset, len(extracted))
	for k, pmap := range extracted {
		list := make([]catalog.PinOffset, 0, len(pmap))
		for _, po := range pmap {
			list = append(list, po)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Pin < list[j].Pin })
		result[k] = list
	}
	return result
}
