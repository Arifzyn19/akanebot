import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

export default {
  name:        'balance',
  aliases:     ['bal', 'saldo', 'dompet'],
  category:    'economy',
  description: 'Lihat saldo kamu',
  cooldown:    5_000,

  async execute(ctx) {
    // Pastikan user ada di DB, update pushName sekaligus
    const user   = userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const wallet = walletRepo.find(ctx.sender)

    const total = (wallet?.cash ?? 0) + (wallet?.bank ?? 0)

    const text = [
      `💰 *Dompet ${user.push_name || 'Kamu'}*`,
      ``,
      `🪙 Cash  : *${formatNumber(wallet?.cash ?? 0)}*`,
      `🏦 Bank  : *${formatNumber(wallet?.bank ?? 0)}* / ${formatNumber(wallet?.bank_limit ?? 10000)}`,
      `📊 Total : *${formatNumber(total)}*`,
      `⭐ Level : *${user.level}* (${formatNumber(user.exp)} / ${formatNumber(userRepo.expForLevel(user.level + 1))} EXP)`,
    ].join('\n')

    await ctx.reply(text)
  },
}
