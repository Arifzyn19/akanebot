import { userRepo, walletRepo, inventoryRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'
import { sleep }        from '../../utils/format.js'

const FISH_RESULTS = [
  { name: 'Sampah',       emoji: '🗑️', cash: 0,    item: null,           weight: 25 },
  { name: 'Ikan Kecil',  emoji: '🐟', cash: 150,  item: null,           weight: 30 },
  { name: 'Ikan Mas',    emoji: '🐠', cash: 400,  item: null,           weight: 20 },
  { name: 'Ikan Salmon', emoji: '🐡', cash: 800,  item: null,           weight: 12 },
  { name: 'Gurita',      emoji: '🐙', cash: 1500, item: null,           weight: 7  },
  { name: 'Ikan Buntal', emoji: '🐡', cash: 0,    item: 'potion_hp_sm', weight: 4  },
  { name: 'Peti Harta!', emoji: '🪤', cash: 3000, item: 'lootbox_std',  weight: 2  },
]

const TOTAL_W = FISH_RESULTS.reduce((s, r) => s + r.weight, 0)

function roll() {
  let rng = Math.random() * TOTAL_W
  for (const r of FISH_RESULTS) {
    rng -= r.weight
    if (rng <= 0) return r
  }
  return FISH_RESULTS[0]
}

const WAIT_MSGS = [
  '🎣 Kamu melempar kail...',
  '🎣 Menunggu ikan menggigit...',
  '🎣 Kail sudah di air, sabar ya...',
]

export default {
  name:        'fish',
  aliases:     ['mancing', 'pancing'],
  category:    'rpg',
  description: 'Pergi memancing — cooldown 1.5 jam',
  cooldown:    90 * 60 * 1000,

  async execute(ctx) {
    // Ensure user + wallet ada dulu sebelum operasi apapun
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    walletRepo.ensureWallet(ctx.sender)

    await ctx.reply(WAIT_MSGS[Math.floor(Math.random() * WAIT_MSGS.length)])
    await sleep(1500)

    const found   = roll()
    const details = []

    // Cash reward — tidak bergantung pada items table
    if (found.cash > 0) {
      walletRepo.reward(ctx.sender, found.cash, 'fish')
      details.push(`🪙+${formatNumber(found.cash)}`)
    }

    // Item drop — add() sekarang return false kalau item tidak ada di DB
    // (tidak crash, hanya skip dengan warning di log)
    if (found.item) {
      const added = inventoryRepo.add(ctx.sender, found.item, 1)
      if (added) {
        details.push(`📦 ${found.item}`)
      } else {
        // Item tidak ada di master table — berikan cash kompensasi
        walletRepo.reward(ctx.sender, 200, 'fish_item_fallback')
        details.push(`🪙+200 (item fallback)`)
      }
    }

    const { leveledUp, newLevel } = userRepo.addExp(ctx.sender, 8)

    let text = [
      `🎣 *Hasil Mancing*`,
      ``,
      `Kamu dapat: ${found.emoji} *${found.name}*`,
      details.length ? details.join(' · ') : `_tidak ada nilainya_`,
      `⭐ +8 EXP`,
    ].join('\n')

    if (leveledUp) text += `\n\n🎉 *LEVEL UP! Level ${newLevel}!*`

    await ctx.reply(text)
  },
}
