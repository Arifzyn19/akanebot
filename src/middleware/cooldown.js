import { cooldownRepo } from "../database/repositories/index.js";
import { formatDuration } from "../utils/format.js";
import { COMMAND_COOLDOWN_DEFAULT_MS } from "../config/constants.js";

/**
 * Cooldown Middleware (DB-backed)
 *
 * Swap dari NodeCache ke CooldownRepository.
 * Sekarang cooldown survive restart bot.
 */
export async function cooldown(ctx, command) {
  const ms = command.cooldown ?? COMMAND_COOLDOWN_DEFAULT_MS;
  if (ms <= 0) return true;

  const remaining = cooldownRepo.check(ctx.sender, command.name);
  if (remaining > 0) {
    await ctx.reply(
      `⏳ Tunggu *${formatDuration(remaining)}* sebelum pakai \`${command.name}\` lagi.`,
    );
    return false;
  }

  cooldownRepo.set(ctx.sender, command.name, ms);
  return true;
}
