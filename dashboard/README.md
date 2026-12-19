# AkaneBot dashboard

Vite + React + TypeScript SPA. It talks to the bot's REST API and events
WebSocket directly from the browser; the token is the operator's API key,
kept in sessionStorage only.

## Develop

```sh
npm install
npm run dev          # http://localhost:5173 (always a CORS-allowed origin)
```

The API defaults to `http://127.0.0.1:8090`. Override at build time:

```sh
VITE_API_BASE=https://akane.example.com npm run build
```

## Deploy to Vercel

```sh
npm i -g vercel   # or npx vercel
vercel --prod
```

Set the project env var `VITE_API_BASE` to the public URL of the bot API
(it must be reachable over HTTPS from the browser), then on the bot:

```sh
AKANE_API_CORS_ORIGINS=https://<your-app>.vercel.app
```

(or `api.cors_origins` in config.yaml). Localhost origins are always allowed;
wildcards never are.

## Notes

- The API key is a long-lived credential: use a scoped key, not the bootstrap
  key, and revoke it from the dashboard when done.
- The events socket authenticates with a one-time ticket carried as a
  `ticket.<value>` WebSocket subprotocol (browsers cannot set headers).
