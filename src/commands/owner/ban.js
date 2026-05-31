import { userRepo }    from '../../database/repositories/index.js'
import { phoneToJid }  from '../../utils/jid.js'

export default {
  name:        'ban',
  aliases:     ['unban', 'listban'],
  category:    'owner',
  description: 'Ban/unban user dari pakai bot',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const sub       = ctx.msg.text?.split(' ')[0].replace(ctx.sock._config?.auth ? '' : /^!/, '') ?? ctx.msg.text
    const isUnban   = ctx.msg.text?.startsWith('!unban') || ctx.msg.text?.startsWith('!unban')
    const isListban = ctx.msg.text?.includes('listban')

    // !listban
    if (isListban || ctx.args[0] === 'list') {
      const { default: Database } = await import('better-sqlite3')
      const { db } = await import('../../database/index.js')
      const banned = db.prepare(`SELECT jid, push_name FROM users WHERE banned = 1`).all()
      if (!banned.length) return ctx.reply('✅ Tidak ada user yang dibanned.')
      const list = banned.map((u, i) => `${i + 1}. ${u.push_name || u.jid.split('@')[0]}`).join('\n')
      return ctx.reply(`🚫 *Banned Users (${banned.length})*\n\n${list}`)
    }

    const targetJid = ctx.mentions[0] ?? (ctx.args[0] ? phoneToJid(ctx.args[0]) : null)
    if (!targetJid) return ctx.reply('Usage: `!ban @tag` | `!unban @tag` | `!listban`')
    if (targetJid === ctx.sender) return ctx.reply('❌ Tidak bisa ban diri sendiri.')

    const cmdText = ctx.msg.text ?? ''
    if (cmdText.includes('unban')) {
      userRepo.unban(targetJid)
      await ctx.reply(`✅ @${targetJid.split('@')[0]} berhasil di-unban.`, { mentions: [targetJid] })
    } else {
      userRepo.ensure(targetJid)
      userRepo.ban(targetJid)
      await ctx.reply(`🚫 @${targetJid.split('@')[0]} berhasil di-ban dari bot.`, { mentions: [targetJid] })
    }
  },
}
