import { shopService }         from '../../services/shop.service.js'
import { userRepo, statsRepo } from '../../database/repositories/index.js'

export default {
  name:        'equip',
  aliases:     ['pasang', 'wear'],
  category:    'shop',
  description: 'Equip weapon atau armor dari inventory',
  cooldown:    5_000,

  async execute(ctx) {
    const itemId = ctx.args[0]
    if (!itemId) return ctx.reply([
      'Usage: `!equip <item_id>`',
      '_Lihat inventory kamu dengan !inv_',
    ].join('\n'))

    const user = userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    try {
      const { item, atk, def, maxHp } = shopService.equip(ctx.sender, itemId, user.level)

      await ctx.reply([
        `✅ *${item.name}* berhasil diequip!`,
        ``,
        `⚔️  ATK : *${atk}*`,
        `🛡️  DEF : *${def}*`,
        `❤️  Max HP: *${maxHp}*`,
      ].join('\n'))
    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
