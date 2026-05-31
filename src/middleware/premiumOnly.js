import { userRepo } from "../database/repositories/index.js";

/**
 * Premium Middleware
 *
 * Cek apakah user premium — dan kalau expired, auto-cleanup.
 * Owner bypass otomatis.
 */
export async function premiumOnly(ctx, command) {
  if (!command.premiumOnly) return true;
  if (ctx.isOwner()) return true;

  userRepo.checkPremiumExpiry(ctx.sender);
  const user = userRepo.findById(ctx.sender);

  if (user?.premium) return true;

  await ctx.reply(
    ["👑 Command ini khusus member *Premium*.", "_Beli premium di !shop_"].join(
      "\n",
    ),
  );
  return false;
}
