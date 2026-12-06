# Plan 1.3.0 — archive trust

**Status:** complete on `develop` (release cut pending)  
**Target band:** **`1.3.x`** (notify UX shipped in **`v1.3.0`**; archive-trust items below follow as patches on the **1.3.x** line after **v1.3.4**)  
**Roadmap:** **#100**–**#107** (kind E2E **#49** is local-only / removed from CI contract) — see [ROADMAP.md](../ROADMAP.md)  

**Source:** Claude audit **2026-10-15** (static review of v1.2.0) plus `archive_sha256` gap; re-validated by Claude audit **2026-12-05** against the v1.3.4 line (`develop`).  
**Delivery:** topic branch → PR into `develop` per item (or a tight pair). Do not mix the `VERSION` bump into these PRs. Version cuts are separate `chore/release-*` PRs.

---

## Goal

A collect that leaves the machine is safe to keep and safe to hand to notify: secrets in the capture are redacted by default, credential-bearing `config view` output is not stored raw, the archive is private and complete, its checksum is published beside the tar, mail auth cannot fall back to cleartext, the LLM paste cannot be closed by a log line, and a failed upload is visible in the exit code before anyone is told the run succeeded.

Kind E2E on the PR is the cluster that proves collect still does that. There is no other Kubernetes in the default path.

## Merge order

1. **#49** — ~~`test-e2e-kind` fails the PR~~ **Removed from contract:** kind E2E is local-only (`make test-e2e-kind`); not GHA / not `make ci`.
2. **#100** — redaction patterns, fail-closed pass, scope beyond `*.log`, default `redact_secrets: true`.
3. **#101** — `config view` credential redaction.
4. **#102** — `0700` directories, `0600` files and `.tar.gz`.
5. **#103** — propagate `DirToTarGz` `Close` errors.
6. **#107** — `archive_sha256` sidecar (depends on a close that fails closed).
7. **#104** — STARTTLS required on SMTP port 587.
8. **#105** — LLM excerpt fence.
9. **#106** — upload, then notify; non-zero exit if any upload fails.

## Success criteria

- [x] **#49** Originally made kind E2E fail GHA/`make ci` (**v1.2.1**). Later **removed from contract**: harness stays as **`make test-e2e-kind`** (local-only).
- [x] **#100** With the default config, `Authorization: Bearer eyJ…`, `{"token":"abc"}`, `password: "hunter2 extra"`, and `DB_PASSWORD=x` do not leave a usable secret. The key name survives (`DB_PASSWORD=[REDACTED]`). `resources.txt` does not keep `env[].value`. A redaction error aborts before archive and upload. `redact_secrets: false` still opts out.
- [x] **#101** `extra_kubectl` `config view` output in the capture has token, client key, client certificate, password, and exec secrets redacted.
- [x] **#102** New capture directories are `0700`. New capture files and the `.tar.gz` are `0600`.
- [x] **#103** A `Close` error on the tar, gzip, or destination file fails the collect. A truncated archive is not uploaded.
- [x] **#107** After a successful collect, a sidecar next to the `.tar.gz` contains `archive_sha256` for that file. The hash is not expected inside the tar.
- [x] **#104** SMTP on port 587 does not send AUTH or message data when STARTTLS is absent.
- [x] **#105** An excerpt that contains a triple-backtick fence cannot close the LLM Markdown block early.
- [x] **#106** Upload runs before success notify. If any provider fails, the process exits non-zero and notify describes that failure. A notify failure after a successful upload still uses the notify exit code. `upload.continue_on_error` still tries the remaining providers.
- [x] SPEC, sample config, and `[Unreleased]` CHANGELOG match the behavior above, with `(1.3.x #N)` cites. Do **not** bump `VERSION` in these PRs; cut releases with separate `chore/release-*` PRs (current line is **1.3.x** after **v1.3.4**).

## SPEC surfaces

| Item | Contract today | Change |
|------|----------------|--------|
| #100 | `collection.redact_secrets` default `false`; `*.log` only | Default `true`; text captures including `resources.txt`; fail the run if the pass errors |
| #101 | `config view` is an allowlisted read | Stored output redacts credential fields |
| #102 | Capture dirs `0755`, files `0644`, tar via `os.Create` | `0700` / `0600` |
| #103 | Close errors discarded | Close errors fail the archive step (exit 3 family) |
| #107 | `#81` promised `archive_sha256` in the manifest | Sidecar beside the tar; document that the in-tar manifest has no self-hash |
| #104 | Port 587 continues when STARTTLS is not advertised | Refuse cleartext AUTH |
| #105 | LLM excerpts sit in a triple-backtick fence | Fence cannot be terminated by excerpt text |
| #106 | Notify, then upload; upload errors stay exit 0 | Upload, then notify; upload failure is its own non-zero exit |
| #49 | Kind job blocked PRs / `make ci` | **Removed from contract:** local-only `make test-e2e-kind` |

## Out of scope

Rejected for this release (no roadmap ID):

- `arcread` re-reading the gzip for every member.
- Lowering the 16 GiB decompressed cap or the 100 000 file cap.

Deferred after this cut (see ROADMAP **#108**–**#112**):

- Restrict `get --raw` (**#108**).
- Sanitize notify/upload errors (**#109**).
- CWD `./groot.yml` hardening (**#110**).
- Init container logs (**#111**).
- CI Actions SHA / scanner digest / kind·kubectl checksum pins (**#112**).

Still elsewhere:

- **#45** `--dry-run-redact` only.
- **#32** multi-cluster and **#56** `groot diff` (after this cut).
- **#99** archive MCP, target **v1.4.0**, after redaction is on by default.
- Separate `chore/release-*` (`VERSION`, CHANGELOG cut, README badge, `make man-sync`, port sync, VHS `docs/demo.gif`).

## Release checklist (later, not this plan)

Do not start a trust-band release cut until **#100**–**#107** are on `develop` and `make release-check STRICT_RELEASE=1` is green. Follow **groot-release**: solo `chore/release-*` → `develop`, then PR `develop` → `main`, then annotated tag on `main`.
