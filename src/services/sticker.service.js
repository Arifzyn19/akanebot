import fs            from 'fs'
import path          from 'path'
import { tmpdir }    from 'os'
import { randomBytes } from 'crypto'
import ff            from 'fluent-ffmpeg'
import webp          from 'node-webpmux'
import { fileTypeFromBuffer } from 'file-type'
import { ensureDir } from 'fs-extra'
import { logger }    from '../utils/logger.js'
import config        from '../config/index.js'
 
/**
 * Sticker Service
 * Adapted from user's existing sticker utility.
 * Uses fluent-ffmpeg + node-webpmux for proper EXIF metadata injection.
 */

const TEMP_DIR = path.join(process.cwd(), 'temp')

// Pastikan temp dir ada
await ensureDir(TEMP_DIR)

function getRandom(ext) {
  return `${randomBytes(6).toString('hex')}.${ext}`
}

// ─── Image → WebP ─────────────────────────────────────────────────────────────

export async function imageToWebp(media) {
  const tmpFileOut = path.join(TEMP_DIR, getRandom('webp'))
  const tmpFileIn  = path.join(TEMP_DIR, getRandom('jpg'))

  fs.writeFileSync(tmpFileIn, media)

  await new Promise((resolve, reject) => {
    ff(tmpFileIn)
      .on('error', reject)
      .on('end', () => resolve(true))
      .addOutputOptions([
        '-vcodec', 'libwebp',
        '-vf',
        "scale='min(320,iw)':min'(320,ih)':force_original_aspect_ratio=decrease,fps=15, pad=320:320:-1:-1:color=white@0.0, split [a][b]; [a] palettegen=reserve_transparent=on:transparency_color=ffffff [p]; [b][p] paletteuse",
      ])
      .toFormat('webp')
      .save(tmpFileOut)
  })

  const buff = fs.readFileSync(tmpFileOut)
  fs.promises.unlink(tmpFileOut).catch(() => {})
  fs.promises.unlink(tmpFileIn).catch(() => {})
  return buff
}

// ─── Video → WebP (animated) ──────────────────────────────────────────────────

export async function videoToWebp(media) {
  const tmpFileOut = path.join(TEMP_DIR, getRandom('webp'))
  const tmpFileIn  = path.join(TEMP_DIR, getRandom('mp4'))

  fs.writeFileSync(tmpFileIn, media)

  await new Promise((resolve, reject) => {
    ff(tmpFileIn)
      .on('error', reject)
      .on('end', () => resolve(true))
      .addOutputOptions([
        '-vcodec', 'libwebp',
        '-vf',
        "scale='min(320,iw)':min'(320,ih)':force_original_aspect_ratio=decrease,fps=15, pad=320:320:-1:-1:color=white@0.0, split [a][b]; [a] palettegen=reserve_transparent=on:transparency_color=ffffff [p]; [b][p] paletteuse",
        '-loop',     '0',
        '-ss',       '00:00:00.0',
        '-t',        '00:00:05.0',
        '-preset',   'default',
        '-an',
        '-vsync',    '0',
      ])
      .toFormat('webp')
      .save(tmpFileOut)
  })

  const buff = fs.readFileSync(tmpFileOut)
  fs.promises.unlink(tmpFileOut).catch(() => {})
  fs.promises.unlink(tmpFileIn).catch(() => {})
  return buff
}

// ─── Write EXIF metadata ke WebP ──────────────────────────────────────────────

/**
 * @param {{ data: Buffer, mimetype: string }} media
 * @param {object} metadata
 * @returns {Promise<Buffer>}
 */
export async function writeExif(media, metadata = {}) {
  // Convert ke webp dulu sesuai tipe
  let wMedia
  if (/webp/.test(media.mimetype)) {
    wMedia = media.data
  } else if (/image/.test(media.mimetype)) {
    wMedia = await imageToWebp(media.data)
  } else if (/video/.test(media.mimetype)) {
    wMedia = await videoToWebp(media.data)
  } else {
    throw new Error('Format media tidak didukung untuk sticker.')
  }

  const tmpFileOut = path.join(TEMP_DIR, getRandom('webp'))
  const tmpFileIn  = path.join(TEMP_DIR, getRandom('webp'))

  fs.writeFileSync(tmpFileIn, wMedia)

  // Build EXIF JSON metadata
  const opt = {
    packId:       metadata.packId       ?? `https://wa.me/${config.ownerNumber?.[0]?.split('@')[0] ?? ''}`,
    packName:     metadata.packName     ?? config.botName ?? 'AkaneBot',
    packPublish:  metadata.packPublish  ?? 'AkaneBot',
    packEmail:    metadata.packEmail    ?? '',
    packWebsite:  metadata.packWebsite  ?? '',
    androidApp:   metadata.androidApp   ?? '',
    iOSApp:       metadata.iOSApp       ?? '',
    emojis:       metadata.emojis       ?? ['🤖'],
    isAvatar:     metadata.isAvatar     ?? 0,
  }

  const json = {
    'sticker-pack-id':                opt.packId,
    'sticker-pack-name':              opt.packName,
    'sticker-pack-publisher':         opt.packPublish,
    'sticker-pack-publisher-email':   opt.packEmail,
    'sticker-pack-publisher-website': opt.packWebsite,
    'android-app-store-link':         opt.androidApp,
    'ios-app-store-link':             opt.iOSApp,
    emojis:                           opt.emojis,
    'is-avatar-sticker':              opt.isAvatar,
  }

  // EXIF attribute bytes (dari kode asli)
  const exifAttr = Buffer.from([
    0x49, 0x49, 0x2a, 0x00, 0x08, 0x00, 0x00, 0x00,
    0x01, 0x00, 0x41, 0x57, 0x07, 0x00, 0x00, 0x00,
    0x00, 0x00, 0x16, 0x00, 0x00, 0x00,
  ])

  const jsonBuff = Buffer.from(JSON.stringify(json), 'utf-8')
  const exif     = Buffer.concat([exifAttr, jsonBuff])
  exif.writeUIntLE(jsonBuff.length, 14, 4)

  const img = new webp.Image()
  await img.load(tmpFileIn)
  fs.promises.unlink(tmpFileIn).catch(() => {})

  img.exif = exif
  await img.save(tmpFileOut)

  const result = fs.readFileSync(tmpFileOut)
  fs.promises.unlink(tmpFileOut).catch(() => {})
  return result
}

// ─── Main helper: buffer → sticker buffer ─────────────────────────────────────

/**
 * Convert raw media buffer ke sticker buffer dengan EXIF.
 * @param {Buffer} buffer
 * @param {{ packName?: string, packPublish?: string }} [meta]
 * @returns {Promise<Buffer>}
 */
export async function toStickerBuffer(buffer, meta = {}) {
  const type = await fileTypeFromBuffer(buffer)
  if (!type) throw new Error('Tidak bisa detect tipe file.')

  return writeExif(
    { data: buffer, mimetype: type.mime },
    {
      packName:    meta.packName    ?? config.botName ?? 'AkaneBot',
      packPublish: meta.packPublish ?? 'AkaneBot',
      emojis:      meta.emojis      ?? ['🤖'],
    }
  )
}