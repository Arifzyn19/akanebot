import { shopService }  from '../../services/shop.service.js'
import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'

export default {
  name:        'sell',
  aliases:     ['jual'],
  category:    'shop',
  description: 'Jual item dari inventory',
  cooldown:    5_000,

  async execute(ctx) {
    const itemId = ctx.args[0]
    const qty    = parseInt(ctx.args[1]) || 1

    if (!itemId) return ctx.reply('Usage: `!sell <item_id> [jumlah]`')

    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    try {
      const { item, earned } = shopService.sell(ctx.sender, itemId, qty)
      const wallet = walletRepo.find(ctx.sender)

      await ctx.reply([
        `💸 *Item Terjual!*`,
        `📦 ${item.name} ×${qty}`,
        `🪙 +${formatNumber(earned)}`,
        `💰 Cash: ${formatNumber(wallet?.cash ?? 0)}`,
      ].join('\n'))
    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
