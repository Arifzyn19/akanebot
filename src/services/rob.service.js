import { db } from "../database/index.js";
import {
  userRepo,
  walletRepo,
  statsRepo,
  questRepo,
} from "../database/repositories/index.js";

/**
 * Rob Service
 *
 * Mekanisme merampok cash user lain.
 *
 * Rules:
 *  - ATK perampok vs DEF target menentukan success chance
 *  - Min 30% chance, max 70% — tidak ada yang terlalu OP
 *  - Berhasil: dapat 10–30% dari cash target (bukan bank)
 *  - Gagal: bayar denda = 20% dari cash sendiri
 *  - Target dengan 0 cash tidak bisa dirampok
 *  - Cooldown ditangani di command level (24 jam)
 */

const MIN_CHANCE = 0.3;
const MAX_CHANCE = 0.7;
const ROB_MIN_PCT = 0.1; // min 10% cash target
const ROB_MAX_PCT = 0.3; // max 30% cash target
const PENALTY_PCT = 0.2; // denda 20% cash perampok jika gagal
const MIN_CASH = 500; // target minimal punya cash segini

export class RobService {
  /**
   * @param {string} robberJid
   * @param {string} targetJid
   * @returns {RobResult}
   */
  attempt(robberJid, targetJid) {
    userRepo.ensure(robberJid);
    userRepo.ensure(targetJid);

    const robberStats = statsRepo.ensure(robberJid);
    const targetStats = statsRepo.ensure(targetJid);
    const targetWallet = walletRepo.find(targetJid);

    if (!targetWallet || targetWallet.cash < MIN_CASH)
      throw new Error(
        `Target tidak punya cukup cash untuk dirampok (min: 🪙${MIN_CASH}).`,
      );

    // Success chance berdasarkan ATK vs DEF
    const atkAdv = robberStats.atk - targetStats.def;
    const chance = Math.min(
      MAX_CHANCE,
      Math.max(MIN_CHANCE, 0.5 + atkAdv / 100),
    );
    const success = Math.random() < chance;

    let stolen = 0,
      penalty = 0;

    db.transaction(() => {
      if (success) {
        const pct = ROB_MIN_PCT + Math.random() * (ROB_MAX_PCT - ROB_MIN_PCT);
        stolen = Math.max(1, Math.floor(targetWallet.cash * pct));
        walletRepo.addCash(targetJid, -stolen);
        walletRepo.addCash(robberJid, stolen);
        // Quest progress
        questRepo.addProgress(robberJid, "daily_rob", 1);
      } else {
        const robberWallet = walletRepo.find(robberJid);
        penalty = Math.floor((robberWallet?.cash ?? 0) * PENALTY_PCT);
        if (penalty > 0) walletRepo.addCash(robberJid, -penalty);
      }
    })();

    return { success, stolen, penalty, chance: Math.round(chance * 100) };
  }
}

export const robService = new RobService();
