import { groupRepo, userRepo } from '../database/repositories/index.js'
import { logger }              from '../utils/logger.js'

/**
 * Group Participants Handler
 *
 * Handle event `group-participants.update` dari Baileys:
 *  - add    → welcome message
 *  - remove → leave message
 *  - promote/demote → log saja
 *
 * Dipanggil dari events/index.js
 */
export async function onGroupParticipantsUpdate({ id, participants, action }, sock) {
  if (!id || !participants?.length) return
  
  try {
    const group = groupRepo.find(id)

    if (action === 'add') {
      if (!group?.welcome) return

      const meta = await sock.groupMetadata(id).catch(() => null)

      for (const participant of participants) {
        const jid = participant.phoneNumber || participant.id
    
        userRepo.ensure(jid)

        const pushName  = meta?.participants?.find(p => p.id === jid)?.notify ?? jid.split('@')[0]
        const groupName = meta?.subject ?? 'grup ini'
        const memberCount = meta?.participants?.length ?? 0

        const msg = group.welcome_msg
          ? group.welcome_msg
              .replace(/{name}/gi,    `@${jid.split('@')[0]}`)
              .replace(/{group}/gi,   groupName)
              .replace(/{count}/gi,   memberCount.toString())
          : [
              `👋 Selamat datang @${jid.split('@')[0]}!`,
              `🏠 Kamu adalah anggota ke-*${memberCount}* di *${groupName}*`,
              ``,
              `_Ketik !help untuk melihat command bot_`,
            ].join('\n')

        await sock.sendMessage(id, { text: msg, mentions: [jid] })
          .catch(err => logger.warn({ err: err.message }, '[Welcome] Failed to send'))
      }
    }

    if (action === 'remove') {
      if (!group?.welcome) return   // Gunakan flag welcome untuk leave juga

      for (const participant of participants) {
        const jid = participant.phoneNumber || participant.id
        
        const meta = await sock.groupMetadata(id).catch(() => null)
        const groupName = meta?.subject ?? 'grup ini'

        await sock.sendMessage(id, {
          text: `👋 @${jid.split('@')[0]} telah meninggalkan *${groupName}*. Sampai jumpa!`,
          mentions: [jid],
        }).catch(err => logger.warn({ err: err.message }, '[Leave] Failed to send'))
      }
    }

    if (action === 'promote') {
      logger.debug({ id, participants }, 'Members promoted to admin')
    }

    if (action === 'demote') {
      logger.debug({ id, participants }, 'Members demoted from admin')
    }

  } catch (err) {
    logger.error({ err, id, action }, 'onGroupParticipantsUpdate error')
  }
}
