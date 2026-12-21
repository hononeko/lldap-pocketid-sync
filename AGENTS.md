# Agent & Contributor Guidelines (`AGENTS.md`)

Lightweight Go sidecar/service that listens for PostgreSQL `NOTIFY` events on LLDAP's database (plus an internal `POST /sync` webhook) and triggers an immediate debounced LDAP sync in Pocket ID v3 (`POST /api/admin/application-configuration/sync-ldap`) via OAuth2 `client_credentials`. Consumed by `homelab-k8s` (`apps/system/security/pocket-id`).

All automated agents and human contributors must follow the rules in this document.

## 1. Quality Gates

Before committing, all of these must pass:

```bash
go vet ./...
go test -v -race -coverprofile=coverage.out ./...
go build ./...
```

## 2. Rules

* **No secrets in code or logs:** `DATABASE_URL` and `POCKETID_CLIENT_SECRET` come from the environment and are never logged.
* **Pinned dependencies:** third-party GitHub Actions and Docker base images are pinned by digest/commit SHA with a version comment.
* **Smoke-test safe startup:** `GET /healthz` must answer `200` immediately even if PostgreSQL or Pocket ID is unreachable; `GET /readyz` reflects PostgreSQL `LISTEN` readiness.

## 3. Commits & Releases

[Conventional Commits](https://www.conventionalcommits.org/), enforced locally by the `commit-msg` hook (`git config core.hooksPath .githooks`). Commit subjects become the release notes, so write them for a reader of the release.

Versions follow the rules shared by all hononeko repositories in [`hononeko/actions`](https://github.com/hononeko/actions):

* A `!` in the header (`feat!:`) or a `BREAKING CHANGE:` footer gives a **major** release.
* `feat:` gives a **minor** release.
* `docs:` and `test:` give no release.
* Every other type gives a **patch** release.

## 4. Repository Structure

```
.
├── .githooks/commit-msg
├── .github/workflows/
├── cmd/lldap-pocketid-sync/
├── internal/
│   ├── config/
│   ├── listener/
│   ├── pocketid/
│   ├── server/
│   └── syncer/
├── Dockerfile
├── AGENTS.md
└── README.md
```
