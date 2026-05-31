import config from "../config/index.js";

/**
 * Context Builder
 *
 * WHY a context object?
 * Commands should never touch `sock` directly for basic operations.
 * ctx provides a stable, high-level API surface so:
 *  1. Commands are 100% testable (mock ctx, no real WA connection needed)
 *  2. Changing Baileys internals only requires updating this one file
 *  3. Cleaner, more expressive command code
 *
 * @param {SerializedMessage} s - serialized message
 * @param {import('baileys').WASocket} sock
 * @returns {Context}
 */
export function buildContext(s, sock) {
  return {
    // ─── Core refs ──────────────────────────────────────────────────────────
    sock,
    msg: s,
    raw: s.raw,

    // ─── Addressing ─────────────────────────────────────────────────────────
    jid: s.jid,
    sender: s.sender,
    fromMe: s.fromMe,
    isGroup: s.isGroup,
    isPrivate: !s.isGroup,

    // ─── Text / args ────────────────────────────────────────────────────────
    text: s.text,
    args: s.args,
    rawArgs: s.rawArgs,
    quoted: s.quoted,
    mentions: s.mentions,
    pushName: s.pushName,
    timestamp: s.timestamp,

    // ─── Permissions ────────────────────────────────────────────────────────
    isOwner: () => config.ownerNumber.includes(s.senderAlt),
    
    // ─── Messaging helpers ──────────────────────────────────────────────────

    /**
     * Reply to the incoming message (quoted)
     * @param {string|object} content  Plain string or full Baileys content object
     * @param {object} [options]
     */
    reply: (content, options = {}) => {
      const body = typeof content === "string" ? { text: content } : content;
      return sock.sendMessage(
        s.jid,
        { ...body, ...options },
        { quoted: s.raw },
      );
    },

    /**
     * Send a plain message (not quoted)
     */
    send: (content, options = {}) => {
      const body = typeof content === "string" ? { text: content } : content;
      return sock.sendMessage(s.jid, { ...body, ...options });
    },

    /**
     * Send to an arbitrary JID
     */
    sendTo: (targetJid, content, options = {}) => {
      const body = typeof content === "string" ? { text: content } : content;
      return sock.sendMessage(targetJid, { ...body, ...options });
    },

    /**
     * React to the triggering message with an emoji
     */
    react: (emoji) =>
      sock.sendMessage(s.jid, { react: { text: emoji, key: s.key } }),

    /**
     * Send media (image / video / audio / document / sticker)
     * @param {'image'|'video'|'audio'|'document'|'sticker'} type
     * @param {Buffer|string} data  Buffer or URL string
     * @param {string} [caption]
     */
    sendMedia: (type, data, caption = "", options = {}) =>
      sock.sendMessage(
        s.jid,
        {
          [type]: typeof data === "string" ? { url: data } : data,
          caption,
          ...options,
        },
        { quoted: s.raw },
      ),

    /**
     * Delete a message
     */
    deleteMessage: (msgKey = s.key) =>
      sock.sendMessage(s.jid, { delete: msgKey }),

    /**
     * Download media from the current message (lazy — only when needed)
     */
    downloadMedia: () => {
      if (!s.isMedia) return Promise.resolve(null);
      return sock.downloadMediaMessage(s.raw);
    },

    /**
     * Show typing indicator in this chat
     */
    typing: () => sock.sendPresenceUpdate("composing", s.jid),
    stopTyping: () => sock.sendPresenceUpdate("paused", s.jid),

    /**
     * Mark this message as read
     */
    markRead: () => sock.readMessages([s.key]),
  };
}
