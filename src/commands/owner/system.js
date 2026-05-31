import { logger } from '../../utils/logger.js'
import { sleep }  from '../../utils/format.js'

// In-memory maintenance flag — reset kalau restart
let maintenanceMode = false

export function isMaintenanceMode() { return maintenanceMode }

export const maintenanceCommand = {
  name:        'maintenance',
  aliases:     ['maint', 'maintenance'],
  category:    'owner',
  description: 'Toggle mode maintenance',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const val = ctx.args[0]?.toLowerCase()

    if (!val || !['on','off'].includes(val))
      return ctx.reply('Usage: `!maintenance on/off`')

    maintenanceMode = val === 'on'
    await ctx.reply(maintenanceMode
      ? '🔧 *Mode Maintenance ON*\n_Bot hanya merespon owner._'
      : '✅ *Mode Maintenance OFF*\n_Bot kembali normal._'
    )
  },
}

export const restartCommand = {
  name:        'restart',
  aliases:     ['reboot'],
  category:    'owner',
  description: 'Restart bot (pakai PM2 auto-restart)',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    await ctx.reply('♻️ *Bot akan restart dalam 3 detik...*')
    logger.info('Manual restart triggered by owner')
    await sleep(3000)
    process.exit(0)   // PM2 / Docker akan auto-restart
  },
}

export const setprefixCommand = {
  name:        'setprefix',
  aliases:     ['prefix'],
  category:    'owner',
  description: 'Ganti prefix bot sementara (reset setelah restart)',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const newPrefix = ctx.args[0]
    if (!newPrefix || newPrefix.length > 3)
      return ctx.reply('Usage: `!setprefix <karakter>` (max 3 karakter)')

    // Dynamic prefix — update di config runtime
    // Untuk permanent: edit .env PREFIX=... lalu !restart
    const { default: config } = await import('../../config/index.js')
    config.prefix = newPrefix
    await ctx.reply(`✅ Prefix diubah ke \`${newPrefix}\`\n_Permanent: edit .env PREFIX=${newPrefix} + !restart_`)
  },
}
