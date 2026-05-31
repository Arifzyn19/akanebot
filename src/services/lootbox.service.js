import { db } from "../database/index.js";
import {
  walletRepo,
  inventoryRepo,
  itemRepo,
} from "../database/repositories/index.js";

/**
 * Lootbox Service
 *
 * Gacha system — open lootbox_std untuk dapat item random.
 *
 * Rarity weights (makin langka, makin kecil peluangnya):
 *   common    60%
 *   uncommon  25%
 *   rare      10%
 *   epic       4%
 *   legendary  1%
 */

const RARITY_WEIGHTS = [
  { rarity: "legendary", weight: 1 },
  { rarity: "epic", weight: 4 },
  { rarity: "rare", weight: 10 },
  { rarity: "uncommon", weight: 25 },
  { rarity: "common", weight: 60 },
];

const TOTAL_WEIGHT = RARITY_WEIGHTS.reduce((s, r) => s + r.weight, 0);

export class LootboxService {
  /**
   * Open satu lootbox dari inventory user.
   * Throws jika tidak punya lootbox.
   * @returns {{ item, rarity, isNew }}
   */
  open(jid, lootboxId = "lootbox_std") {
    if (!inventoryRepo.hasItem(jid, lootboxId))
      throw new Error(`Kamu tidak punya *Lootbox*. Beli dulu di toko!`);

    // Roll rarity
    const rarity = this._rollRarity();

    // Ambil semua item dari rarity itu yang bisa masuk lootbox
    const pool = itemRepo
      .findAll()
      .filter((i) => i.rarity === rarity && i.category !== "special");

    if (!pool.length) return this.open(jid, lootboxId); // Re-roll jika pool kosong

    const item = pool[Math.floor(Math.random() * pool.length)];
    const hadBefore = inventoryRepo.hasItem(jid, item.id);

    db.transaction(() => {
      inventoryRepo.remove(jid, lootboxId, 1);
      inventoryRepo.add(jid, item.id, 1);
    })();

    return { item, rarity, isNew: !hadBefore };
  }

  _rollRarity() {
    let roll = Math.random() * TOTAL_WEIGHT;
    for (const { rarity, weight } of RARITY_WEIGHTS) {
      roll -= weight;
      if (roll <= 0) return rarity;
    }
    return "common";
  }
}

export const lootboxService = new LootboxService();
