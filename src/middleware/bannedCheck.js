import { userRepo } from '../database/repositories/index.js'

/**
 * Banned User Middleware
 *
 * Cek apakah sender di-ban dari menggunakan bot.
 * Owner bypass otomatis.
 * Silent block — tidak reply apapun ke user yang dibanned.
 */
export async function bannedCheck(ctx, _command) {
  if (ctx.isOwner()) return true
  if (userRepo.isBanned(ctx.sender)) return false   // Silent drop
  return true
}
