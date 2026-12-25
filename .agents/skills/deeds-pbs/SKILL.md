---
name: deeds-pbs
description: >-
  Use this skill when inspecting, validating, simulating, editing, or generating
  Deeds-DcS (.pbs) digital logic circuit files via the deeds-pbs Go CLI. Covers
  high-level netlist JSON authoring, PLA rail/path layouts, pin extraction, and
  mandatory verification steps.
---

# Deeds-DcS (`.pbs`) Circuit Workflow

Use the `deeds-pbs` CLI to inspect, validate, simulate, and build Deeds-DcS `.pbs` files (`V= 1.026` / `V= 1.043`).

## Prerequisites

Build the CLI if `deeds-pbs.exe` (or `deeds-pbs`) is not already present:

```powershell
go build -o deeds-pbs.exe .\cmd\deeds-pbs
```

## Core Commands

| Task | Command |
|---|---|
| Inspect existing `.pbs` (AI-friendly JSON) | `deeds-pbs inspect <file.pbs> --json` |
| Lossless `.pbs` <-> Raw JSON edit | `deeds-pbs dump <file.pbs> -o raw.json` -> `deeds-pbs pack raw.json -o out.pbs` |
| Build `.pbs` from high-level netlist JSON | `deeds-pbs build <spec.json> -o <out.pbs>` |
| Validate wiring & junction integrity | `deeds-pbs validate <file.pbs>` |
| Simulate combinational logic / truth table | `deeds-pbs sim --truth-table <file.pbs>` or `deeds-pbs sim --in A=1,B=0 <file.pbs>` |
| Query exact pin offsets & bounding boxes | `deeds-pbs catalog --pins-info --json` |
| Extract pins for newly wired components | `deeds-pbs extract-pins <wired.pbs> -o extracted_pins.json` |

## Building Clean Circuits (`deeds-pbs build`)

1. **Check available types & pin offsets first** (never guess pin names or coordinates):
   ```powershell
   deeds-pbs catalog --pins-info --json
   ```
2. **Author a netlist JSON** (`components`, `connections`, optional `rails`):
   - **Grid coordinates**: Always use **even integers** (`x`, `y` multiples of 2).
   - **Component placement**: Omit `x`, `y` for automatic column layout, or specify explicit `x`, `y`, `orient` (`0=Right, 1=Up, 2=Left, 3=Down`).
   - **Routing modes (can be mixed in one circuit)**:
     - Default (no `waypoints` / `path`): Obstacle-avoiding A\* Manhattan router.
     - `"waypoints": [[x, y], ...]`: Guides A\* through intermediate points.
     - `"path": [[x, y], ...]`: Exact manual orthogonal polyline (bypasses A\*, committed before A\*).
     - `"rails": [{"source": "A2.out", "x": 56}, ...]`: Straight vertical busbar rails with horizontal taps (ideal for decoders / PLA-style layouts).
   - **Multi-input gates** (`AND2..8`, `NAND2..8`, `OR2..8`, `NOR2..8`, `XOR2..8`, `XNOR2..8`): output is `out`, inputs are `in0`..`in(N-1)` ordered top-to-bottom.
   - **7-Segment Display** (`7SEG`): input pins `a`, `b`, `c`, `d`, `e`, `f`, `g`, `dp` (connect unused `dp` to `CONST0.out`).

3. **Layout tips for readable schematics (PLA / textbook style)**:
   - Place `NOT` gates slightly below their source input row (e.g. `+10` in Y) when using vertical `rails` so horizontal rail entries do not cross `NOT` bodies.
   - Use `rails` or explicit `path` for shared signal backbones, and let A\* route short local connections.
   - Avoid placing two pins directly adjacent without room for a 1-segment stub wire (Deeds-DcS requires every component pin to connect to a `WIRE`, never directly to a `JUNCTION`).

## Mandatory Verification Steps

Always run **both** checks after generating any `.pbs` file:

1. **Structural validation** (must report `0 issues`):
   ```powershell
   deeds-pbs validate <out.pbs>
   ```
   Checks bidirectional pin links, normalized wire coordinates, no pin-on-junctions, and no invalid 4-way junctions.
2. **Functional simulation** (for combinational circuits with `INPUT`/`OUTPUT`):
   ```powershell
   deeds-pbs sim --truth-table <out.pbs>
   ```
   Confirm every expected input/output row matches the specification.

## Adding New Component Types

1. Place the component(s) in Deeds-DcS and attach a short 1-2 grid wire stub to every pin. Save as `.pbs`.
2. Run `deeds-pbs extract-pins <wired.pbs>` to get canonical `orient=0` pin indices, `(dx, dy)` offsets, and `is_in`/`is_bus` flags.
3. Add the type metadata to `internal/catalog/catalog.json` and pin layout to `internal/catalog/pins.json` (plus a `BoundingBox` entry in `internal/catalog/catalog.go` if non-standard).
4. Run `go test ./...` and rebuild.
