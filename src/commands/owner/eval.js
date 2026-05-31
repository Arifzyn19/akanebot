import { inspect } from 'util'

/**
 * Command: eval
 *
 * Execute arbitrary JavaScript in the bot's runtime.
 * Owner-only, no cooldown.
 *
 * ⚠️  This is a powerful debugging tool. Never expose to non-owners.
 */
export default {
  name:        'eval',
  aliases:     ['ev', '>'],
  category:    'owner',
  description: 'Evaluasi kode JavaScript',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const code = ctx.rawArgs
    if (!code) return ctx.reply('Usage: `!eval <code>`')

    let output
    let isError = false

    try { 
      // eslint-disable-next-line no-eval
      let result = eval(code)
      if (result instanceof Promise) result = await result
      output = inspect(result, { depth: 3, colors: false, maxArrayLength: 20 })
    } catch (err) {
      output = err.message
      isError = true
    }

    const icon   = isError ? '❌' : '✅'
    const label  = isError ? 'Error' : 'Output'
    const text   = `${icon} *${label}:*\n\`\`\`\n${output.slice(0, 3500)}\n\`\`\``

    await ctx.reply(output)
  },
}
