import { db }          from '../../database/index.js'
import { lazyPrepare } from '../../database/lazy.js'

// Warn table — inline schema (dibuat di schema.js nanti, ini lazy create)
db.exec(`
  CREATE TABLE IF NOT EXISTS warns (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    jid       TEXT NOT NULL,
    group_jid TEXT NOT NULL,
    reason    TEXT NOT NULL DEFAULT '',
    by        TEXT NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
  );
  CREATE INDEX IF NOT EXISTS idx_warns_jid ON warns(jid, group_jid);
`)

const _addWarn    = lazyPrepare(`INSERT INTO warns (jid, group_jid, reason, by) VALUES (@jid, @groupJid, @reason, @by)`)
const _countWarns = lazyPrepare(`SELECT COUNT(*) as c FROM warns WHERE jid = @jid AND group_jid = @groupJid`)
const _getWarns   = lazyPrepare(`SELECT * FROM warns WHERE jid = @jid AND group_jid = @groupJid ORDER BY created_at DESC`)
const _resetWarns = lazyPrepare(`DELETE FROM warns WHERE jid = @jid AND group_jid = @groupJid`)

const MAX_WARN = 3   // Auto-kick di warn ke-3

export const warnCommand = {
  name:        'warn',
  aliases:     ['peringatan'],
  category:    'group',
  description: 'Beri peringatan ke member',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const target = ctx.mentions[0]
    if (!target) return ctx.reply('Usage: `!warn @tag <alasan>`')
    if (target === ctx.sender) return ctx.reply('❌ Tidak bisa warn diri sendiri.')

    const reason = ctx.rawArgs.replace(/@\d+/g, '').trim() || 'Tidak ada alasan'

    _addWarn().run({ jid: target, groupJid: ctx.jid, reason, by: ctx.sender })
    const { c: count } = _countWarns().get({ jid: target, groupJid: ctx.jid })

    let text = [
      `⚠️ *PERINGATAN ${count}/${MAX_WARN}*`,
      `👤 @${target.split('@')[0]}`,
      `📝 Alasan: ${reason}`,
    ].join('\n')

    if (count >= MAX_WARN) {
      text += `\n\n🚨 *Auto-kick! Sudah ${MAX_WARN}× peringatan.*`
      try {
        await ctx.sock.groupParticipantsUpdate(ctx.jid, [target], 'remove')
        _resetWarns().run({ jid: target, groupJid: ctx.jid })
      } catch (err) {
        text += `\n❌ Gagal kick: ${err.message}`
      }
    }

    await ctx.reply(text, { mentions: [target] })
  },
}

export const warningsCommand = {
  name:        'warnings',
  aliases:     ['warns', 'cekwarn'],
  category:    'group',
  description: 'Cek warning member',
  cooldown:    5_000,
  groupOnly:   true,

  async execute(ctx) {
    const target = ctx.mentions[0] ?? ctx.sender
    const warns  = _getWarns().all({ jid: target, groupJid: ctx.jid })

    if (!warns.length) return ctx.reply(`✅ @${target.split('@')[0]} tidak punya warning.`, { mentions: [target] })

    let text = `⚠️ *Warning @${target.split('@')[0]}* (${warns.length}/${MAX_WARN})\n\n`
    warns.forEach((w, i) => {
      const date = new Date(w.created_at * 1000).toLocaleDateString('id-ID')
      text += `${i + 1}. ${w.reason} _(${date})_\n`
    })

    await ctx.reply(text, { mentions: [target] })
  },
}

export const resetwarnCommand = {
  name:        'resetwarn',
  aliases:     ['hapuswarn', 'clearwarn'],
  category:    'group',
  description: 'Reset warning member',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const target = ctx.mentions[0]
    if (!target) return ctx.reply('Usage: `!resetwarn @tag`')

    _resetWarns().run({ jid: target, groupJid: ctx.jid })
    await ctx.reply(`✅ Warning @${target.split('@')[0]} di-reset.`, { mentions: [target] })
  },
}
