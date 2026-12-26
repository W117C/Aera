---
paths:
  - "tests/**"
  - "scripts/test.sh"
  - "scripts/e2e_macos.py"
  - "scripts/audit_bats_assertions.py"
  - ".github/workflows/*.yml"
  - "pkg/**/*_test.go"
  - "internal/**/*_test.go"
  - "desktop/**/*_test.go"
---

# Tests and CI

Suite-level rules (summary line, `$TERM`, cancelled CI runs, never piping into `tail` / `head`) are in `AGENTS.md` (Verification).

- Run Bats from a checkout under the home directory, such as `.claude/worktrees/<name>`, never from a worktree under `/private/tmp` (an agent scratchpad included). There, cases across owner caches, developer state, the install lock, uninstall refusals and `mo update` fail with `UNEXPECTED:protected` or `UNSAFE` on unchanged `main` too (27 on 2026-10-29, 29 on 2026-11-21), so the failures read like a regression in whatever is being verified. `scripts/test.sh` refuses a checkout whose physical path is under `/private/tmp` and names where to run; a direct `bats` run there is not gated and is no more trustworthy. Locked by `test.sh refuses a checkout under /private/tmp and says where to run it` in `tests/scripts.bats`.
- A mocked pipe consumer must drain stdin before returning its scripted result, unless early pipe closure is the behavior under test. An immediate mock exit can give the producer SIGPIPE under `pipefail`, turning an ordinary result into cancellation status 141. Batch-failure tests must positively prove the batch sink ran; an earlier metadata refusal is not batch coverage. Cancellation helpers print their captured status and trace before assertions so CI failures identify the actual branch.
- `tests/helpers/common.bash` is loaded by every Bats file: shared temp-`HOME` setup, runner-owned per-file `TMPDIR` (including fresh Mole temp-root/registry resolution), plus fail-loud `PATH` stubs for commands a test must never run for real. `scripts/test.sh` also isolates its own module-loading and installation probes below its existing owned stub directory before sourcing core, clearing inherited temp-root/registry memoization. Canonicalize that runner-owned root to a physical path even when ambient `TMPDIR` is a symlink, so normalized consumer paths and fixture expectations use one spelling; keep the symlink-ambient and physical-path assertions in the runner regression. Locked by `Bats helper isolates inherited temp roots and registries` and `test runner isolates module-loading temp state before sourcing core`. `tests/fuzz_corpus/` holds property-test corpora consumed by `path_validation_fuzz.bats`.
- `check.sh` does not lint `tests/`; the first step of `scripts/test.sh` runs `shellcheck --rcfile .shellcheckrc` over every test script, and Aera CI checks the test scripts on macOS. Run that shellcheck on new or changed test code before committing it, and annotate literal `$HOME`, `~/` or single-quoted shim bodies with `# shellcheck disable=SCxxxx  # reason`.
- Aera CI (`.github/workflows/ci.yml`) runs the macOS safety and audit suites. On a clean checkout, `scripts/test.sh` builds temporary Go helpers for `tests/cli.bats`. Use the fixture's `ANALYZE_BIN` and `STATUS_BIN` when no local binaries exist. The flag-parser tests live in `pkg/analyzecore/usage_test.go` and `pkg/statuscore/usage_test.go`.
- **A Bats case that `eval`s one function out of `bin/` degrades silently when that function gains a helper.** Bash does not abort on `x=$(missing_command)` even under `set -euo pipefail`: the variable is simply empty and the function keeps running, so the case still passes while exercising the pre-change fallback path. Extract the whole helper set the function calls, not just the function under test.
- **A bare `[[ ... ]]` inside a `run ... /bin/bash <<'EOF'` heredoc may assert nothing.** A later successful command can make the inner script return zero, so end meaningful in-heredoc assertions with `|| exit 1`, or print the value and assert on Bats `$output`. A final assertion and a line inside a mock may legitimately be bare; classify the call site before changing it.
  - The same holds in the test body itself, where Bats runs on macOS `/bin/bash` 3.2 and a failing bare `[[ ]]` before the last statement never trips errexit: end it with `|| return 1`. The same holds for a bare `(( a < b ))` comparison, which bash 3.2 also lets fall through.
  - `scripts/audit_bats_assertions.py` enforces all of this from `check.sh` in test bodies and `run ... bash <<EOF` script bodies; mock function bodies, data heredocs and a computation without a comparison such as `(( n++ ))` are exempt.
  - Every guard test must be observed red against the pre-fix path and green after restoration. The complete vacuous-test and shared-`HOME` checklist lives in `.claude/skills/weekly-audit/references/test-validity-and-refusal-diagnostics.md`.
- Tests that intentionally replace `safe_clean` are a seam; see the `declare -f` shim rule in `.claude/rules/clean.md`.
- A Bats case that runs the real `clean_developer_tools` stubs `clean_dev_automation_browsers` and `clean_dev_orphan_servers`, because both read the host process list.
- A fixture HOME holds only real directories and files, never a symlink back into the real HOME: a middle path segment that is a link resolves through, and on 2026-10-26 an `rm -rf` inside a fixture removed the real `~/.config/mole`. Before deleting anything under a fixture, `find "$H" -type l` must print nothing.
- `scripts/e2e_macos.py` is the real-Mac release run (the pre-flight item in `.claude/skills/release-flow/SKILL.md` that names it), not a CI job: it needs a logged-in user session, network and the user's real `~/Downloads`. Its first run found two defects every unit test missed, so when a step fails, read its transcript before loosening the step. `--keep-going` permits only independent checks: failed build, download, integrity, install or launch steps cannot authorize dependent mutations, and a failed uninstall retains its installer. `tests/e2e_harness_test.py`, called from `tests/cli.bats`, locks this with mocked actions and network; it does not run the real fixture.
- The read-only workflow gate checks Aera CI, CodeQL and Secrets. Only push, workflow_dispatch and schedule runs count. Aera CI and Secrets run on every main commit. Only CodeQL may inherit a passing ancestor when every intervening change matches its path exclusions. Keep `.github/workflows/codeql.yml`, `scripts/release_workflow_gate.py` and `tests/release_gate_test.py` aligned. A failed, cancelled or missing required run blocks the gate.
- A renamed file is both its new path and its `previous_filename` for release-gate classification; a missing old path cannot prove a filtered skip. Secrets runs use no shared concurrency group: GitHub replaces a pending run even with `cancel-in-progress: false`, and a later push does not scan the replaced push's commits. The rename and cancellation-group regressions live in `tests/release_gate_test.py`.

If `golangci-lint` reports issues from deleted temporary worktrees or non-existent paths, clear its local cache and rerun the linter:

```bash
golangci-lint cache clean
golangci-lint run ./cmd/...
```
