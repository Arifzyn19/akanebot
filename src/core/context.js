import config from '../config/index.js'

/**
 * Context Builder
 *
 * WHY a context object?
 * Commands should never touch `sock` directly for basic operations.
 * ctx provides a stable, high-level API surface so:
 *  1. Commands are 100% testable (mock ctx, no real WA connection needed)
 *  2. Changing Baileys internals only requires updating this one file
 *  3. Cleaner, more expressive command code
 */
export function buildContext(s, sock) {
  return {
    // ─── Core refs ──────────────────────────────────────────────────────────
    sock,
    msg:      s,
    raw:      s.raw,

    // ─── Addressing ─────────────────────────────────────────────────────────
    jid:      s.jid,
    sender:   s.sender,
    fromMe:   s.fromMe,
    isGroup:  s.isGroup,
    isPrivate: !s.isGroup,

    // ─── Text / args ────────────────────────────────────────────────────────
    text:      s.text,
    args:      s.args,
    rawArgs:   s.rawArgs,
    quoted:    s.quoted,
    mentions:  s.mentions,
    pushName:  s.pushName,
    timestamp: s.timestamp,

    // ─── Permissions ────────────────────────────────────────────────────────
    // Pakai senderAlt sebagai fallback — sesuai project asli
    isOwner: () =>
      config.ownerNumber.includes(s.sender) ||
      (s.senderAlt && config.ownerNumber.includes(s.senderAlt)),

    // ─── Messaging helpers ───────────────────────────────────────────────────

    /** Reply quoted */
    reply: (content, options = {}) => {
      const body = typeof content === 'string' ? { text: content } : content
      return sock.sendMessage(s.jid, { ...body, ...options }, { quoted: s.raw })
    },

    /** Send plain (tidak quoted) */
    send: (content, options = {}) => {
      const body = typeof content === 'string' ? { text: content } : content
      return sock.sendMessage(s.jid, { ...body, ...options })
    },

    /** Send ke JID tertentu */
    sendTo: (targetJid, content, options = {}) => {
      const body = typeof content === 'string' ? { text: content } : content
      return sock.sendMessage(targetJid, { ...body, ...options })
    },

    /** React dengan emoji */
    react: (emoji) =>
      sock.sendMessage(s.jid, { react: { text: emoji, key: s.key } }),

    /** Send media */
    sendMedia: (type, data, caption = '', options = {}) =>
      sock.sendMessage(
        s.jid,
        { [type]: typeof data === 'string' ? { url: data } : data, caption, ...options },
        { quoted: s.raw }
      ),

    /**
     * Send link preview dengan thumbnail gambar.
     * Adapted dari kode user — pakai prepareWAMessageMedia untuk upload thumbnail.
     *
     * @param {string}  text        Teks pesan utama
     * @param {string}  url         URL yang akan di-preview
     * @param {string}  title       Judul link preview
     * @param {string}  desc        Deskripsi link preview
     * @param {Buffer}  thumbBuffer Buffer gambar thumbnail
     * @param {object}  [quoted]    Quoted message (raw) — opsional
     */
    sendLinkPreview: async (text, url, title, desc, thumbBuffer, quoted = null) => {
      const {
        prepareWAMessageMedia,
        generateWAMessageFromContent,
      } = await import('baileys')

      const { imageMessage } = await prepareWAMessageMedia(
        { image: thumbBuffer },
        {
          upload:              sock.waUploadToServer,
          mediaTypeOverride:   'thumbnail-link',
        }
      )

      const msg = {
        extendedTextMessage: {
          text:                 `${url}\n${text}`,
          matchedText:          url,
          title,
          description:          desc,
          previewType:          0,
          jpegThumbnail:        imageMessage.jpegThumbnail || thumbBuffer,
          thumbnailDirectPath:  imageMessage.directPath,
          thumbnailSha256:      imageMessage.fileSha256,
          thumbnailEncSha256:   imageMessage.fileEncSha256,
          mediaKey:             imageMessage.mediaKey,
          mediaKeyTimestamp:    imageMessage.mediaKeyTimestamp,
          thumbnailHeight:      523,
          thumbnailWidth:       1024,
        },
      }

      const result = await generateWAMessageFromContent(s.jid, msg, {
        quoted:   quoted ?? s.raw,
        userJid:  sock.user?.jid ?? sock.user?.id,
        upload:   sock.waUploadToServer,
      })

      return sock.relayMessage(s.jid, result.message, {
        messageId: result.key.id,
      })
    },

    /** Delete pesan */
    deleteMessage: (msgKey = s.key) =>
      sock.sendMessage(s.jid, { delete: msgKey }),

    /** Download media dari pesan ini */
    downloadMedia: () => {
      if (!s.isMedia) return Promise.resolve(null)
      return sock.downloadMediaMessage(s.raw)
    },

    /** Typing indicator */
    typing:     () => sock.sendPresenceUpdate('composing', s.jid),
    stopTyping: () => sock.sendPresenceUpdate('paused', s.jid),

    /** Mark read */
    markRead: () => sock.readMessages([s.key]),
  }
}
