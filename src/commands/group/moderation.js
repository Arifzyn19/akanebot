import { logger } from '../../utils/logger.js'

async function getBotId(sock) {
  return sock.user?.id ?? sock.authState?.creds?.me?.id
}

function normalizeJid(jid = '') {
  return jid.replace(/:\d+(?=@)/, '')
}

async function assertBotIsAdmin(sock, jid) {
  const meta = await sock.groupMetadata(jid)

  const botIds = [
    normalizeJid(sock.user?.id),
    normalizeJid(sock.user?.lid),
  ].filter(Boolean)

  const botMember = meta.participants.find(p => {
    const pid = normalizeJid(p.id)
    const phone = normalizeJid(p.phoneNumber)

    return botIds.includes(pid) || botIds.includes(phone)
  })

  if (!botMember || !['admin', 'superadmin'].includes(botMember.admin)) {
    throw new Error('Bot harus jadi admin untuk melakukan ini.')
  }

  return meta
}

// ─── Kick ────────────────────────────────────────────────────────────────────
export const kickCommand = {
  name:        'kick',
  aliases:     ['keluarkan', 'remove'],
  category:    'group',
  description: 'Kick member dari grup',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const targets = ctx.mentions.length ? ctx.mentions : null
    if (!targets) return ctx.reply('Usage: `!kick @tag`')

    try {
      await assertBotIsAdmin(ctx.sock, ctx.jid)

      for (const jid of targets) {
        if (jid === ctx.sender) return ctx.reply('❌ Tidak bisa kick diri sendiri.')
        await ctx.sock.groupParticipantsUpdate(ctx.jid, [jid], 'remove')
      }

      const names = targets.map(j => `@${j.split('@')[0]}`).join(', ')
      await ctx.reply(`✅ ${names} berhasil di-kick.`, { mentions: targets })

    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}

// ─── Promote ─────────────────────────────────────────────────────────────────
export const promoteCommand = {
  name:        'promote',
  aliases:     ['jadiadmin', 'promot'],
  category:    'group',
  description: 'Jadikan member sebagai admin',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const targets = ctx.mentions.length ? ctx.mentions : null
    if (!targets) return ctx.reply('Usage: `!promote @tag`')

    try {
      await assertBotIsAdmin(ctx.sock, ctx.jid)
      await ctx.sock.groupParticipantsUpdate(ctx.jid, targets, 'promote')
      const names = targets.map(j => `@${j.split('@')[0]}`).join(', ')
      await ctx.reply(`✅ ${names} sekarang jadi admin!`, { mentions: targets })
    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}

// ─── Demote ───────────────────────────────────────────────────────────────────
export const demoteCommand = {
  name:        'demote',
  aliases:     ['cabutadmin', 'turunkan'],
  category:    'group',
  description: 'Cabut status admin member',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const targets = ctx.mentions.length ? ctx.mentions : null
    if (!targets) return ctx.reply('Usage: `!demote @tag`')

    try {
      await assertBotIsAdmin(ctx.sock, ctx.jid)
      await ctx.sock.groupParticipantsUpdate(ctx.jid, targets, 'demote')
      const names = targets.map(j => `@${j.split('@')[0]}`).join(', ')
      await ctx.reply(`✅ Admin ${names} dicabut.`, { mentions: targets })
    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
