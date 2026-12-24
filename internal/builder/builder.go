package builder

import (
	"fmt"
	"strings"

	"github.com/kyonshi0104/deeds-pbs-cli/internal/catalog"
	"github.com/kyonshi0104/deeds-pbs-cli/internal/pbs"
)

type ComponentSpec struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Label  string `json:"label,omitempty"`
	X      *int32 `json:"x,omitempty"`
	Y      *int32 `json:"y,omitempty"`
	Orient uint32 `json:"orient,omitempty"`
}

type ConnectionSpec struct {
	From      string     `json:"from"`                // e.g. "A.out" or "G1.0"
	To        string     `json:"to"`                  // e.g. "G1.in0" or "G1.2"
	Waypoints [][2]int32 `json:"waypoints,omitempty"` // optional A* intermediate guide points [[x,y], ...]
	Path      [][2]int32 `json:"path,omitempty"`      // exact manual polyline points (bypasses A*)
}

type RailSpec struct {
	Source string `json:"source"`      // e.g. "A2.out" or "NA2.out"
	X      int32  `json:"x"`           // vertical rail X coordinate (snapped to even)
}

type CircuitSpec struct {
	Components  []ComponentSpec  `json:"components"`
	Connections []ConnectionSpec `json:"connections"`
	Rails       []RailSpec       `json:"rails,omitempty"`
}

type placedComp struct {
	spec   ComponentSpec
	typeID uint16
	objIdx int
	objID  uint32
	x, y   int32
	pins   map[string]catalog.PinOffset // by label ("in0", "out") and by number ("0", "2")
}

type endpointRef struct {
	objIdx int
	pin    int32
	isIn   bool
}

