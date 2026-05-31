import { registry } from "../../core/registry.js";
import config from "../../config/index.js";

export default {
  name: "help",
  aliases: ["h", "menu"],
  category: "general",
  description: "Lihat semua command yang tersedia",
  cooldown: 5_000,

  async execute(ctx) {
    const categories = registry.getCategories();

    let text = `*🤖 ${config.botName}* — Command List\n`;
    text += `Prefix: \`${config.prefix}\`\n`;
    text += `Total: *${registry.count()} commands*\n\n`;

    for (const cat of categories) {
      const cmds = registry.getByCategory(cat);
      if (!cmds.length) continue;

      text += `*[ ${cat.toUpperCase()} ]*\n`;
      for (const cmd of cmds) {
        const aliases = cmd.aliases?.length
          ? ` _(${cmd.aliases.join(", ")})_`
          : "";
        text += `  ┃ \`${config.prefix}${cmd.name}\`${aliases}\n`;
        text += `  ┗ ${cmd.description ?? "No description"}\n`;
      }
      text += "\n";
    }

    await ctx.reply(text.trimEnd());
  },
};
