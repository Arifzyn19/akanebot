import { groupRepo } from '../../database/repositories/index.js'

export default {
  name:        'welcome',
  aliases:     ['selamat', 'wlcm'],
  category:    'group',
  description: 'Atur pesan welcome/leave grup',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const sub = ctx.args[0]?.toLowerCase()
    groupRepo.ensure(ctx.jid)

    if (!sub) {
      const g = groupRepo.find(ctx.jid)
      return ctx.reply([
        `👋 *Welcome Message*`,
        `Status: ${g?.welcome ? '✅ Aktif' : '❌ Nonaktif'}`,
        ``,
        `Pesan: _${g?.welcome_msg || '(default)'}_ `,
        ``,
        `*Variabel:*`,
        `  {name}  → mention member`,
        `  {group} → nama grup`,
        `  {count} → jumlah member`,
        ``,
        `Usage:`,
        `  \`!welcome on/off\``,
        `  \`!welcome set <pesan>\``,
        `  \`!welcome test\``,
      ].join('\n'))
    }

    if (sub === 'on' || sub === 'off') {
      groupRepo.update(ctx.jid, { welcome: sub === 'on' ? 1 : 0 })
      return ctx.reply(`✅ Welcome message *${sub.toUpperCase()}*`)
    }

    if (sub === 'set') {
      const msg = ctx.rawArgs.slice(4).trim()
      if (!msg) return ctx.reply('Usage: `!welcome set <pesan kustom>`')
      groupRepo.update(ctx.jid, { welcome_msg: msg, welcome: 1 })
      return ctx.reply([
        `✅ *Welcome message disimpan!*`,
        ``,
        msg.replace(/{name}/gi, '@user').replace(/{group}/gi, 'Nama Grup').replace(/{count}/gi, '100'),
      ].join('\n'))
    }

    if (sub === 'test') {
      const g    = groupRepo.find(ctx.jid)
      const meta = await ctx.sock.groupMetadata(ctx.jid).catch(() => null)
      const msg  = g?.welcome_msg
        ? g.welcome_msg
            .replace(/{name}/gi,  `@${ctx.sender.split('@')[0]}`)
            .replace(/{group}/gi, meta?.subject ?? 'Grup')
            .replace(/{count}/gi, (meta?.participants?.length ?? 0).toString())
        : `👋 Selamat datang @${ctx.sender.split('@')[0]}!`

      return ctx.reply(`*[TEST WELCOME]*\n\n${msg}`, { mentions: [ctx.sender] })
    }

    await ctx.reply('Usage: `!welcome on/off/set/test`')
  },
}
