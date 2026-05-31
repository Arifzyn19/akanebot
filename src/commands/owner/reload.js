import { resolve } from 'path'
import { existsSync } from 'fs'
import { reloadCommand } from '../../core/loader.js'
import config from '../../config/index.js'

export default {
  name:        'reload',
  aliases:     ['rl'],
  category:    'owner',
  description: 'Hot-reload sebuah command',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const name = ctx.args[0]
    if (!name) return ctx.reply('Usage: `!reload <commandName>`')

    // Try to find the file by scanning commands dir
    const candidates = [
      resolve(`src/commands/general/${name}.js`),
      resolve(`src/commands/owner/${name}.js`),
      resolve(`src/commands/${name}.js`),
    ]

    const file = candidates.find(existsSync)
    if (!file) return ctx.reply(`❌ File tidak ditemukan untuk command \`${name}\``)

    const ok = await reloadCommand(file)
    await ctx.reply(ok ? `✅ Command \`${name}\` berhasil di-reload!` : `❌ Reload gagal. Cek log.`)
  },
}
