import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'
import { phoneToJid }           from '../../utils/jid.js'

export default {
  name:        'transfer',
  aliases:     ['kirim', 'tf'],
  category:    'economy',
  description: 'Transfer cash ke user lain',
  cooldown:    10_000,

  async execute(ctx) {
    // Usage: !transfer @mention 1000
    //    or: !transfer 628xxx 1000 (nomor langsung)
    const mention = ctx.mentions[0]
    const amount  = parseInt(ctx.args[mention ? 0 : 1])

    if (!mention && !ctx.args[0]) {
      return ctx.reply('Usage: `!transfer @tag jumlah` atau `!transfer nomor jumlah`')
    }

    const targetJid = mention ?? phoneToJid(ctx.args[0])
    if (!amount || amount <= 0) return ctx.reply('❌ Jumlah tidak valid.')
    if (targetJid === ctx.sender) return ctx.reply('❌ Tidak bisa transfer ke diri sendiri.')

    // Pastikan target ada di DB
    const target = userRepo.findById(targetJid)
    if (!target) return ctx.reply('❌ User tujuan belum terdaftar.')

    try {
      walletRepo.transfer(ctx.sender, targetJid, amount)

      const senderWallet = walletRepo.find(ctx.sender)
      await ctx.reply([
        `✅ *Transfer Berhasil!*`,
        ``,
        `➡️  Ke     : @${targetJid.split('@')[0]}`,
        `🪙 Jumlah : *${formatNumber(amount)}*`,
        `💰 Sisa   : *${formatNumber(senderWallet.cash)}*`,
      ].join('\n'), {
        mentions: [targetJid],
      })

    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
