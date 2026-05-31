import "dotenv/config";

import { createSocket } from "./lib/socket.js";

import { loadCommands, loadPlugins } from "./core/loader.js";

import { bindEvents } from "./events/index.js";

import { setupDatabase } from "./database/setup.js";

import { logger } from "./utils/logger.js";
import { printBanner } from "./utils/banner.js";

process.on("uncaughtException", (err) => {
  logger.error({ err }, "uncaughtException");
});

process.on("unhandledRejection", (reason) => {
  logger.error({ reason }, "unhandledRejection");
});

process.on("SIGINT", () => {
  logger.info("SIGINT — shutting down");

  process.exit(0);
});

process.on("SIGTERM", () => {
  logger.info("SIGTERM — shutting down");

  process.exit(0);
});

async function bootstrap() {
  printBanner();

  logger.info("🗄️ Initializing database...");

  await setupDatabase();

  logger.info("📦 Loading commands...");

  await loadCommands();

  logger.info("🔌 Loading plugins...");

  await loadPlugins();

  logger.info("🔗 Creating WhatsApp socket...");

  await createSocket();
  
  logger.info("🚀 Bot ready!");
}

bootstrap().catch((err) => {
  logger.fatal({ err }, "Fatal bootstrap error");

  process.exit(1);
});
