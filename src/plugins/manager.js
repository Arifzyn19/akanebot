import { logger } from "../utils/logger.js";

/**
 * Plugin Manager
 *
 * Menyimpan semua plugin yang sudah di-load.
 * Menyediakan runProcessors() untuk message pipeline.
 */
class PluginManager {
  constructor() {
    /** @type {object[]} */
    this._plugins = [];
  }

  register(plugin) {
    this._plugins.push(plugin);
  }

  /**
   * Jalankan semua plugin yang punya processMessage().
   * Return false jika ada plugin yang menghentikan pesan.
   */
  async runProcessors(serialized, sock) {
    for (const plugin of this._plugins) {
      if (typeof plugin.processMessage !== "function") continue;
      try {
        const ok = await plugin.processMessage(serialized, sock);
        if (ok === false) return false;
      } catch (err) {
        logger.error({ err, plugin: plugin.name }, "Plugin processor error");
      }
    }
    return true;
  }
}

export const pluginManager = new PluginManager();
