import { robService }         from '../../services/rob.service.js'
import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'
import { phoneToJid }           from '../../utils/jid.js'

export default {
  name:        'rob',
  aliases:     ['rampok', 'steal'],
  category:    'rpg',
  description: 'Coba rampok cash user lain',
  cooldown:    24 * 60 * 60 * 1000,   // 24 jam

  async execute(ctx) {
    const targetJid = ctx.mentions[0] ?? (ctx.args[0] ? phoneToJid(ctx.args[0]) : null)

    if (!targetJid)        return ctx.reply('Usage: `!rob @tag`')
    if (targetJid === ctx.sender) return ctx.reply('❌ Tidak bisa merampok diri sendiri.')

    const target = userRepo.findById(targetJid)
    if (!target)           return ctx.reply('❌ User tersebut belum terdaftar.')

    try {
      await ctx.react('🔫')
      const result = robService.attempt(ctx.sender, targetJid)
      const myWallet = walletRepo.find(ctx.sender)

      if (result.success) {
        await ctx.reply([
          `🔫 *BERHASIL DIRAMPOK!*`,
          ``,
          `👤 Target : @${targetJid.split('@')[0]}`,
          `💰 Dicuri : *🪙${formatNumber(result.stolen)}*`,
          `📊 Cash kamu : 🪙${formatNumber(myWallet?.cash ?? 0)}`,
        ].join('\n'), { mentions: [targetJid] })
      } else {
        await ctx.reply([
          `🚔 *GAGAL MERAMPOK!*`,
          ``,
          `👤 Target : @${targetJid.split('@')[0]}`,
          `💸 Denda  : *🪙${formatNumber(result.penalty)}*`,
          `📊 Cash kamu : 🪙${formatNumber(myWallet?.cash ?? 0)}`,
          `\n_Coba lagi 24 jam lagi..._`,
        ].join('\n'), { mentions: [targetJid] })
      }
    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
