import pino from "pino";
import config from "../config/index.js";

/**
 * Centralized Logger (Pino)
 *
 * Why Pino?
 * - Fastest Node.js logger (significantly outperforms Winston/Bunyan)
 * - Structured JSON output — pipe-friendly for log aggregators (Loki, Datadog, etc.)
 * - pino-pretty for human-readable dev output
 * - Child loggers for scoped context (per-module namespacing)
 *
 * In production: set LOG_LEVEL=warn and pipe JSON to your log shipper.
 * In development: LOG_LEVEL=debug + pino-pretty for colored output.
 */
export const logger = pino({
  level: config.logLevel,
  transport:
    process.env.NODE_ENV !== "production"
      ? {
          target: "pino-pretty",
          options: {
            colorize: true,
            translateTime: "SYS:HH:MM:ss",
            ignore: "pid,hostname",
            messageFormat: "[{name}] {msg}",
          },
        }
      : undefined,
  base: { name: "akanebot" },
});
