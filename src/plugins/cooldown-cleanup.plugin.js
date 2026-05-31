import { cooldownRepo } from "../database/repositories/index.js";
import { logger } from "../utils/logger.js";

/**
 * Cooldown Cleanup Plugin
 *
 * Bersihkan expired cooldown rows dari DB secara periodik.
 * Tanpa ini, tabel cooldowns akan terus tumbuh.
 */
export default {
  name: "cooldown-cleanup",

  init() {
    // Jalankan langsung saat startup
    this._run();

    // Lalu setiap 10 menit
    this._interval = setInterval(() => this._run(), 10 * 60 * 1000);
    logger.debug("[CooldownCleanup] Plugin initialized");
  },

  destroy() {
    clearInterval(this._interval);
  },

  _run() {
    const deleted = cooldownRepo.cleanup();
    if (deleted > 0)
      logger.debug(`[CooldownCleanup] Removed ${deleted} expired rows`);
  },
};
