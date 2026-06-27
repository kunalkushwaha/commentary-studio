# Protobuf contracts

protobuf is the **single source of truth** for the Canonical Event Model
(`Event`) and the `Beat` model. Types are generated for Go, Python, and TS so
the seams stay honest across all three languages (tech-stack doc §"Contracts &
schema").

## Layout

```
commentary/v1/    versioned package — Event, Beat, and service definitions
```

## Codegen

We use [`buf`](https://buf.build) to lint and generate. It is **not yet
installed** in this environment — install it before running `make proto-gen`:

```bash
brew install bufbuild/buf/buf        # macOS
# or: go install github.com/bufbuild/buf/cmd/buf@latest
```

Then:

```bash
make proto-gen
```

Generated code lands in each service under a git-ignored `pb/` directory
(`spine/internal/pb`, `generation/commentary_studio/pb`, `sdk/src/pb`). A
`buf.gen.yaml` will be added in task `P0-CONTRACTS-3`.

> Tracked in [`TASKS.md`](../TASKS.md): `P0-CONTRACTS-1..4`.
