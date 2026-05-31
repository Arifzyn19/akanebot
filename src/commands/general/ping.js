/**
 * Command: ping
 *
 * Shows bot latency. Simple example of a well-structured command.
 * Notice how the execute function only uses ctx — no Baileys internals.
 */
export default {
  name: "ping",
  aliases: ["p", "latency"],
  category: "general",
  description: "Cek response time bot",
  cooldown: 5_000, // 5 seconds
  ownerOnly: false,
  groupOnly: false,
  privateOnly: false,
  adminOnly: false,

  async execute(ctx) {
    const start = Date.now();
    await ctx.reply("🏓 Pong!");
    const latency = Date.now() - start;
    await ctx.reply(`🏓 *Pong!* \`${latency}ms\``);
  },
};
