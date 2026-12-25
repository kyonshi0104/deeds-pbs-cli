# AGENTS.md

This repository contains `deeds-pbs`, an unofficial Go CLI for inspecting, validating, simulating, and building Deeds-DcS (`.pbs`) digital logic circuit files.

## For AI Agents

- When working with `.pbs` files or generating circuits with `deeds-pbs`, read and follow [.agents/skills/deeds-pbs/SKILL.md](.agents/skills/deeds-pbs/SKILL.md).
- Query exact registered component pin offsets and bounding boxes via `deeds-pbs catalog --pins-info --json` rather than guessing coordinates.
- Always run `deeds-pbs validate <file.pbs>` (and `deeds-pbs sim` when applicable) after generating a `.pbs` file.
- Run `go test ./...` after modifying Go code.
