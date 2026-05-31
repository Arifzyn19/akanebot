import { groupRepo } from "../database/repositories/index.js";
import { logger } from "../utils/logger.js";

const LINK_REGEX = /https?:\/\//i;
const WA_LINK = /chat\.whatsapp\.com/i;

/**
 * Antilink Plugin
 *
 * Kalau antilink aktif di grup, hapus pesan yang mengandung link.
 * Pakai sock yang disimpan saat init.
 *
 * Lifecycle:
 *  - Plugin.init(sock) dipanggil dari events/index.js setelah connect
 *  - processMessage(serialized, sock) dipanggil dari message.handler
 */
export default {
  name: "antilink",

  init() {
    logger.debug("[Antilink] Plugin initialized");
  },

  /**
   * Dipanggil dari message handler sebelum routing ke commands.
   * Return true = lanjut ke router
   * Return false = pesan dihentikan di sini
   *
   * @param {SerializedMessage} s
   * @param {import('baileys').WASocket} sock
   */
  async processMessage(s, sock) {
    if (!s.isGroup) return true;
    if (s.fromMe) return true;

    const group = groupRepo.find(s.jid);
    if (!group?.antilink) return true;

    const hasLink = LINK_REGEX.test(s.text) || WA_LINK.test(s.text);
    if (!hasLink) return true;

    try {
      // Hapus pesan
      await sock.sendMessage(s.jid, { delete: s.key });

      // Warn user
      await sock.sendMessage(s.jid, {
        text: `⚠️ @${s.sender.split("@")[0]} link tidak diizinkan di grup ini!`,
        mentions: [s.sender],
      });

      logger.info({ jid: s.jid, sender: s.sender }, "[Antilink] Link removed");
    } catch (err) {
      logger.error({ err }, "[Antilink] Failed to delete message");
    }

    return false; // Stop routing — pesan sudah ditangani
  },
};
