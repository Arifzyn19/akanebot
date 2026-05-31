import { userRepo, walletRepo, inventoryRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'

const MINE_RESULTS = [
  { name: 'Batu',        emoji: '🪨', cash: 0,    item: null,           weight: 40 },
  { name: 'Bijih Besi', emoji: '⬛', cash: 200,  item: null,           weight: 25 },
  { name: 'Bijih Emas', emoji: '🟡', cash: 600,  item: null,           weight: 15 },
  { name: 'Batu Mulia', emoji: '💎', cash: 1500, item: null,           weight: 8  },
  { name: 'Potion HP',  emoji: '🧪', cash: 0,    item: 'potion_hp_sm', weight: 8  },
  { name: 'Lootbox!',   emoji: '📦', cash: 0,    item: 'lootbox_std',  weight: 4  },
]

const TOTAL_W = MINE_RESULTS.reduce((s, r) => s + r.weight, 0)

function roll() {
  let rng = Math.random() * TOTAL_W
  for (const r of MINE_RESULTS) {
    rng -= r.weight
    if (rng <= 0) return r
  }
  return MINE_RESULTS[0]
}

const MESSAGES = [
  'Kamu menggali keras dan menemukan',
  'Setelah berkeringat, kamu berhasil dapat',
  'Di kedalaman tambang kamu menemukan',
  'Hari yang beruntung! Kamu nemu',
]

export default {
  name:        'mine',
  aliases:     ['tambang', 'gali'],
  category:    'rpg',
  description: 'Gali tambang untuk dapat resource — cooldown 2 jam',
  cooldown:    2 * 60 * 60 * 1000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    walletRepo.ensureWallet(ctx.sender)

    const found = roll()
    const msg   = MESSAGES[Math.floor(Math.random() * MESSAGES.length)]
    const details = []

    if (found.cash > 0) {
      walletRepo.reward(ctx.sender, found.cash, 'mine')
      details.push(`🪙+${formatNumber(found.cash)}`)
    }

    if (found.item) {
      const added = inventoryRepo.add(ctx.sender, found.item, 1)
      if (added) {
        details.push(`📦 ${found.item}`)
      } else {
        walletRepo.reward(ctx.sender, 200, 'mine_item_fallback')
        details.push(`🪙+200 (item fallback)`)
      }
    }

    const { leveledUp, newLevel } = userRepo.addExp(ctx.sender, 10)

    let text = [
      `⛏️ *Tambang*`,
      ``,
      `${msg} ${found.emoji} *${found.name}*`,
      details.length ? details.join(' · ') : `_tidak ada nilainya_`,
      `⭐ +10 EXP`,
    ].join('\n')

    if (leveledUp) text += `\n\n🎉 *LEVEL UP! Level ${newLevel}!*`

    await ctx.reply(text)
  },
}
