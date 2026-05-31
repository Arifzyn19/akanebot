import { formatDuration } from "../../utils/format.js";
import config from "../../config/index.js";
import { registry } from "../../core/registry.js";

const startTime = Date.now();

export default {
  name: "info",
  aliases: ["about", "botinfo"],
  category: "general",
  description: "Informasi tentang bot",
  cooldown: 10_000,

  async execute(ctx) {
    const uptime = formatDuration(Date.now() - startTime);
    const mem = process.memoryUsage();
    const memMB = (mem.heapUsed / 1024 / 1024).toFixed(1);

    const text = [
      `*🤖 ${config.botName}*`,
      ``,
      `⏱ Uptime: *${uptime}*`,
      `💾 Memory: *${memMB} MB*`,
      `📦 Commands: *${registry.count()}*`,
      `🟢 Status: *Online*`,
    ].join("\n");

    await ctx.reply(text);
  },
};
