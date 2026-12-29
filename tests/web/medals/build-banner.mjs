// Run with Node 22+ after editing medal rules or artwork: node tests/web/medals/build-banner.mjs
// Flatten the studio reliefs into a small, two-bit CSS mask. No extra request,
// designer or WebGL context on the status page. The changing date is drawn in SVG.
import { chromium } from 'playwright';
import { readFile, writeFile } from 'node:fs/promises';
import { crc32, deflateSync } from 'node:zlib';

const web = new URL('../../../kindle-server/web/', import.meta.url);
// Export only for this local build. The simulator and the shipped UI use
// the same rules without requesting the rendering module on the status tab.
const source = await readFile(new URL('reading-medals.js', web), 'utf8') + `
export { civilDay, readingLedger, periodKey, grows, findEgg, discoveryDay, dayMs,
  gaps, eggs, festivalTable, lunarDates, tableDates, festivalDates, hiddenDesigns };
`;
const browser = await chromium.launch({ channel: 'chromium' });
const size = 88;
const { bits, rules } = await (async () => {
  try {
    const page = await browser.newPage();
    return await page.evaluate(async ({ source, size }) => {
      const mod = URL.createObjectURL(new Blob([source], { type: 'text/javascript' }));
      const api = await import(mod);
      const { themes, edition, MedalRenderer, hourOf, eggs, levels, criteria, gaps, dayMs, festivalTable } = api;
      const designs = edition(2026);
      const base = designs[0];
      const renderer = new MedalRenderer();
      const tile = document.createElement('canvas');
      const sheet = document.createElement('canvas');
      sheet.width = size * 14;
      sheet.height = size * 10;
      const c = sheet.getContext('2d');
      c.imageSmoothingQuality = 'high';
      const tiles = [];
      const weeklyThemes = themes.map((theme, row) => {
        if (theme.names.length !== 14) throw Error('Update the banner column count');
        theme.names.forEach((name, i) => {
          const m = { ...base, name, pattern: theme.patterns[i], enamel: '#' + theme.colors[i], top: theme.titles[i] };
          tiles.push(m);
        });
        return [theme.names.join(' '), theme.colors.join(' ')];
      });
      const months = [], trees = [];
      for (const m of designs) {
        if (m.period === 'week') continue;
        if (m.period === 'month') months.push([m.name, m.enamel]);
        const step = hourOf(m);
        if (step) trees.push([step.hours, m.name, m.enamel, step.slots]);
        tiles.push(m);
      }
      tiles.forEach((m, i) => {
        renderer.draw(tile, m, { size: 144, date: m.issue || '2026-01-01', stamp: '', zoom: 1.08 });
        c.drawImage(tile, i % 14 * size, Math.floor(i / 14) * size, size, size);
      });
      const weeklyGoals = Object.fromEntries(['need', ...Object.keys(criteria)].map(k => [k, base[k]]));
      const constants = { weeklyThemes, weeklyGoals, months, trees, levels, criteria, gaps, dayMs, festivalTable,
        eggs: eggs.map(({ key, name, condition, enamel, minutes }) => ({ key, name, condition, enamel, minutes })) };
      const helpers = ['validDay', 'civilDay', 'shift', 'calendar', 'periodKey', 'readDays', 'readingLedger',
        'grows', 'progress', 'evaluate', 'litGems', 'eggOf', 'findEgg', 'discoveryDay',
        'lunarDates', 'tableDates', 'festivalDates', 'hiddenDesigns'];
      const rules = [
        ...Object.entries(constants).map(([k, v]) => 'const ' + k + ' = ' + JSON.stringify(v) + ';'),
        'const festivals = new Map(), byKey = new Map(eggs.map(e => [e.key, e]));',
        'const byId = new Map(trees.map(([hours, , , slots]) => ["hours-" + hours, {hours, slots}]));',
        'const hourOf = ' + hourOf.toString() + ';',
        ...helpers.map(key => 'const ' + key + ' = ' + api[key].toString() + ';')
      ].join('\n');
      const pixels = c.getImageData(0, 0, sheet.width, sheet.height).data;
      // Preserve contrast on amber and rose enamel without dropping fine
      // gold lines on darker winter designs.
      const thresholds = tiles.map(m => Math.max(96, parseInt(m.enamel.slice(3, 5), 16) + 18));
      const bits = new Uint8Array((sheet.width / 4 + 1) * sheet.height);
      for (let i = 0; i < pixels.length / 4; i++) {
        const row = Math.floor(i / sheet.width);
        const x = (i % size + .5) / size - .5;
        const y = (row % size + .5) / size - .5;
        // Exclude the rim, book and date, shared across every thumbnail.
        if (Math.hypot(x, y) > .48 || (row < 4 * size ? y > .14 : Math.abs(y) > .345)) continue;
        const red = pixels[4 * i], green = pixels[4 * i + 1];
        const index = Math.floor(row / size) * 14 + Math.floor(i % sheet.width / size);
        if (!tiles[index] || pixels[4 * i + 3] < 128) continue;
        const tone = Math.min(red - 94, green - thresholds[index]);
        const alpha = tone < 10 ? 0 : tone < 31 ? 1 : tone < 60 ? 2 : 3;
        bits[1 + row + (i >> 2)] |= alpha << (6 - 2 * (i % 4));
      }
      return { bits: Array.from(bits), rules };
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
  chunk('IHDR', Buffer.concat([uint32(size * 14), uint32(size * 10), Buffer.from([2, 3, 0, 0, 0])])),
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
await update('medal-banner-mask.css', /--weekly-mask: url\("[^"]*"\)/, '--weekly-mask: url("data:image/png;base64,' + png.toString('base64') + '")');
await update('medal-banner.js', /  \/\/ BEGIN generated medal rules[\s\S]*?  \/\/ END generated medal rules/,
  '  // BEGIN generated medal rules (tests/web/medals/build-banner.mjs)\n' +
  rules.replace(/^/gm, '  ').replace(/ +$/gm, '') + '\n  // END generated medal rules');
