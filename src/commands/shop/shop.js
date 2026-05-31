import { shopService }  from '../../services/shop.service.js'
import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'

const RARITY_EMOJI = { common: '⬜', uncommon: '🟩', rare: '🟦', epic: '🟪', legendary: '🟨' }

export default {
  name:        'shop',
  aliases:     ['toko', 'store'],
  category:    'shop',
  description: 'Lihat & beli item di toko',
  cooldown:    5_000,

  async execute(ctx) {
    const sub = ctx.args[0]?.toLowerCase()

    // !shop buy <itemId> [qty]
    if (sub === 'buy' || sub === 'beli') {
      const itemId = ctx.args[1]
      const qty    = parseInt(ctx.args[2]) || 1
      if (!itemId) return ctx.reply('Usage: `!shop buy <item_id> [jumlah]`')

      userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

      try {
        const { item, total } = shopService.buy(ctx.sender, itemId, qty)
        const wallet = walletRepo.find(ctx.sender)

        return ctx.reply([
          `🛒 *Pembelian Berhasil!*`,
          `📦 ${item.name} ×${qty}`,
          `🪙 -${formatNumber(total)}`,
          `💰 Sisa: ${formatNumber(wallet?.cash ?? 0)}`,
        ].join('\n'))
      } catch (err) {
        return ctx.reply(`❌ ${err.message}`)
      }
    }

    // Default: tampilkan toko
    const grouped = shopService.getShopItems()
    const wallet  = walletRepo.find(ctx.sender)

    let text = `🏪 *Toko AkaneBot*\n`
    if (wallet) text += `💰 Cash: *${formatNumber(wallet.cash)}*\n`
    text += `\n`

    for (const [cat, items] of Object.entries(grouped)) {
      text += `*[ ${cat.toUpperCase()} ]*\n`
      items.forEach(item => {
        const emoji = RARITY_EMOJI[item.rarity] ?? '⬜'
        text += `${emoji} \`${item.id}\`\n`
        text += `  *${item.name}* — 🪙${formatNumber(item.price)}\n`
        text += `  _${item.description}_\n`
      })
      text += '\n'
    }

    text += `_Beli: !shop buy <id> [jumlah]_`
    await ctx.reply(text.trimEnd())
  },
}
