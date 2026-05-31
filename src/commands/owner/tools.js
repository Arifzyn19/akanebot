import { itemRepo, questRepo } from '../../database/repositories/index.js'

export const additemCommand = {
  name:        'additem',
  aliases:     ['itemadd', 'newitem'],
  category:    'owner',
  description: 'Tambah item baru ke master items',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    // Format: !additem <id> <name> <category> <price> <rarity>
    // Contoh: !additem sword_legendary "Legendary Sword" weapon 100000 legendary
    const args = ctx.rawArgs.match(/(".*?"|\S+)/g)?.map(a => a.replace(/"/g, '')) ?? []

    if (args.length < 5) {
      return ctx.reply([
        '📦 *Add Item*',
        '',
        'Format: `!additem <id> "<name>" <category> <price> <rarity>`',
        '',
        'Category: consumable | weapon | armor | special | misc',
        'Rarity  : common | uncommon | rare | epic | legendary',
        '',
        'Contoh:',
        '`!additem sword_fire "Fire Sword" weapon 50000 epic`',
      ].join('\n'))
    }

    const [id, name, category, priceStr, rarity] = args
    const price = parseInt(priceStr)

    if (!id || !name || !category || isNaN(price) || !rarity) {
      return ctx.reply('❌ Format salah. Semua field wajib diisi.')
    }

    const VALID_CAT    = ['consumable', 'weapon', 'armor', 'special', 'misc']
    const VALID_RARITY = ['common', 'uncommon', 'rare', 'epic', 'legendary']

    if (!VALID_CAT.includes(category))    return ctx.reply(`❌ Category tidak valid. Pilih: ${VALID_CAT.join(', ')}`)
    if (!VALID_RARITY.includes(rarity))   return ctx.reply(`❌ Rarity tidak valid. Pilih: ${VALID_RARITY.join(', ')}`)

    const desc = args[5] ?? ''

    itemRepo.upsert({
      id, name, description: desc, category, price, rarity,
      sellable:  true,
      stackable: category === 'consumable' || category === 'special',
      data:      {},
    })

    await ctx.reply([
      `✅ *Item berhasil ditambahkan!*`,
      ``,
      `🆔 ID      : \`${id}\``,
      `📦 Nama    : ${name}`,
      `📂 Category: ${category}`,
      `🪙 Harga   : ${price.toLocaleString()}`,
      `⭐ Rarity  : ${rarity}`,
    ].join('\n'))
  },
}

export const addquestCommand = {
  name:        'addquest',
  aliases:     ['questadd', 'newquest'],
  category:    'owner',
  description: 'Tambah quest baru',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    // Format: !addquest <id> <type> <goal> <rewardCash> <rewardExp> "<name>"
    const args = ctx.rawArgs.match(/(".*?"|\S+)/g)?.map(a => a.replace(/"/g, '')) ?? []

    if (args.length < 6) {
      return ctx.reply([
        '📋 *Add Quest*',
        '',
        'Format: `!addquest <id> <type> <goal> <cash> <exp> "<name>"`',
        '',
        'Type: daily | weekly | story',
        '',
        'Contoh:',
        '`!addquest daily_fish daily 5 2000 30 "Mancing 5x"`',
      ].join('\n'))
    }

    const [id, type, goalStr, cashStr, expStr, ...nameParts] = args
    const goal = parseInt(goalStr)
    const rewardCash = parseInt(cashStr)
    const rewardExp  = parseInt(expStr)
    const name = nameParts.join(' ')

    if (!['daily', 'weekly', 'story'].includes(type))
      return ctx.reply('❌ Type harus: daily | weekly | story')

    questRepo.upsertQuest({ id, name, type, goal, rewardCash, rewardExp })

    await ctx.reply([
      `✅ *Quest berhasil ditambahkan!*`,
      ``,
      `🆔 ID    : \`${id}\``,
      `📋 Nama  : ${name}`,
      `🔄 Type  : ${type}`,
      `🎯 Goal  : ${goal}`,
      `🎁 Reward: 🪙${rewardCash} · ⭐${rewardExp}`,
    ].join('\n'))
  },
}

export const listcmdCommand = {
  name:        'listcmd',
  aliases:     ['allcmd', 'cmdlist'],
  category:    'owner',
  description: 'List semua command dari perspective owner',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const { registry } = await import('../../core/registry.js')
    const categories   = registry.getCategories()

    let text = `📋 *All Commands (${registry.count()} total)*\n`

    for (const cat of categories) {
      const cmds = registry.getByCategory(cat)
      text += `\n*[ ${cat.toUpperCase()} ]*\n`
      for (const cmd of cmds) {
        const flags = [
          cmd.ownerOnly   ? '👑' : '',
          cmd.adminOnly   ? '🛡️' : '',
          cmd.premiumOnly ? '💎' : '',
          cmd.groupOnly   ? '👥' : '',
          cmd.privateOnly ? '🔒' : '',
        ].filter(Boolean).join('')

        const aliases = cmd.aliases?.length ? ` _(${cmd.aliases.join(', ')})_` : ''
        text += `  \`${cmd.name}\`${aliases} ${flags}\n`
      }
    }

    await ctx.reply(text.trimEnd())
  },
}
