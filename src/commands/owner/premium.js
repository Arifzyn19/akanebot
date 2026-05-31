import { userRepo }   from '../../database/repositories/index.js'
import { phoneToJid } from '../../utils/jid.js'

const DURATIONS = {
  '1d': 1 * 24 * 60 * 60 * 1000,
  '3d': 3 * 24 * 60 * 60 * 1000,
  '7d': 7 * 24 * 60 * 60 * 1000,
  '30d': 30 * 24 * 60 * 60 * 1000,
}

export const addpremCommand = {
  name:        'addprem',
  aliases:     ['addpremium', 'giveprem'],
  category:    'owner',
  description: 'Berikan premium ke user',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const target = ctx.mentions[0] ?? (ctx.args[0] ? phoneToJid(ctx.args[0]) : null)
    const dur    = ctx.args[ctx.mentions[0] ? 0 : 1]?.toLowerCase() ?? '30d'

    if (!target) return ctx.reply('Usage: `!addprem @tag 7d` (1d/3d/7d/30d)')

    const ms = DURATIONS[dur] ?? DURATIONS['30d']
    userRepo.ensure(target)
    userRepo.setPremium(target, ms)

    await ctx.reply([
      `👑 *Premium Diberikan!*`,
      `👤 @${target.split('@')[0]}`,
      `⏱ Durasi: *${dur}*`,
    ].join('\n'), { mentions: [target] })
  },
}

export const removepremCommand = {
  name:        'removeprem',
  aliases:     ['delprem', 'revokeprem'],
  category:    'owner',
  description: 'Cabut premium user',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const target = ctx.mentions[0] ?? (ctx.args[0] ? phoneToJid(ctx.args[0]) : null)
    if (!target) return ctx.reply('Usage: `!removeprem @tag`')

    userRepo.removePremium(target)
    await ctx.reply(`✅ Premium @${target.split('@')[0]} dicabut.`, { mentions: [target] })
  },
}
