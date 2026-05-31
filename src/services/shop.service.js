import { db } from "../database/index.js";
import {
  walletRepo,
  inventoryRepo,
  itemRepo,
  statsRepo,
} from "../database/repositories/index.js";

/**
 * Shop Service
 *
 * Handle buy, sell, dan equip item.
 * Semua operasi multi-table dibungkus transaction.
 *
 * Equip stats formula:
 *   Base ATK = 10, setiap weapon nambah atk sesuai data.atk di item
 *   Base DEF = 5,  setiap armor nambah def sesuai data.def di item
 *   Base HP  = 100 + (level × 10)
 */

const SELL_RATE = 0.6; // Jual balik = 60% harga beli

export class ShopService {
  /**
   * Beli item dari toko.
   * Throws jika: saldo kurang, item tidak ada di toko, atau stok habis.
   */
  buy(jid, itemId, qty = 1) {
    const item = itemRepo.findById(itemId);
    if (!item) throw new Error(`Item \`${itemId}\` tidak ditemukan.`);
    if (item.price <= 0) throw new Error(`Item ini tidak dijual di toko.`);

    const total = item.price * qty;
    const wallet = walletRepo.find(jid);
    if (!wallet || wallet.cash < total)
      throw new Error(
        `Saldo cash tidak cukup. Butuh 🪙${total.toLocaleString()}.`,
      );

    db.transaction(() => {
      walletRepo.addCash(jid, -total);
      inventoryRepo.add(jid, itemId, qty);
    })();

    return { item, qty, total };
  }

  /**
   * Jual item dari inventory.
   * Throws jika item tidak dimiliki atau tidak bisa dijual.
   */
  sell(jid, itemId, qty = 1) {
    const item = itemRepo.findById(itemId);
    if (!item) throw new Error(`Item \`${itemId}\` tidak ditemukan.`);
    if (!item.sellable) throw new Error(`Item ini tidak bisa dijual.`);

    const owned = inventoryRepo.getItem(jid, itemId);
    if (!owned || owned.quantity < qty)
      throw new Error(
        `Kamu tidak punya cukup *${item.name}* (punya: ${owned?.quantity ?? 0}).`,
      );

    const earned = Math.floor(item.price * SELL_RATE) * qty;

    db.transaction(() => {
      inventoryRepo.remove(jid, itemId, qty);
      walletRepo.addCash(jid, earned);
    })();

    return { item, qty, earned };
  }

  /**
   * Equip weapon atau armor.
   * Recalculate stats setelah equip.
   */
  equip(jid, itemId, userLevel = 1) {
    const item = itemRepo.findById(itemId);
    if (!item) throw new Error(`Item tidak ditemukan.`);
    if (!["weapon", "armor"].includes(item.category))
      throw new Error(`Hanya weapon atau armor yang bisa diequip.`);

    if (!inventoryRepo.hasItem(jid, itemId))
      throw new Error(`Kamu tidak punya *${item.name}*.`);

    const stats = statsRepo.ensure(jid);
    const itemData = JSON.parse(item.data ?? "{}");

    const weaponId = item.category === "weapon" ? itemId : stats.weapon_id;
    const armorId = item.category === "armor" ? itemId : stats.armor_id;

    // Recalculate stats dari item yang diequip
    const weaponData = weaponId
      ? JSON.parse(itemRepo.findById(weaponId)?.data ?? "{}")
      : {};
    const armorData = armorId
      ? JSON.parse(itemRepo.findById(armorId)?.data ?? "{}")
      : {};

    const atk = 10 + (weaponData.atk ?? 0);
    const def = 5 + (armorData.def ?? 0);
    const maxHp = 100 + userLevel * 10 + (armorData.hp ?? 0);

    statsRepo.updateEquipment(jid, { weaponId, armorId, atk, def, maxHp });

    return { item, atk, def, maxHp };
  }

  /**
   * Unequip weapon atau armor, kembali ke base stats.
   */
  unequip(jid, slot, userLevel = 1) {
    if (!["weapon", "armor"].includes(slot))
      throw new Error(`Slot harus 'weapon' atau 'armor'.`);

    const stats = statsRepo.ensure(jid);
    const weaponId = slot === "weapon" ? null : stats.weapon_id;
    const armorId = slot === "armor" ? null : stats.armor_id;

    const weaponData = weaponId
      ? JSON.parse(itemRepo.findById(weaponId)?.data ?? "{}")
      : {};
    const armorData = armorId
      ? JSON.parse(itemRepo.findById(armorId)?.data ?? "{}")
      : {};

    const atk = 10 + (weaponData.atk ?? 0);
    const def = 5 + (armorData.def ?? 0);
    const maxHp = 100 + userLevel * 10 + (armorData.hp ?? 0);

    statsRepo.updateEquipment(jid, { weaponId, armorId, atk, def, maxHp });
    return { slot, atk, def, maxHp };
  }

  /** List semua item di toko, grouped by category */
  getShopItems() {
    const items = itemRepo.shopItems();
    return items.reduce((acc, item) => {
      const cat = item.category;
      if (!acc[cat]) acc[cat] = [];
      acc[cat].push(item);
      return acc;
    }, {});
  }
}

export const shopService = new ShopService();
