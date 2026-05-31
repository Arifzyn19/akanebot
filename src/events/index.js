import { onMessagesUpsert } from "../handlers/message.handler.js";
import { onConnectionUpdate } from "../handlers/connection.handler.js";
import { onGroupParticipantsUpdate } from '../handlers/group.handler.js'
import { logger } from "../utils/logger.js";

export function bindEvents(sock, createClient) {
  sock.ev.on("connection.update", (update) => {
    onConnectionUpdate(update, createClient, sock);
  });
  
  sock.ev.on("creds.update", sock._saveCreds);
  
  sock.ev.on('lid-mapping.update', (payload) => {
    try {
      const mappings = Array.isArray(payload) ? payload : (payload?.mappings ?? [])
      for (const entry of mappings) {
        if (!entry) continue
        const lid = entry.lid ?? entry.newLid ?? entry.key
        const pn  = entry.pn  ?? entry.phoneNumber ?? entry.value
        if (lid && pn) logger.debug({ lid, pn }, 'LID mapping received')
      }
    } catch (err) {
      logger.warn({ err: err.message }, 'lid-mapping.update parse error — skipped')
    }
  })
  
  sock.ev.on("messages.upsert", (payload) => {
    onMessagesUpsert(payload, sock);
  });

  sock.ev.on("messages.update", (updates) => {
    logger.trace({ count: updates.length }, "messages.update");
  });

  sock.ev.on("messages.delete", (item) => {
    logger.trace({ item }, "messages.delete");
  });

  sock.ev.on('messages.reaction', (reactions) => {
    if (!Array.isArray(reactions)) return
    logger.trace({ count: reactions.length }, 'messages.reaction')
  })
  
  sock.ev.on('group-participants.update', (payload) => {
    if (!payload) return
    onGroupParticipantsUpdate(payload, sock)
  })

  sock.ev.on('groups.update', (updates) => {
    if (!Array.isArray(updates)) return
    logger.trace({ count: updates.length }, 'groups.update')
  })

  sock.ev.on('call', (calls) => {
    if (!Array.isArray(calls)) return
    logger.debug({ count: calls.length }, 'call event')
  })

  logger.debug("Events bound");
}
