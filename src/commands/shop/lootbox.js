import { lootboxService }   from '../../services/lootbox.service.js'
import { userRepo }         from '../../database/repositories/index.js'

const RARITY_LABEL = {
  common:    '⬜ Common',
  uncommon:  '🟩 Uncommon',
  rare:      '🟦 Rare',
  epic:      '🟪 Epic',
  legendary: '🟨 LEGENDARY',
}

export default {
  name:        'lootbox',
  aliases:     ['loot', 'gacha', 'open'],
  category:    'shop',
  description: 'Buka lootbox untuk dapat item random',
  cooldown:    5_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    try {
      await ctx.react('🎰')
      const { item, rarity, isNew } = lootboxService.open(ctx.sender)

      const text = [
        `🎁 *LOOTBOX DIBUKA!*`,
        ``,
        `${RARITY_LABEL[rarity] ?? rarity}`,
        `📦 *${item.name}*`,
        `_${item.description}_`,
        isNew ? `\n✨ *ITEM BARU!*` : '',
      ].join('\n')

      await ctx.reply(text.trimEnd())
    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
