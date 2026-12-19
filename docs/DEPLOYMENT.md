# Deployment guide

AkaneBot is one Go binary plus PostgreSQL. It is API-first: the WhatsApp
sessions, commands, plugins and the REST/WebSocket API all run in one process.

## Requirements

- Linux (amd64/arm64 tested builds) or Windows (amd64 build tested)
- PostgreSQL 15+ (16/17 work; 15 is what the test suite runs against)
- No Redis, no Node, no external queue

## 1. Database

Create a role and two databases (one for the bot, one for tests if you run them):

```sql
CREATE ROLE akane LOGIN PASSWORD 'change-me';
CREATE DATABASE akane OWNER akane;
```

The app schema (default `akane`) and the whatsmeow schema (default `whatsmeow`)
are created and migrated at first boot. They must differ.

## 2. Configuration

Copy `config.example.yaml` to `config.yaml` and edit it, or set environment
variables. Precedence: `AKANE_*` env > YAML > defaults. **Secrets belong in the
environment**, never in the file:

```sh
export AKANE_DATABASE_URL='postgres://akane:change-me@127.0.0.1:5432/akane?sslmode=disable'
export AKANE_API_BOOTSTRAP_KEY='<32+ random chars>'   # inserted once with all scopes
```

The full variable list is in [ENVIRONMENT.md](ENVIRONMENT.md).

## 3. First boot and pairing

```sh
./bin/akane-server        # creates schemas, migrates, serves on 127.0.0.1:8080
```

Pair a device with the local CLI (QR stays on the terminal) or the API:

```sh
./bin/akane pair                         # terminal QR
# or, over the API:
curl -s -XPOST localhost:8080/api/v1/sessions -H "Authorization: Bearer $KEY"
curl -s localhost:8080/api/v1/sessions/<id>/pairing -H "Authorization: Bearer $KEY"
```

## 4. Reverse proxy with TLS

The API speaks plain HTTP and binds loopback by default. Terminate TLS at a
proxy and keep the bot on `127.0.0.1`. A non-loopback bind additionally
requires `server.public: true`, which is an explicit decision to expose it.

Caddy:

```caddyfile
akane.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

nginx:

```nginx
server {
    listen 443 ssl http2;
    server_name akane.example.com;
    ssl_certificate     /etc/letsencrypt/live/akane.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/akane.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_read_timeout 300s;   # WebSocket events
    }
}
```

Notes:
- The WebSocket endpoint `/api/v1/events` needs `Upgrade`/`Connection` headers
  and a long read timeout, as above.
- CORS is a closed localhost allow-list; a browser dashboard served from
  another origin needs it extended in code, by design.
- Never expose port 8080 publicly without TLS and a strong bootstrap key.

## 5. Run as a service

systemd unit:

```ini
[Unit]
Description=AkaneBot
After=network-online.target postgresql.service

[Service]
User=akane
EnvironmentFile=/etc/akane/env
ExecStart=/usr/local/bin/akane-server -config /etc/akane/config.yaml
Restart=on-failure
RestartSec=5
# Graceful shutdown drains jobs and events.
KillSignal=SIGTERM
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

`/etc/akane/env` (mode 0600) holds `AKANE_DATABASE_URL` and
`AKANE_API_BOOTSTRAP_KEY`.

## 6. Docker

```sh
export POSTGRES_PASSWORD=change-me
export AKANE_API_BOOTSTRAP_KEY=$(openssl rand -base64 32)
podman compose up -d     # or: docker compose up -d
```

The compose file publishes the API on `127.0.0.1:8080` only and keeps data in
the `pgdata` volume.

## 7. Upgrades

Back up first ([BACKUP.md](BACKUP.md)), then swap the binary and restart.
Migrations apply forward at boot; rolling back means restoring the dump and the
old binary together.

## 8. Operations

- `GET /health/live`, `/health/ready` for probes; `GET /metrics` for counters;
  `GET /version` for the build.
- Logs are structured (`json` or `text`) on stderr; rotate externally.
- Audit entries live in `audit_logs`, retained per
  [RETENTION.md](RETENTION.md).
