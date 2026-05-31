export async function groupOnly(ctx, command) {
  if (!command.groupOnly) return true;
  if (ctx.isGroup) return true;
  await ctx.reply("👥 Command ini hanya bisa dipakai di grup.");
  return false;
}
