import { logger } from "../utils/logger.js";

/**
 * Example Plugin
 *
 * Plugins are self-contained modules that hook into the bot's lifecycle.
 * They're loaded automatically from src/plugins/ at startup.
 *
 * Use cases for plugins:
 *  - Cron jobs (auto-broadcast, cleanup tasks)
 *  - Webhook listeners (incoming payment notifications, etc.)
 *  - Third-party integrations (Discord bridge, Telegram relay)
 *  - Analytics / metrics collection
 *  - Custom event hooks
 *
 * A plugin MUST export a default object with at minimum an `init()` method.
 */
export default {
  name: "example-plugin",
  version: "1.0.0",

  /** Called once at startup after commands are loaded */
  async init() {
    logger.info("[ExamplePlugin] Initialized");

    // Example: start a periodic task
    // this._interval = setInterval(() => this.tick(), 60_000)
  },

  /** Called if the plugin is hot-unloaded (future feature) */
  async destroy() {
    // clearInterval(this._interval)
    logger.info("[ExamplePlugin] Destroyed");
  },

  // Internal methods
  tick() {
    logger.debug("[ExamplePlugin] Tick");
  },
};