// Build compiles a high-level CircuitSpec into a valid V=1.026 pbs.Circuit with auto-placement
// and obstacle-avoiding A* Manhattan routing (supporting optional per-connection waypoints).
func Build(spec *CircuitSpec) (*pbs.Circuit, error) {
	cat := catalog.Default()
	c := &pbs.Circuit{
		Version:    "1.026",
		HeaderText: "d-DcS Circuit File (V= 1.026)\r\n",
	}

	nextID := uint32(0x0010)
	allocID := func() uint32 {
		id := nextID
		nextID += 0x0010
		return id
	}

	byName := make(map[string]*placedComp, len(spec.Components))
	order := make([]*placedComp, 0, len(spec.Components))

	for _, cs := range spec.Components {
		if cs.Name == "" {
			return nil, fmt.Errorf("component missing name")
		}
		if _, dup := byName[cs.Name]; dup {
			return nil, fmt.Errorf("duplicate component name %q", cs.Name)
		}
		tid, ok := cat.ResolveAlias(cs.Type)
		if !ok {
			return nil, fmt.Errorf("unknown component type %q for %q", cs.Type, cs.Name)
		}
		pinDefs, ok := catalog.PinOffsets(tid, cs.Orient)
		if !ok {
			return nil, fmt.Errorf("pin layout not yet registered for type %q (0x%04x)", cs.Type, tid)
		}
		pmap := make(map[string]catalog.PinOffset)
		for _, pd := range pinDefs {
			pmap[strings.ToLower(pd.Label)] = pd
			pmap[fmt.Sprintf("%d", pd.Pin)] = pd
		}
		pc := &placedComp{
			spec:   cs,
			typeID: tid,
			objID:  allocID(),
			pins:   pmap,
		}
		byName[cs.Name] = pc
		order = append(order, pc)
	}

	// Parse connections and compute topological depth for auto-placement
	type resolvedConn struct {
		fromComp  *placedComp
		fromPin   catalog.PinOffset
		toComp    *placedComp
		toPin     catalog.PinOffset
		waypoints [][2]int32
		path      [][2]int32
	}
	conns := make([]resolvedConn, 0, len(spec.Connections))
	preds := make(map[string][]string)

	for _, cn := range spec.Connections {
		fc, fp, err := resolvePinRef(byName, cn.From)
		if err != nil {
			return nil, fmt.Errorf("connection from %q: %w", cn.From, err)
		}
		tc, tp, err := resolvePinRef(byName, cn.To)
		if err != nil {
			return nil, fmt.Errorf("connection to %q: %w", cn.To, err)
		}
		conns = append(conns, resolvedConn{
			fromComp:  fc,
			fromPin:   fp,
			toComp:    tc,
			toPin:     tp,
			waypoints: cn.Waypoints,
			path:      cn.Path,
		})
		preds[tc.spec.Name] = append(preds[tc.spec.Name], fc.spec.Name)
	}

	// Compute column depth per component
	depth := make(map[string]int)
	var getDepth func(name string, seen map[string]bool) int
	getDepth = func(name string, seen map[string]bool) int {
		if d, ok := depth[name]; ok {
			return d
		}
		if seen[name] {
			return 1
		}
		seen[name] = true
		pc := byName[name]
		if pc.typeID == pbs.TypeInputSw || pc.typeID == 0x03D0 || pc.typeID == 0x03C0 ||
			pc.typeID == 0x03A0 || pc.typeID == 0x0FA0 || pc.typeID == 0x0FB0 {
			depth[name] = 0
			return 0
		}
		maxP := 0
		for _, p := range preds[name] {
			if pd := getDepth(p, seen) + 1; pd > maxP {
				maxP = pd
			}
		}
		depth[name] = maxP
		return maxP
	}

	maxDepth := 0
	for _, pc := range order {
		d := getDepth(pc.spec.Name, map[string]bool{})
		if d > maxDepth {
			maxDepth = d
		}
	}
	for _, pc := range order {
		if pc.typeID == pbs.TypeOutput1Bit {
			if maxDepth < 1 {
				maxDepth = 1
			}
			depth[pc.spec.Name] = maxDepth
		}
	}

	// Assign (x, y) coordinates per column (even grid steps, generous spacing for clean routing)
	colRow := make(map[int]int)
	for _, pc := range order {
		col := depth[pc.spec.Name]
		row := colRow[col]
		colRow[col] = row + 1

		x := int32(8 + col*36)
		y := int32(18 + row*26)
		if pc.spec.X != nil {
			x = snapEven(*pc.spec.X)
		}
		if pc.spec.Y != nil {
			y = snapEven(*pc.spec.Y)
		}
		pc.x = x
		pc.y = y

		label := pc.spec.Label
		if label == "" && (pc.typeID == pbs.TypeInputSw || pc.typeID == pbs.TypeOutput1Bit) {
			label = pc.spec.Name
		}

		pc.objIdx = len(c.Objects)
		c.Objects = append(c.Objects, pbs.Object{
			TypeID:   pc.typeID,
			TypeName: cat.Name(pc.typeID),
			ID:       pc.objID,
			Orient:   pc.spec.Orient,
			X1:       x,
			Y1:       y,
			X2:       -1,
			Y2:       -1,
			U1:       -1,
			PadHex:   "0000ffff",
			Label:    label,
			Pins:     []pbs.PinConn{},
		})
	}

	// Group connections by driver (fromComp, fromPin)
	type driverKey struct {
		compName string
		pin      int32
	}
	netOrder := make([]driverKey, 0)
	netTargets := make(map[driverKey][]resolvedConn)
	for _, rc := range conns {
		k := driverKey{compName: rc.fromComp.spec.Name, pin: rc.fromPin.Pin}
		if _, exists := netTargets[k]; !exists {
			netOrder = append(netOrder, k)
		}
		netTargets[k] = append(netTargets[k], rc)
	}

	linkObjs := func(aIdx int, aPin int32, aIsIn bool, bIdx int, bPin int32, bIsIn bool) {
		a := &c.Objects[aIdx]
		b := &c.Objects[bIdx]
		aFlag := uint8(0x00)
		if bIsIn {
			aFlag = 0x04
		}
		bFlag := uint8(0x00)
		if aIsIn {
			bFlag = 0x04
		}
		a.Pins = append(a.Pins, pbs.PinConn{
			LocalPin:   aPin,
			RemotePin:  uint8(bPin),
			Flags:      aFlag,
			RemoteType: b.TypeID,
			RemoteID:   b.ID,
		})
		b.Pins = append(b.Pins, pbs.PinConn{
			LocalPin:   bPin,
			RemotePin:  uint8(aPin),
			Flags:      bFlag,
			RemoteType: a.TypeID,
			RemoteID:   a.ID,
		})
	}

	// Build obstacle map and assign pin ownership per net
	router := newGridRouter(order)
	for idx, dk := range netOrder {
		netID := idx + 1
		targets := netTargets[dk]
		drv := targets[0].fromComp
		drvPin := targets[0].fromPin
		router.pinOwner[pt{x: drv.x + drvPin.DX, y: drv.y + drvPin.DY}] = netID
		for _, rc := range targets {
			rcv := rc.toComp
			rcvPin := rc.toPin
			router.pinOwner[pt{x: rcv.x + rcvPin.DX, y: rcv.y + rcvPin.DY}] = netID
		}
	}

	// Resolve optional vertical rails keyed by driverKey
	railX := make(map[driverKey]int32)
	for _, rs := range spec.Rails {
		fc, fp, err := resolvePinRef(byName, rs.Source)
		if err != nil {
			return nil, fmt.Errorf("rail source %q: %w", rs.Source, err)
		}
		railX[driverKey{compName: fc.spec.Name, pin: fp.Pin}] = snapEven(rs.X)
	}

	// Prepare per-net edge sets and pin maps
	allNetEdges := make([]map[edge]bool, len(netOrder))
	allPinAt := make([]map[pt][]endpointRef, len(netOrder))
	for idx, dk := range netOrder {
		targets := netTargets[dk]
		drv := targets[0].fromComp
		drvPin := targets[0].fromPin
		startPt := pt{x: drv.x + drvPin.DX, y: drv.y + drvPin.DY}
		allNetEdges[idx] = make(map[edge]bool)
		allPinAt[idx] = map[pt][]endpointRef{
			startPt: {{objIdx: drv.objIdx, pin: drvPin.Pin, isIn: drvPin.IsIn}},
		}
		for _, rc := range targets {
			rcv := rc.toComp
			rcvPin := rc.toPin
			endPt := pt{x: rcv.x + rcvPin.DX, y: rcv.y + rcvPin.DY}
			allPinAt[idx][endPt] = append(allPinAt[idx][endPt], endpointRef{
				objIdx: rcv.objIdx, pin: rcvPin.Pin, isIn: rcvPin.IsIn,
			})
		}
	}

	// Pass 1: Commit vertical rails and exact manual `path` polylines FIRST (no A*)
	handledConn := make(map[[2]int]bool)
	for idx, dk := range netOrder {
		netID := idx + 1
		targets := netTargets[dk]
		drv := targets[0].fromComp
		drvPin := targets[0].fromPin
		startPt := pt{x: drv.x + drvPin.DX, y: drv.y + drvPin.DY}

		// Handle vertical rail if declared for this driver
		if rx, hasRail := railX[dk]; hasRail {
			// Compute Y span and check if startPt.y collides with any target's Y
			minY, maxY := startPt.y, startPt.y
			targetYHit := false
			for _, rc := range targets {
				if len(rc.path) > 0 {
					continue
				}
				ty := rc.toComp.y + rc.toPin.DY
				if ty < minY {
					minY = ty
				}
				if ty > maxY {
					maxY = ty
				}
				if ty == startPt.y {
					targetYHit = true
				}
			}
			// Avoid 4-way junction if driver enters mid-rail at the exact same Y as a receiver tap
			entryY := startPt.y
			if targetYHit && startPt.y > minY && startPt.y < maxY {
				entryY = startPt.y - gridStep
				if entryY < minY {
					minY = entryY
				}
			}
			// Driver -> rail entry
			if entryY == startPt.y {
				router.commitExactPolyline(netID, []pt{startPt, {x: rx, y: entryY}}, allNetEdges[idx])
			} else {
				jogX := startPt.x + gridStep
				if jogX >= rx {
					jogX = rx - gridStep
				}
				router.commitExactPolyline(netID, []pt{
					startPt,
					{x: jogX, y: startPt.y},
					{x: jogX, y: entryY},
					{x: rx, y: entryY},
				}, allNetEdges[idx])
			}
			// Vertical rail spine
			if minY != maxY {
				router.commitExactPolyline(netID, []pt{{x: rx, y: minY}, {x: rx, y: maxY}}, allNetEdges[idx])
			}
			// Horizontal taps to every non-custom-path receiver
			for ci, rc := range targets {
				if len(rc.path) > 0 {
					continue
				}
				endPt := pt{x: rc.toComp.x + rc.toPin.DX, y: rc.toComp.y + rc.toPin.DY}
				router.commitExactPolyline(netID, []pt{{x: rx, y: endPt.y}, endPt}, allNetEdges[idx])
				handledConn[[2]int{idx, ci}] = true
			}
		}

		// Handle exact manual `path` connections
		for ci, rc := range targets {
			if len(rc.path) == 0 {
				continue
			}
			endPt := pt{x: rc.toComp.x + rc.toPin.DX, y: rc.toComp.y + rc.toPin.DY}
			stops := make([]pt, 0, len(rc.path)+2)
			stops = append(stops, startPt)
			for _, wp := range rc.path {
				stops = append(stops, pt{x: snapEven(wp[0]), y: snapEven(wp[1])})
			}
			stops = append(stops, endPt)
			router.commitExactPolyline(netID, stops, allNetEdges[idx])
			handledConn[[2]int{idx, ci}] = true
		}
	}

	// Pass 2: Route all remaining connections with obstacle-avoiding A* (honoring optional waypoints)
	for idx, dk := range netOrder {
		netID := idx + 1
		targets := netTargets[dk]
		drv := targets[0].fromComp
		drvPin := targets[0].fromPin
		startPt := pt{x: drv.x + drvPin.DX, y: drv.y + drvPin.DY}

		for ci, rc := range targets {
			if handledConn[[2]int{idx, ci}] {
				continue
			}
			rcv := rc.toComp
			rcvPin := rc.toPin
			endPt := pt{x: rcv.x + rcvPin.DX, y: rcv.y + rcvPin.DY}

			stops := make([]pt, 0, len(rc.waypoints)+2)
			stops = append(stops, startPt)
			for _, wp := range rc.waypoints {
				stops = append(stops, pt{x: snapEven(wp[0]), y: snapEven(wp[1])})
			}
			stops = append(stops, endPt)

			for s := 0; s+1 < len(stops); s++ {
				path, err := router.routeSegment(netID, stops[s], stops[s+1], allNetEdges[idx])
				if err != nil {
					return nil, fmt.Errorf("net %s.%s -> %s.%s: %w",
						drv.spec.Name, drvPin.Label, rcv.spec.Name, rcvPin.Label, err)
				}
				router.commitPath(netID, path, allNetEdges[idx])
			}
		}
	}

	// Pass 3: Materialize WIRE + JUNCTION objects for every net
	for idx := range netOrder {
		materializeNet(c, allocID, allNetEdges[idx], allPinAt[idx], linkObjs)
	}

	return c, nil
}

func resolvePinRef(byName map[string]*placedComp, ref string) (*placedComp, catalog.PinOffset, error) {
	parts := strings.SplitN(ref, ".", 2)
	if len(parts) != 2 {
		return nil, catalog.PinOffset{}, fmt.Errorf("expected <component>.<pin>, got %q", ref)
	}
	pc, ok := byName[parts[0]]
	if !ok {
		return nil, catalog.PinOffset{}, fmt.Errorf("unknown component %q", parts[0])
	}
	pd, ok := pc.pins[strings.ToLower(parts[1])]
	if !ok {
		return nil, catalog.PinOffset{}, fmt.Errorf("component %q has no pin %q", parts[0], parts[1])
	}
	return pc, pd, nil
}
