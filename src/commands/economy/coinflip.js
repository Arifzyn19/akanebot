import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

export default {
  name:        'coinflip',
  aliases:     ['cf', 'flip', 'koin'],
  category:    'economy',
  description: 'Flip koin — 50/50',
  cooldown:    5_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const wallet = walletRepo.find(ctx.sender)

    const rawAmount = ctx.args[0]?.toLowerCase()
    if (!rawAmount) return ctx.reply([
      '🪙 *Coinflip*',
      '',
      'Usage: `!cf <jumlah|all|half>`',
      '_Contoh: !cf 1000 | !cf all | !cf half_',
    ].join('\n'))

    let amount
    if (rawAmount === 'all') {
      amount = wallet?.cash ?? 0
    } else if (rawAmount === 'half') {
      amount = Math.floor((wallet?.cash ?? 0) / 2)
    } else {
      amount = parseInt(rawAmount)
    }

    if (!amount || amount <= 0) return ctx.reply('❌ Jumlah tidak valid.')
    if (!wallet || wallet.cash < amount)
      return ctx.reply(`❌ Cash tidak cukup. Punya: 🪙${formatNumber(wallet?.cash ?? 0)}`)

    const side  = Math.random() < 0.5
    const emoji = side ? '🟡' : '⚫'
    const label = side ? 'HEADS' : 'TAILS'
    const win   = Math.random() < 0.5

    walletRepo.addCash(ctx.sender, win ? amount : -amount)
    const newWallet = walletRepo.find(ctx.sender)

    await ctx.reply([
      `${emoji} *${label}!*`,
      '',
      win
        ? `✅ Kamu menang *🪙+${formatNumber(amount)}*!`
        : `❌ Kamu kalah *🪙-${formatNumber(amount)}*`,
      `💰 Cash: ${formatNumber(newWallet?.cash ?? 0)}`,
    ].join('\n'))
  },
}
