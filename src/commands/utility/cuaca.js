import axios from 'axios'

// WMO Weather Interpretation Codes
const WMO_CODES = {
  0:  '☀️ Cerah',
  1:  '🌤️ Kebanyakan cerah', 2: '⛅ Berawan sebagian', 3: '☁️ Mendung',
  45: '🌫️ Berkabut', 48: '🌫️ Kabut beku',
  51: '🌦️ Gerimis ringan', 53: '🌦️ Gerimis', 55: '🌦️ Gerimis lebat',
  61: '🌧️ Hujan ringan', 63: '🌧️ Hujan', 65: '🌧️ Hujan lebat',
  71: '🌨️ Salju ringan', 73: '🌨️ Salju', 75: '🌨️ Salju lebat',
  80: '🌦️ Hujan lokal', 81: '🌧️ Hujan lokal', 82: '⛈️ Hujan lokal lebat',
  95: '⛈️ Badai petir', 96: '⛈️ Badai + hujan es', 99: '⛈️ Badai lebat',
}

export default {
  name:        'cuaca',
  aliases:     ['weather', 'wtr'],
  category:    'utility',
  description: 'Cek cuaca kota sekarang',
  cooldown:    10_000,

  async execute(ctx) {
    const city = ctx.rawArgs.trim()
    if (!city) return ctx.reply('Usage: `!cuaca <kota>`\n_Contoh: !cuaca Jakarta_')

    await ctx.react('🌤️')

    try {
      // Step 1: Geocoding — nama kota → koordinat (Open-Meteo geocoding, gratis no key)
      const geoRes = await axios.get('https://geocoding-api.open-meteo.com/v1/search', {
        params: { name: city, count: 1, language: 'id', format: 'json' },
        timeout: 10_000,
      })

      const place = geoRes.data?.results?.[0]
      if (!place) return ctx.reply(`❌ Kota "*${city}*" tidak ditemukan.`)

      // Step 2: Weather — koordinat → cuaca sekarang (Open-Meteo, gratis no key)
      const wtRes = await axios.get('https://api.open-meteo.com/v1/forecast', {
        params: {
          latitude:   place.latitude,
          longitude:  place.longitude,
          current:    'temperature_2m,relative_humidity_2m,apparent_temperature,precipitation,weather_code,wind_speed_10m',
          wind_speed_unit: 'kmh',
          timezone:   'Asia/Jakarta',
        },
        timeout: 10_000,
      })

      const cur = wtRes.data?.current
      if (!cur) return ctx.reply('❌ Data cuaca tidak tersedia.')

      const condition = WMO_CODES[cur.weather_code] ?? `Kode ${cur.weather_code}`

      await ctx.reply([
        `🌍 *Cuaca ${place.name}, ${place.country}*`,
        ``,
        `${condition}`,
        `🌡️ Suhu     : *${cur.temperature_2m}°C* (terasa ${cur.apparent_temperature}°C)`,
        `💧 Kelembapan: *${cur.relative_humidity_2m}%*`,
        `🌧️ Hujan    : *${cur.precipitation} mm*`,
        `💨 Angin    : *${cur.wind_speed_10m} km/h*`,
        ``,
        `_📍 ${place.latitude.toFixed(2)}, ${place.longitude.toFixed(2)}_`,
      ].join('\n'))

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ Gagal ambil data cuaca: ${err.message}`)
    }
  },
}
