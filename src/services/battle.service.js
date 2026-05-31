import { db } from "../database/index.js";
import {
  userRepo,
  walletRepo,
  statsRepo,
  inventoryRepo,
  questRepo,
} from "../database/repositories/index.js";
import { formatNumber } from "../utils/format.js";

/**
 * Battle Service
 *
 * Core battle engine. Semua logika pertarungan ada di sini.
 * Commands hanya panggil BattleService.fight() dan format hasilnya.
 *
 * System:
 *  - Turn-based, simulasi otomatis (1 pesan = 1 hasil)
 *  - Stats: ATK, DEF, SPD menentukan damage & urutan giliran
 *  - Crit: 15% chance, 1.5× damage
 *  - Dodge: SPD selisih / 100, max 30%
 *  - HP heal 20% setelah battle selesai
 *  - Reward: cash + EXP untuk pemenang, EXP sedikit untuk yang kalah
 */

const CRIT_CHANCE = 0.15;
const CRIT_MULT = 1.5;
const MAX_DODGE = 0.3;
const HEAL_AFTER_PCT = 0.2; // 20% max HP dipulihkan setelah battle
const REWARD_CASH = 2_000;
const REWARD_EXP_WIN = 80;
const REWARD_EXP_LOSS = 20;

export class BattleService {
  /**
   * Simulasi battle antara dua JID.
   * Semua DB ops wrapped dalam satu transaction.
   *
   * @returns {BattleResult}
   */
  fight(attackerJid, defenderJid) {
    // Ensure kedua player ada di DB
    userRepo.ensure(attackerJid);
    userRepo.ensure(defenderJid);
    const aStats = statsRepo.ensure(attackerJid);
    const dStats = statsRepo.ensure(defenderJid);

    if (aStats.hp <= 0) throw new Error("HP kamu 0! Heal dulu sebelum battle.");
    if (dStats.hp <= 0) throw new Error("HP lawan sedang 0, tunggu dia heal.");

    // Simulasi beberapa ronde
    const rounds = this._simulate(
      { jid: attackerJid, ...aStats },
      { jid: defenderJid, ...dStats },
    );

    const winner = rounds.at(-1).aHp > 0 ? attackerJid : defenderJid;
    const loser = winner === attackerJid ? defenderJid : attackerJid;

    // Semua DB mutations dalam satu atomic transaction
    db.transaction(() => {
      // Update HP kedua player
      statsRepo.setHp(attackerJid, Math.max(0, rounds.at(-1).aHp));
      statsRepo.setHp(defenderJid, Math.max(0, rounds.at(-1).dHp));

      // Post-battle heal (20% max hp)
      statsRepo.addHp(winner, Math.floor(aStats.max_hp * HEAL_AFTER_PCT));

      // Record W/L
      statsRepo.recordWin(winner);
      statsRepo.recordLoss(loser);

      // Reward pemenang
      walletRepo.reward(winner, REWARD_CASH, "battle win");
      userRepo.addExp(winner, REWARD_EXP_WIN);
      userRepo.addExp(loser, REWARD_EXP_LOSS);

      // Quest progress
      questRepo.addProgress(winner, "daily_win", 1);
      questRepo.addProgress(winner, "weekly_win", 1);
      questRepo.addProgress(winner, "total_battles", 1);
      questRepo.addProgress(loser, "total_battles", 1);
    })();

    return {
      winner,
      loser,
      rounds,
      reward: { cash: REWARD_CASH, exp: REWARD_EXP_WIN },
      attackerFinalHp: Math.max(0, rounds.at(-1).aHp),
      defenderFinalHp: Math.max(0, rounds.at(-1).dHp),
    };
  }

  // ─── Private ────────────────────────────────────────────────────────────────

  _simulate(a, d) {
    const rounds = [];
    let aHp = a.hp,
      dHp = d.hp;

    // SPD lebih tinggi = jalan duluan di tiap ronde
    const [first, second] = a.spd >= d.spd ? [a, d] : [d, a];
    const isFirstA = first.jid === a.jid;

    for (let i = 0; i < 10 && aHp > 0 && dHp > 0; i++) {
      const r = { round: i + 1, aHp, dHp, events: [] };

      // First attacker hits second
      const dmg1 = this._calcDamage(first, second);
      if (dmg1.dodged) {
        r.events.push({ type: "dodge", by: second.jid });
      } else {
        if (isFirstA) dHp = Math.max(0, dHp - dmg1.dmg);
        else aHp = Math.max(0, aHp - dmg1.dmg);
        r.events.push({
          type: dmg1.crit ? "crit" : "hit",
          by: first.jid,
          dmg: dmg1.dmg,
        });
      }

      if (aHp <= 0 || dHp <= 0) {
        r.aHp = aHp;
        r.dHp = dHp;
        rounds.push(r);
        break;
      }

      // Second attacker hits back
      const dmg2 = this._calcDamage(second, first);
      if (dmg2.dodged) {
        r.events.push({ type: "dodge", by: first.jid });
      } else {
        if (isFirstA) aHp = Math.max(0, aHp - dmg2.dmg);
        else dHp = Math.max(0, dHp - dmg2.dmg);
        r.events.push({
          type: dmg2.crit ? "crit" : "hit",
          by: second.jid,
          dmg: dmg2.dmg,
        });
      }

      r.aHp = aHp;
      r.dHp = dHp;
      rounds.push(r);
    }

    return rounds;
  }

  _calcDamage(attacker, defender) {
    // Dodge chance — makin tinggi SPD selisih, makin susah kena
    const spdDiff = Math.max(0, defender.spd - attacker.spd);
    const dodgeChance = Math.min(MAX_DODGE, spdDiff / 100);
    if (Math.random() < dodgeChance)
      return { dmg: 0, crit: false, dodged: true };

    // Base damage: ATK - (DEF / 2), minimum 1
    const base = Math.max(1, attacker.atk - Math.floor(defender.def / 2));
    const vary = Math.floor(base * 0.2); // ±20% variance
    let dmg = base + Math.floor(Math.random() * vary * 2) - vary;

    const crit = Math.random() < CRIT_CHANCE;
    if (crit) dmg = Math.floor(dmg * CRIT_MULT);

    return { dmg: Math.max(1, dmg), crit, dodged: false };
  }
}

export const battleService = new BattleService();
