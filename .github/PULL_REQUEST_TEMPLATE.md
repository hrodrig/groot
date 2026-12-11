## What changed

-

## Why

-

## How to test

- [ ] `make lint-fix` then `make ci` (fmt-check + golangci-lint + gocyclo + tests + kind E2E; or `make all` for coverage). CI job **E2E (kind)** is required.
- [ ] `make cover` and, when Go sources changed, `make cover-patch-check BASE=origin/develop`
- [ ] `make security`
- [ ] Manual verification (if applicable)

## Checklist

- [ ] PR targets **`develop`** (not `main`, except release merges)
- [ ] Scope is focused and documented
- [ ] No secrets or credentials committed
- [ ] README/docs updated when behavior changed
