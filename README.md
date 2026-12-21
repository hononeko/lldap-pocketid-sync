# lldap-pocketid-sync

Event-driven bridge that listens to PostgreSQL `NOTIFY` events on an LLDAP database (and exposes an internal `POST /sync` webhook) to immediately trigger LDAP synchronization in Pocket ID v3 (`POST /api/admin/application-configuration/sync-ldap`) using OAuth2 `client_credentials`.

## PostgreSQL Trigger (LLDAP Database)

Install once on LLDAP's PostgreSQL database:

```sql
CREATE OR REPLACE FUNCTION notify_lldap_change() RETURNS trigger AS $$
BEGIN
  PERFORM pg_notify('lldap_changed', TG_TABLE_NAME);
  RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER lldap_users_notify AFTER INSERT OR UPDATE OR DELETE ON users
  FOR EACH STATEMENT EXECUTE FUNCTION notify_lldap_change();
CREATE TRIGGER lldap_groups_notify AFTER INSERT OR UPDATE OR DELETE ON groups
  FOR EACH STATEMENT EXECUTE FUNCTION notify_lldap_change();
CREATE TRIGGER lldap_memberships_notify AFTER INSERT OR UPDATE OR DELETE ON memberships
  FOR EACH STATEMENT EXECUTE FUNCTION notify_lldap_change();
```

## Configuration

| Variable | Required | Default | Description |
|---|---|---|---|
| `DATABASE_URL` | Yes | — | PostgreSQL connection string for LLDAP's database |
| `PG_CHANNEL` | No | `lldap_changed` | PostgreSQL `LISTEN` channel name |
| `POCKETID_URL` | Yes | — | Pocket ID base URL (e.g. `http://pocket-id.security.svc.cluster.local:1411`) |
| `POCKETID_TOKEN_URL` | No | `<POCKETID_URL>/api/oidc/token` | OAuth2 token endpoint |
| `POCKETID_CLIENT_ID` | Yes | — | Confidential OIDC client ID with `config:write` built-in API access |
| `POCKETID_CLIENT_SECRET` | Yes | — | Client secret |
| `POCKETID_SCOPE` | No | `""` | Optional OAuth2 scope string |
| `LISTEN_ADDR` | No | `:8080` | HTTP server listen address |
| `DEBOUNCE_DURATION` | No | `3s` | Quiet period to coalesce bursty LLDAP edits |
| `SYNC_TIMEOUT` | No | `30s` | Per-sync HTTP timeout |
| `TRIGGER_ON_START` | No | `true` | Queue a sync on startup |

## Endpoints

- `GET /healthz` — Always `200 OK` when the HTTP server is running (liveness probe).
- `GET /readyz` — `200 OK` when PostgreSQL `LISTEN` is connected, `503 Service Unavailable` otherwise.
- `POST /sync` — Queues a debounced LDAP sync (`202 Accepted`); pass `?wait=true` to execute synchronously and wait for the result (`200 OK` / `502 Bad Gateway`).
