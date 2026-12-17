// Run with Node 22+ after editing weekly artwork: node tests/web/medals/build-banner.mjs
// Flatten the studio reliefs into a small, two-bit CSS mask. No extra request,
// designer or WebGL context on the status page. The changing date is drawn in SVG.
import { chromium } from 'playwright';
import { readFile, writeFile } from 'node:fs/promises';
import { crc32, deflateSync } from 'node:zlib';

const web = new URL('../../../kindle-server/web/', import.meta.url);
const source = await readFile(new URL('reading-medals.js', web), 'utf8');
const browser = await chromium.launch({ channel: 'chromium' });
const size = 88;
const { bits, seasons } = await (async () => {
  try {
    const page = await browser.newPage();
    return await page.evaluate(async ({ source, size }) => {
      const mod = URL.createObjectURL(new Blob([source], { type: 'text/javascript' }));
      const { themes, edition, MedalRenderer } = await import(mod);
      const base = edition(2026)[0];
      const renderer = new MedalRenderer();
      const tile = document.createElement('canvas');
      const sheet = document.createElement('canvas');
      sheet.width = size * 14;
      sheet.height = size * 4;
      const c = sheet.getContext('2d');
      c.imageSmoothingQuality = 'high';
      const seasons = themes.map((theme, row) => {
        if (theme.names.length !== 14) throw Error('Update the banner column count');
        theme.names.forEach((name, i) => {
          const m = { ...base, name, pattern: theme.patterns[i], enamel: '#' + theme.colors[i], top: theme.titles[i] };
          renderer.draw(tile, m, { size: 144, date: m.issue, stamp: '', zoom: 1.08 });
          c.drawImage(tile, i * size, row * size, size, size);
        });
        return [theme.names.join(' '), theme.colors.join(' ')];
      });
      const pixels = c.getImageData(0, 0, sheet.width, sheet.height).data;
      // Preserve contrast on amber and rose enamel without dropping fine
      // gold lines on darker winter designs.
      const thresholds = themes.flatMap(t => t.colors.map(color =>
        Math.max(96, parseInt(color.slice(2, 4), 16) + 18)));
      const bits = new Uint8Array((sheet.width / 4 + 1) * sheet.height);
      for (let i = 0; i < pixels.length / 4; i++) {
        const row = Math.floor(i / sheet.width);
        const x = (i % size + .5) / size - .5;
        const y = (row % size + .5) / size - .5;
        // Exclude the rim, book and date, shared across every thumbnail.
        if (Math.hypot(x, y) > .48 || y > .14) continue;
        const red = pixels[4 * i], green = pixels[4 * i + 1];
        const index = Math.floor(row / size) * 14 + Math.floor(i % sheet.width / size);
        const tone = Math.min(red - 94, green - thresholds[index]);
        const alpha = tone < 10 ? 0 : tone < 31 ? 1 : tone < 60 ? 2 : 3;
        bits[1 + row + (i >> 2)] |= alpha << (6 - 2 * (i % 4));
      }
      return { bits: Array.from(bits), seasons };
    }, { source, size });
  } finally {
    await browser.close();
  }
})();

function uint32(n) {
  const b = Buffer.alloc(4);
  b.writeUInt32BE(n);
  return b;
}
function chunk(name, bytes = Buffer.alloc(0)) {
  const data = Buffer.concat([Buffer.from(name), bytes]);
  return Buffer.concat([uint32(bytes.length), data, uint32(crc32(data))]);
}
const png = Buffer.concat([
  Buffer.from('89504e470d0a1a0a', 'hex'),
  chunk('IHDR', Buffer.concat([uint32(size * 14), uint32(size * 4), Buffer.from([2, 3, 0, 0, 0])])),
  chunk('PLTE', Buffer.from([0, 0, 0, 85, 85, 85, 170, 170, 170, 255, 255, 255])),
  chunk('tRNS', Buffer.from([0, 85, 170, 255])),
  chunk('IDAT', deflateSync(Buffer.from(bits), { level: 9 })),
  chunk('IEND'),
]);
async function update(file, pattern, replacement) {
  const url = new URL(file, web);
  const text = await readFile(url, 'utf8');
  if (!pattern.test(text)) throw Error('Missing banner in ' + file);
  await writeFile(url, text.replace(pattern, replacement));
}
await update('styles.css', /--weekly-mask: url\("[^"]*"\)/, '--weekly-mask: url("data:image/png;base64,' + png.toString('base64') + '")');
await update('index.html', /const weeklyThemes = \[[\s\S]*?\];/,
  'const weeklyThemes = [\n' + seasons.map(row => '      ' + JSON.stringify(row)).join(',\n') + '\n    ];');
