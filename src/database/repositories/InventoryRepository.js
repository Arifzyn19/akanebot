import { db }          from '../index.js'
import { lazyPrepare } from '../lazy.js'
import { logger }      from '../../utils/logger.js'

class InventoryRepository {
  _findAll    = lazyPrepare(`
    SELECT i.*, it.name, it.description, it.category, it.rarity, it.sellable
    FROM inventories i JOIN items it ON it.id = i.item_id
    WHERE i.jid = ? ORDER BY it.category, it.name
  `)
  _findOne    = lazyPrepare(`
    SELECT i.*, it.name, it.description, it.category, it.rarity, it.sellable, it.price
    FROM inventories i JOIN items it ON it.id = i.item_id
    WHERE i.jid = @jid AND i.item_id = @itemId
  `)
  _upsertAdd  = lazyPrepare(`
    INSERT INTO inventories (jid, item_id, quantity)
      VALUES (@jid, @itemId, @qty)
    ON CONFLICT(jid, item_id) DO UPDATE SET quantity = quantity + @qty
  `)
  _removeQty  = lazyPrepare(`UPDATE inventories SET quantity = quantity - @qty WHERE jid = @jid AND item_id = @itemId`)
  _deleteEmpty= lazyPrepare(`DELETE FROM inventories WHERE jid = ? AND quantity <= 0`)
  _countSlots = lazyPrepare(`SELECT COUNT(*) as count FROM inventories WHERE jid = ?`)

  // Check apakah item ada di master items table
  _itemExists = lazyPrepare(`SELECT id FROM items WHERE id = ?`)

  getAll(jid)          { return this._findAll().all(jid) }
  getItem(jid, itemId) { return this._findOne().get({ jid, itemId }) ?? null }
  hasItem(jid, itemId, qty = 1) {
    const row = this._findOne().get({ jid, itemId })
    return row ? row.quantity >= qty : false
  }

  /**
   * Tambah item ke inventory.
   *
   * WHY ada item check:
   * inventories.item_id REFERENCES items(id) — kalau item tidak ada
   * di master items table (seed belum dijalankan), langsung FK error.
   * Daripada crash, kita skip dengan warning.
   *
   * @returns {boolean} true jika berhasil, false jika item tidak ditemukan
   */
  add(jid, itemId, qty = 1) {
    const exists = this._itemExists().get(itemId)
    if (!exists) {
      logger.warn({ itemId, jid }, '[Inventory] Item tidak ada di master items table — skip. Jalankan: npm run db:seed')
      return false
    }
    this._upsertAdd().run({ jid, itemId, qty })
    return true
  }

  remove(jid, itemId, qty = 1) {
    const row = this._findOne().get({ jid, itemId })
    if (!row || row.quantity < qty) throw new Error(`Item tidak cukup: ${itemId}`)
    this._removeQty().run({ jid, itemId, qty })
    this._deleteEmpty().run(jid)
  }

  countSlots(jid) { return this._countSlots().get(jid)?.count ?? 0 }
}

export const inventoryRepo = new InventoryRepository()
