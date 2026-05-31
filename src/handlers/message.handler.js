import { jidNormalizedUser } from "baileys";
import { serialize }     from '../core/serializer.js'
import { route }         from '../core/router.js'
import { logger }        from '../utils/logger.js'
import { isStatus }      from '../utils/jid.js'
import { pluginManager } from '../plugins/manager.js'
import { aiService }     from '../services/ai.service.js'
import config            from '../config/index.js'

export async function onMessagesUpsert({ messages, type }, sock) {
  if (type !== 'notify') return

  for (const msg of messages) {
    try {
      if (!msg.message) continue
      if (isStatus(msg.key?.remoteJid)) continue

      const serialized = serialize(msg, sock)
      if (!serialized) continue
      if (serialized.fromMe && !config.respondToSelf) continue

      logger.trace({ jid: serialized.jid, type: serialized.type }, 'Incoming message')

      // Plugin processors (antilink, antiflood, dll)
      const proceed = await pluginManager.runProcessors(serialized, sock)
      if (!proceed) continue

      // ── Mention handler ────────────────────────────────────────────────────
      // Kalau bot di-mention dan AI aktif → auto-reply
      const botId  = jidNormalizedUser(sock.user?.id)
      const isMentioned = botId && serialized.mentions?.includes(botId)

      if (isMentioned && serialized.text && !serialized.text.startsWith(config.prefix)) {
        if (aiService.isAvailable()) {
          const prompt = serialized.text
            .replace(new RegExp(`@${botId?.split('@')[0]}`, 'g'), '')
            .trim()

          if (prompt) {
            try {
              const response = await aiService.chat(prompt)
              await sock.sendMessage(serialized.jid, { text: `🤖 ${response}` }, { quoted: msg })
            } catch { /* silent fail */ }
          }
        } else {
          // Kalau tidak ada AI, balas dengan sapaan singkat
          await sock.sendMessage(serialized.jid, {
            text: `👋 Halo! Ketik *${config.prefix}help* untuk lihat command.`,
          }, { quoted: msg })
        }
        continue
      }
      
      await route(serialized, sock)

    } catch (err) {
      logger.error({ err, msgId: msg.key?.id }, 'Unhandled error in message handler')
    }
  }
}
