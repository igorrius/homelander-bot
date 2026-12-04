# ADR-0003: Modules written by a model run as JavaScript in QuickJS on wazero

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** Igor Artasevych
- **Issue:** #182 (part of epic #4)
- **Spec:** [Modules a model builds](https://github.com/igorrius/homelander-bot/blob/main/docs/superpowers/specs/2026-12-04-modules-design.md)

## Context

The main way modules appear is the instance admin's own model building them through the house's MCP
server: it plans with the admin, writes the code, tests it in a sandbox and proposes it; an admin
approves. Epic #4 assumed modules written in Go and compiled to WASM, but a model talking to us over
MCP has no Go toolchain, and keeping TinyGo or Go inside the bot's container is heavy. The engine has
to take module **source** over MCP and run it at once, in the bot's own process (ADR-0001: one binary,
one replica, no CGO), with no access to anything the host does not hand it.

## Options

1. **QuickJS compiled to WASM, run on wazero, through
   [`github.com/fastschema/qjs`](https://github.com/fastschema/qjs)** (MIT, QuickJS-NG, CGO-free). The
   module is JavaScript source; nothing is built on the server.
2. **Extism with its JS PDK.** The host side runs on wazero too, but a JS plugin is compiled with
   `extism-js` (Javy + Wizer) into its own `.wasm`: a toolchain on the server again.
3. **Go modules compiled to `wasip1`** (the original plan of #4). Needs a Go/TinyGo toolchain wherever a
   module is built; fine for our own modules later, not for a model over MCP.
4. **An interpreter outside WASM** (goja, Yaegi, `modernc.org/quickjs`). No toolchain, but the sandbox is
   the interpreter's own discipline, not a WASM boundary.

## Spike (2026-12-04, qjs v0.0.6, wazero v1.9.0, amd64 cloud VM)

| Check | Result |
|---|---|
| Cold start (compile `qjs.wasm` + first instance) | 0.56–0.66 s, once per process; wazero's compilation cache on disk can keep it across restarts |
| New instance after that | 2.4–3.9 ms |
| Go heap per instance | about 0.4 MB (2.7 MB for the first, with the compiled module) |
| Binary size | `qjs.wasm` is 1.0 MB; a small test program grows from 2.2 MB (hello world) to 9.1 MB with qjs + wazero |
| One event: JS handler with two host calls, JSON in and out | 0.18 ms; 0.31–0.35 ms with `CloseOnContextDone` (needed for the time guard) |
| Host function from JS | `SetFunc` with string arguments; JSON over strings works as the call convention |
| Memory guard (`MemoryLimit` 16 MB, allocation loop) | `InternalError: out of memory`; the instance stays usable |
| Time guard (`while (true) {}`) | `MaxExecutionTime` is **ignored** by v0.0.6. A cancelled context with `CloseOnContextDone` stops it at the deadline (301 ms for 300 ms); the instance is dead afterwards and is recreated |
| `fetch`, `os.exec` | not present |
| File system | **the instance mounts its `CWD` as `/`, and `CWD` defaults to the process's working directory**: `std.loadFile('/secret.txt')` read a file there. With `CWD` set to an empty directory, nothing is readable and `import` from the file system fails |
| `console.log`, `print` | go to the `Stdout`/`Stderr` writers given in options (default: the process's) |
| Clock | real wall clock (`Date.now()`) |

## Decision

**Option 1.** Modules written by a model are JavaScript run by QuickJS-in-WASM on wazero through `qjs`,
behind our own small engine interface so the library can be replaced. Go `.wasm` modules (option 3)
stay possible later on the same host API.

The engine wrapper must:

- give every instance an **empty directory** as `CWD`, never the process's working directory;
- send `Stdout`/`Stderr` to the module log, never to the process's stdout;
- create every runtime with `CloseOnContextDone: true` (qjs caches the wazero config from the **first**
  runtime it creates), run each event under a cancelable context with a timer, and recreate the
  instance after a timeout;
- set `MemoryLimit` (and a stack limit) on every instance;
- recover panics around every call: qjs panics instead of returning an error when the module is closed;
- run one instance per module and deliver that module's events one at a time (instances are not safe
  for concurrent use);
- expose host functions as one JSON-over-strings entry point (`homelander_v1`), wrapped in a JS
  prelude, so the module sees `homelander.data.get(…)`, not raw bindings;
- give `now()` and `random()` through the host, so tests can fake them.

## Consequences

- No toolchain on the server: `module_draft_save` and `module_test` take JS source and run it in
  milliseconds.
- About 7 MB more in the binary and well under a second at start-up for compiling the engine once.
- `qjs` is young (v0.0.6, October 2025, pre-1.0) and its runtime option `MaxExecutionTime` does not work.
  We depend on it only through our wrapper; if it stalls, the fallback is our own QuickJS-NG build to WASM
  with a thin wazero glue, which `qjs` already shows is small. A build without the `qjs:std` and `qjs:os`
  modules (passed through `Option.QuickJSWasmBytes`) would remove the file-system surface altogether and
  is worth doing before modules from outside the instance (#108).
- The sandbox boundary is WASM: the module has no file system (empty mount), no network, no environment
  and no process; everything else goes through host functions that check the manifest.
