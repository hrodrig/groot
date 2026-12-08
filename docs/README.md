# groot documentation

| Document | Purpose |
|----------|---------|
| [SPECIFICATIONS.md](SPECIFICATIONS.md) | Behavior contract and test expectations (what the CLI does **today**), with config examples in §9 |
| [ROADMAP.md](ROADMAP.md) | Prioritized planned work and known gaps (in-repo source of truth) |
| [plan-0.9.0.md](plan-0.9.0.md) | **Shipped** at **v0.9.2** — operator wins (validate, plugin, summary) |
| [plan-1.0.0.md](plan-1.0.0.md) | **Shipped** at **v1.0.0** — stable contract (`config_version`, `internal/`, JSON output) |
| [plan-0.4.0.md](plan-0.4.0.md) | Implementation plan for **v0.4.0** (manifest, naming, list-jobs, CI E2E) |
| [plan-0.5.0.md](plan-0.5.0.md) | Implementation plan for **v0.5.0** (notify, redaction, Helm, retry) |
| [plan-0.6.0.md](plan-0.6.0.md) | Implementation plan for **v0.6.0** (Homebrew, SBOM, upload, BSD) |
| [plan-0.7.0.md](plan-0.7.0.md) | Implementation plan for **v0.7.0** (SFTP, airgapped relay) |
| [e2e-kind.md](e2e-kind.md) | Kind-based end-to-end test for **`groot collect`** |
| [badges.md](badges.md) | README badge reference and version sync |
| [demo.tape](demo.tape) | VHS tape to record [demo.gif](demo.gif) |

**SPECIFICATIONS** is the testable contract; **[README.md](../README.md)** is the product guide with usage examples; **[configs/groot.yml.sample](../configs/groot.yml.sample)** is the annotated sample config.

**Operator deployment** (Helm, CronJob, Docker run, cron): **[groot-selfhosted](https://github.com/hrodrig/groot-selfhosted)** — not in this repo.

## Terminal demo (VHS)

[`demo.tape`](demo.tape) drives [Charm VHS](https://github.com/charmbracelet/vhs) to record a short CLI walkthrough into `docs/demo.gif`.

From the repository root (same family pattern as gghstats/pgwd):

```bash
make install
PATH="$(go env GOPATH)/bin:$PATH" bash -c "vhs docs/demo.tape"
```

Use `bash -c` so the recorder does not inherit zsh/Oh My Zsh. Prepend `$(go env GOPATH)/bin` so a stale Homebrew binary does not shadow the VERSION build. The tape runs `make install >/dev/null` so host `BINDIR` paths are not recorded.

Do not record absolute machine paths (`$HOME`, `GOPATH`, `pwd`). Commit an updated `docs/demo.gif` on every `VERSION` bump.

See [README.md → Install or update](../README.md#install-or-update) for prerequisites.

## Quick links (0.5.x+ features)

| Topic | Where |
|-------|--------|
| Notify on failure, email, HMAC webhooks | [README → Notifications](../README.md#notifications), [SPEC §9](SPECIFICATIONS.md#9-configuration-examples) |
| Secret redaction | [README → Secret redaction](../README.md#secret-redaction) |
| Helm / CronJob / Docker run | [groot-selfhosted run/deploy](https://github.com/hrodrig/groot-selfhosted/tree/main/run/deploy) |
