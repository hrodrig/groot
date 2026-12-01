## What changed

-

## Why

-

## How to test

- [ ] `make lint-fix` then `make ci` (fmt-check + golangci-lint + gocyclo + tests; or `make all` for coverage). Kind E2E is local-only: `make test-e2e-kind`
- [ ] `make security` (if your change touches deps, Docker, or security-sensitive paths)
- [ ] Manual verification (if applicable)

## Checklist

- [ ] PR targets **`develop`** (not `main`, except release merges)
- [ ] Scope is focused and documented
- [ ] No secrets or credentials committed
- [ ] README/docs updated when behavior changed
