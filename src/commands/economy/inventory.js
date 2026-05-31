import { userRepo, inventoryRepo } from '../../database/repositories/index.js'

const RARITY_EMOJI = {
  common:    '⬜',
  uncommon:  '🟩',
  rare:      '🟦',
  epic:      '🟪',
  legendary: '🟨',
}

export default {
  name:        'inventory',
  aliases:     ['inv', 'bag', 'tas'],
  category:    'economy',
  description: 'Lihat inventory kamu',
  cooldown:    5_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    const items = inventoryRepo.getAll(ctx.sender)
    if (!items.length) return ctx.reply('🎒 Inventory kamu kosong.')

    // Group by category
    const grouped = items.reduce((acc, item) => {
      const cat = item.category
      if (!acc[cat]) acc[cat] = []
      acc[cat].push(item)
      return acc
    }, {})

    let text = `🎒 *Inventory ${ctx.pushName}*\n`

    for (const [cat, catItems] of Object.entries(grouped)) {
      text += `\n*[ ${cat.toUpperCase()} ]*\n`
      for (const item of catItems) {
        const emoji = RARITY_EMOJI[item.rarity] ?? '⬜'
        text += `  ${emoji} ${item.name} ×${item.quantity}\n`
      }
    }

    await ctx.reply(text.trimEnd())
  },
}
