import axios   from 'axios'
import { logger } from '../utils/logger.js'

/**
 * Downloader Service
 *
 * Centralized HTTP download utilities.
 * Keeps download logic out of commands entirely.
 */
export class DownloaderService {
  /**
   * Download a file as a Buffer
   * @param {string} url
   * @param {{ timeout?: number }} [options]
   * @returns {Promise<Buffer>}
   */
  async toBuffer(url, { timeout = 30_000 } = {}) {
    try {
      const { data } = await axios.get(url, { responseType: 'arraybuffer', timeout })
      return Buffer.from(data)
    } catch (err) {
      logger.error({ err, url }, 'DownloaderService: failed to download')
      throw new Error(`Gagal download dari ${url}`)
    }
  }

  /**
   * Fetch JSON from a URL
   * @param {string} url
   * @param {object} [params]
   */
  async fetchJson(url, params = {}) {
    try {
      const { data } = await axios.get(url, { params, timeout: 15_000 })
      return data
    } catch (err) {
      logger.error({ err, url }, 'DownloaderService: fetchJson failed')
      throw new Error('Gagal fetch data')
    }
  }
}

export const downloaderService = new DownloaderService()
