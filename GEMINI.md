# AkaneBot — Project Context

This file provides the foundational context, architecture overview, and development guidelines for AkaneBot.

## 🚀 Project Overview

**AkaneBot** is a production-grade WhatsApp bot framework built on [Baileys](https://baileys.wiki) using **Node.js (ESM)**. It features a robust plugin-based architecture, a centralized middleware pipeline, and a high-level "Context" API that abstracts away the complexities of the underlying WhatsApp socket.

### Main Technologies
- **Runtime**: Node.js (>=20.0.0)
- **Library**: `baileys` (WhatsApp Web API)
- **Database**: `better-sqlite3` (SQLite)
- **Logging**: `pino` & `pino-pretty`
- **Utilities**: `axios`, `fluent-ffmpeg`, `node-cron`, `node-cache`

---

## 🏗️ Architecture

The project follows a modular, service-oriented structure:

- **`src/app.js`**: Application entry point. Handles bootstrap, database initialization, and socket creation.
- **`src/core/`**: The heart of the bot.
    - `context.js`: Wraps messages into a `ctx` object with helper methods (`reply`, `sendMedia`, `react`, etc.).
    - `serializer.js`: Normalizes raw Baileys protobufs into a clean, predictable object.
    - `router.js` & `loader.js`: Handles command discovery, prefix detection, and execution.
- **`src/handlers/`**: Event entry points.
    - `message.handler.js`: Processes `messages.upsert` events.
    - `connection.handler.js`: Manages socket connection states (QR, reconnects).
- **`src/database/`**: Data layer using a repository-like pattern with `better-sqlite3` in WAL mode for high performance.
- **`src/middleware/`**: Command execution pipeline (cooldowns, permission checks).
- **`src/services/`**: Pure business logic (Stickers, AI, Downloader) isolated from command-specific code.

---

## 🛠️ Building and Running

### Prerequisites
- Node.js v20+
- `ffmpeg` (installed on system for media processing)

### Commands
- **Install Dependencies**: `npm install`
- **Setup Environment**: `cp .env.example .env` (then fill in required variables)
- **Development Mode**: `npm run dev` (uses `--watch` for auto-reloading)
- **Production Start**: `npm start`
- **Database Migration**: `npm run db:migrate`
- **Database Seeding**: `npm run db:seed`

---

## ✍️ Development Conventions

### Adding a Command
Commands are automatically loaded from `src/commands/<category>/*.js`.
```js
export default {
  name: 'ping',
  aliases: ['p'],
  category: 'general',
  description: 'Check bot latency',
  cooldown: 5000, // ms
  async execute(ctx) {
    await ctx.reply('Pong! 🏓');
  }
};
```

### Context API (`ctx`)
Always use the `ctx` object in commands instead of `sock` for basic operations. This ensures code is testable and isolated from `baileys` internals.
- `ctx.reply(text)`: Reply to the message.
- `ctx.react(emoji)`: Add a reaction.
- `ctx.sendMedia(type, data, caption)`: Send image/video/etc.
- `ctx.downloadMedia()`: Downloads media from the current message.

### Plugins
Plugins in `src/plugins/*.plugin.js` are loaded at startup and can hook into the application lifecycle via `init()` and `destroy()`.

### Database Access
- Use the repository pattern. Avoid writing raw SQL in command files.
- All database logic should reside in `src/database/repositories/`.

### Logging
Use the centralized logger in `src/utils/logger.js`:
```js
import { logger } from '../utils/logger.js';
logger.info('Message');
logger.error({ err }, 'Failure details');
```

---

## 🔮 Future Roadmap (Inferred)
- [ ] Migration to PostgreSQL/Prisma for large-scale production.
- [ ] Redis integration for distributed cooldowns and caching.
- [ ] Full AI integration (OpenAI/Gemini) as a core service.
- [ ] Multi-session support.
