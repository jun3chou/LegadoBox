// Reading medals. Self-contained browser module derived from the approved studio artwork.
// Loaded only when opened. No designer, simulation controls, or remote dependencies.
// parts.js
const N = 2048;
const scale = 3.4;
const maskY = N - 600;
const { sin, cos, PI, exp } = Math;
const tau = 2 * PI;
const clamp = (x) => Math.min(1, Math.max(0, x));
const ease = (x) => {
  x = clamp(x);
  return x * x * (3 - 2 * x);
};
const Parts = class {
  constructor() {
    this.canvas = document.createElement('canvas');
    this.canvas.width = this.canvas.height = N;
    this.ctx = this.canvas.getContext('2d');
    this.ctx.lineCap = this.ctx.lineJoin = 'round';
    this.parts = [];
    this.x = this.y = this.row = 0;
  }
  // The bottom strip is an occlusion stencil. Never draw through the book,
  // the edge of the enamel, the engraved ribbons or the front ornamentation.
  window(path) {
    const c = this.ctx;
    c.save();
    c.translate(300, maskY + 300);
    c.fill(path);
    c.restore();
  }
  cover(matrix, paint) {
    const c = this.ctx;
    c.save();
    c.translate(0, maskY);
    c.scale(600 / N, 600 / N);
    c.transform(matrix.a, matrix.b, matrix.c, matrix.d, matrix.e, matrix.f);
    c.globalCompositeOperation = 'destination-out';
    paint(c);
    c.restore();
  }
  add(matrix, [x, y, w, h], pose, paint) {
    const W = Math.ceil(w * scale) + 16,
      H = Math.ceil(h * scale) + 16;
    if (this.x + W > N) {
      this.y += this.row;
      this.x = this.row = 0;
    }
    if (this.y + H > maskY || W > N) throw Error('浮雕部件超出纹理范围');
    const u = this.x + 8,
      v = this.y + 8,
      c = this.ctx;
    c.save();
    c.beginPath();
    c.rect(this.x, this.y, W, H);
    c.clip();
    c.translate(u - x * scale, v - y * scale);
    c.scale(scale, scale);
    paint(c);
    c.restore();
    this.parts.push({ matrix, x, y, w, h, u, v, pose });
    this.row = Math.max(this.row, H);
    this.x += W;
  }
  // One small vertex buffer per frame, regardless of the number of objects.
  vertices(clock, strength, radius, gain) {
    const t = clock?.time || 0,
      verts = [];
    for (const { matrix: m, x, y, w, h, u, v, pose } of this.parts) {
      let point = function (i, j) {
        i *= reveal;
        const X = x + w * i - px,
          Y = y + h * j - py;
        const [ox, oy] = bend ? bend(X, Y) : [0, 0];
        const U = px + dx + a * (X * sx + ox) - b * (Y * sy + oy);
        const V = py + dy + b * (X * sx + ox) + a * (Y * sy + oy);
        const ax = ((m.a * U + m.c * V + m.e) / N) * 2 - 1,
          ay = ((m.b * U + m.d * V + m.f) / N) * 2 - 1;
        const rot = Math.atan2(m.b, m.a) + angle;
        return [
          ax * radius,
          ay * radius,
          1,
          (u + w * i * scale) / N,
          (v + h * j * scale) / N,
          -alpha,
          cos(rot),
          sin(rot),
        ];
      };
      const {
        dx = 0,
        dy = 0,
        angle = 0,
        sx = 1,
        sy = 1,
        alpha = 1,
        reveal = 1,
        px = 0,
        py = 0,
        bend,
        steps = 1,
      } = pose(t, strength, clock, gain);
      if (alpha <= 0 || reveal <= 0) continue;
      const a = cos(angle),
        b = sin(angle);
      let left = point(0, 0),
        right = point(1, 0);
      for (let k = 1; k <= steps; k++) {
        const l = point(0, k / steps),
          r = point(1, k / steps);
        verts.push(...left, ...right, ...r, ...left, ...r, ...l);
        left = l;
        right = r;
      }
    }
    return new Float32Array(verts);
  }
};
function stringPose(i, length) {
  return (t, s) => {
    const age = (t + 3.5 - (i + 4) * 0.26) % 3.5;
    const amp = s * 7.1 * exp(-3.1 * age) * sin((33 + i * 1.65) * age);
    return { steps: 14, bend: (x, y) => [amp * sin(PI * clamp(y / length)), 0] };
  };
}
function notePose(i) {
  return (t, s) => {
    const p = ((t + 3.5 - i * 0.52) % 3.5) / 1.5;
    return {
      dx: 15 * sin(PI * p),
      dy: -86 * p,
      angle: 0.15 * sin(t * 4 + i),
      alpha: s * ease(p * 6) * ease((1 - p) * 3),
    };
  };
}
function pen(t, s, clock) {
  const p = (t % 3.6) / 3.6,
    q = ease((p - 0.09) / 0.64);
  const u = q - ease((p - 0.82) / 0.18);
  const nib = sin(q * tau * 5),
    blend = clock?.amount ?? 0;
  const size = 1 - blend * 0.38;
  return {
    px: -62,
    py: 75,
    dx: blend * (89 * u - 13),
    dy: blend * (-33 - 7 * nib - 12 * u - 19 * sin(PI * clamp((p - 0.73) / 0.27))),
    sx: size,
    sy: size,
    angle: s * (0.065 * nib - 0.13 * u),
    progress: q,
    ink: s * ease((1 - p) / 0.19) * ease(q * 30) * ease((blend - 0.85) / 0.15),
  };
}
function rotorPose(t, s, clock, gain = 1) {
  if (!clock) return { angle: 0 };
  const span = clock.span || 5,
    u = clamp(t / span);
  const turns = Math.max(1, Math.round(span * gain * 1.18));
  return { angle: ((turns * PI) / 2) * (u - sin(tau * u) / tau) };
}
function branch(i, length, down = false) {
  return (t, s) => {
    const gust = sin(2.1 * t - i * 0.44) + 0.32 * sin(3.54 * t - i * 0.69);
    const k = down ? 1 : -1;
    return {
      steps: 16,
      bend: (x, y) => {
        const f = clamp((k * y) / length);
        const dx = s * f * f * length * (down ? 0.18 : 0.084) * (gust + 0.36 * sin(4 * t - i * 0.64 - f * 2));
        return [dx, (-k * dx * dx) / (length * 1.6)];
      },
    };
  };
}
function stemPose(t, s) {
  return { sy: 1 - 0.39 * s * (1 - ease(t / 2)) };
}
function leafPose(i, root) {
  return (t, s) => {
    const opening = ease((t - i * 0.32) / 1.38);
    const size = 1 - s * 0.78 * (1 - opening);
    return {
      dy: root * (stemPose(t, s).sy - 1),
      angle: s * ((1 - opening) * -0.62 + 0.09 * sin(2.6 * t + i)),
      sx: size,
      sy: size,
    };
  };
}
function petalPose(delay, base2 = 0) {
  return (t, s) => {
    const closed = 1 - ease((t - delay) / 1.55);
    return { py: base2, sx: 1 - 0.73 * s * closed, sy: 1 - 0.49 * s * closed };
  };
}
function flamePose(h, i) {
  return (t, s) => ({
    steps: 12,
    sy: 1 + s * 0.09 * sin(7 * t + i),
    bend: (x, y) => [
      s * h * clamp(-y / h) ** 2 * (0.13 * sin(6 * t + i + y * 0.038) + 0.052 * sin(13 * t + y * 0.05)),
      0,
    ],
  });
}
function floatPose(x, y, f, phase = 0) {
  return (t, s) => ({ dx: x * s * sin(f * t + phase), dy: y * s * sin(1.3 * f * t + phase) });
}
function hinge(x, y, angle, speed, phase = 0) {
  return (t, s) => ({ px: x, py: y, angle: s * angle * sin(t * speed + phase) });
}
function bob(t, s) {
  return {
    py: 28,
    dy: s * (8 * sin(2.7 * t) + 2 * sin(4.9 * t)),
    angle: s * (0.067 * cos(2.7 * t) + 0.016 * sin(4.9 * t)),
  };
}

// hours.js
const thresholds = [
  [1, 3, 5, 10],
  [20, 30, 50, 75, 100],
  [150, 200, 250, 300, 350, 400, 450, 500],
  [600, 700, 800, 900, 1e3],
  [1500, 2e3, 2500, 3e3, 3500, 4e3, 4500, 5e3],
  [6e3, 7e3, 8e3, 9e3, 1e4],
];
const hourSteps = thresholds.flat();
const stages = [
  [
    '萌芽',
    'SPROUT',
    '578642 388251 1e7956 116955',
    '#b9ed82',
    '#3c9566',
    [
      ['初藏橡实', '一小时，一粒橡实悄悄落进书页。'],
      ['春雨破壳', '雨落在字里行间，种子听见了春天。'],
      ['顶土而出', '嫩芽顶开种壳，也翻开了下一页。'],
      ['书页萌芽', '一颗小小的种子，从书脊里探出头来。'],
    ],
  ],
  [
    '生长',
    'GROWTH',
    '168988 107c74 0c705e 105e49 104e3d',
    '#b2e57c',
    '#39926e',
    [
      ['新叶舒展', '清晨的露水，沿着新叶滚落。'],
      ['第一道分枝', '两条枝丫朝不同的方向伸去。'],
      ['迎风抽梢', '新梢迎着风，一点点越过了书脊。'],
      ['小小树荫', '枝叶间第一次有了可以乘凉的地方。'],
      ['枝头新家', '一百小时，第一只小鸟把家安在这里。'],
    ],
  ],
  [
    '繁茂',
    'FLOURISH',
    'ad632a a45229 9c4229 963731 8a3237 822e40 762b45 682744',
    '#ffb6af',
    '#b73057',
    [
      ['枝叶成荫', '新的枝条在旧枝上撑开一片树荫。'],
      ['雏鸟试飞', '小鸟第一次飞出树冠，去看看远方。'],
      ['花苞初绽', '树梢悄悄冒出第一朵花。'],
      ['繁花来信', '一只蝴蝶循着花香飞来。'],
      ['花间秋千', '新秋千挂上了开花的枝头。'],
      ['落英纷飞', '一阵风来，花瓣翻过了书页。'],
      ['花下小憩', '盛放的花枝下，多了一张读书的长椅。'],
      ['树下长椅', '五百小时，花影落满长椅。'],
    ],
  ],
  [
    '收获',
    'HARVEST',
    '28779b 206591 185484 174373 15345d',
    '#ffb046',
    '#c63923',
    [
      ['初果压枝', '花落之后，第一颗果实压弯枝头。'],
      ['双枝结实', '另一侧的枝头也有了收获。'],
      ['果香满树', '你读过的故事，正一颗颗成熟。'],
      ['林间果篮', '把第一批果实轻轻放进篮子里。'],
      ['千时丰收', '一千小时，树下的果篮已经装满。'],
    ],
  ],
  [
    '智慧',
    'WISDOM',
    '7555a2 674a9b 5c4091 513886 47307a 412871 382364 311d57',
    '#93dfc7',
    '#357d91',
    [
      ['树上平台', '从树干旁的第一架梯子，登上枝间平台。'],
      ['枝间书架', '你珍爱的书，在枝间有了自己的位置。'],
      ['书屋初筑', '给书架添一座屋顶，风雨也打不湿故事。'],
      ['萤火树屋', '第一盏灯亮起，萤火虫循光而来。'],
      ['对窗夜读', '第二扇窗也映出了温暖的灯光。'],
      ['长廊藏书', '沿着树枝，一排藏书伸向远处。'],
      ['灯火相连', '另一侧的书廊也点亮了灯。'],
      ['林间书馆', '五千小时，枝间的书屋长成了图书馆。'],
    ],
  ],
  [
    '永恒',
    'ETERNITY',
    '183958 172e53 1e2651 27204f 301952',
    '#a29bd8',
    '#565398',
    [
      ['书馆新苗', '书馆落下的种子，在两旁生出新芽。'],
      ['双木相依', '两株幼树伸展枝丫，与老树相伴。'],
      ['枝间连桥', '小树长大，索桥连起一间间书房。'],
      ['万家书灯', '林子向远方生长，书灯次第亮起。'],
      ['藏书森林', '一万小时，从一粒橡实到一座藏书的森林。'],
    ],
  ],
].map(([name, top, palette, accent, shade2, motifs], stage) => ({
  name,
  top,
  accent,
  shade: shade2,
  stage,
  motifs,
  colors: palette.split(' '),
  steps: thresholds[stage],
}));
const treeDies = stages.flatMap(({ name, top, accent, shade: shade2, stage, motifs, colors, steps }) =>
  steps.map((hours, i) => {
    const [motif, message] = motifs[i];
    return {
      hours,
      stage,
      rank: i + 1,
      steps,
      name,
      top,
      motif,
      message,
      accent,
      shade: shade2,
      enamel: '#' + colors[i],
      pattern: 'grove_' + hours,
      tree: true,
      growing: true,
    };
  })
);
const hourArt = Object.fromEntries(treeDies.map((d) => [d.pattern, d]));
const byId = new Map(
  treeDies.map((d, i) => {
    const next = hourSteps[i + 1];
    return ['hours-' + d.hours, { ...d, next, slots: d.hours >= 1e3 && next ? (next - d.hours) / 100 : 0 }];
  })
);
const hourOf = (m) => byId.get(m?.id);
function litGems(step, minutes) {
  return Math.max(0, Math.min(step.slots, Math.floor((minutes - step.hours * 60) / 6e3)));
}
function paintGems(m, { ctx, path, ink, gold, glint }) {
  const { slots } = hourOf(m);
  const c = ctx();
  const facet = 'M0 -23L19 0L0 23L-19 0Z';
  const spacing = slots === 5 ? 53 : 34;
  const baseline = hourArt[m.pattern]?.tree ? 181 : 153;
  for (let i = 0; i < slots; i++) {
    c.save();
    const x = (i - (slots - 1) / 2) * spacing;
    c.translate(x, baseline - 8e-4 * x * x);
    if (slots === 10) c.scale(0.7, 0.77);
    if (i < m.gems) {
      path(facet, ink(154, 255, 255));
      path('M0 -23L19 0H0Z', ink(174, 255, 205));
      path('M0 23L-19 0H0Z', ink(133, 255, 175));
      path('M0 -23L-19 0L-5 -5Z', glint);
      path('M0 -10L8 0L0 10L-8 0Z', ink(201, 255, 255));
      path(facet, gold, 3);
    } else {
      c.scale(0.82, 0.82);
      path(facet, ink(46, 255, 69));
      path(facet, ink(123, 100, 42), 3);
    }
    c.restore();
  }
}
function paintReadingTree(m, tools) {
  const { ctx, part, cover, path, disk, star, ink, gold, glint, dark } = tools;
  const { hours, stage, rank, growing } = hourArt[m.pattern];
  const { sin: sin4, cos: cos4, PI: PI4 } = Math;
  const sprout = hours === 10,
    autumn = hours === 500,
    house = hours === 3e3,
    cosmos = hours === 1e4;
  const gems = hourOf(m)?.slots;
  const bookY = gems ? 49 : 73;
  const deep = ink(69, 255, 65),
    haze = ink(79, 255, 98),
    shade2 = ink(108, 255, 161),
    mid = ink(124, 255, 199),
    bright = ink(144, 255, 239),
    glow = ink(163, 255, 255),
    ivory = ink(161, 0, 249),
    bronze = ink(136);
  function at(x, y, angle, k, draw) {
    const c = ctx();
    c.save();
    c.translate(x, y);
    c.rotate(angle);
    c.scale(k, k);
    draw();
    c.restore();
  }
  function fill(d, color2, width = 2.6, edge = gold) {
    path(d, color2);
    if (width) path(d, edge, width);
  }
  function stroke(d, width = 2, color2 = gold) {
    path(d, color2, width);
  }
  function gradient(y0, y1, first, last) {
    const g = ctx().createLinearGradient(0, y0, 0, y1);
    g.addColorStop(0, first);
    g.addColorStop(1, last);
    return g;
  }
  function mirror(draw) {
    for (const sign of [-1, 1]) {
      const c = ctx();
      c.save();
      c.scale(sign, 1);
      draw(sign);
      c.restore();
    }
  }
  function blade(tone, veins = false) {
    fill('M0 0C-21 -23 -18 -44 7 -65C10 -42 27 -21 0 0Z', tone, 2);
    path('M0 0Q-4 -25 7 -61C9 -41 24 -23 0 0Z', cosmos ? (tone === shade2 ? mid : bright) : bright);
    stroke('M0 -1Q-5 -27 6 -57', cosmos ? 1.25 : 1.8, cosmos ? gold : glint);
    if (veins) stroke('M-1 -17L-10 -28M0 -28L9 -36M1 -36L-6 -45', 1.3);
  }
  function leaf(x, y, a, k, color2 = mid) {
    at(x, y, a, k, () => blade(color2));
  }
  function moon(x, y, r) {
    disk(x, y, r, ivory);
    disk(x, y, r, gold, 2.5);
    disk(x, y, r + 7, gold, 1.25);
  }
  function meadow() {
    fill('M-236 31Q-169 -28 -61 26T226 6Q171 86 12 89Q-145 91 -236 31Z', haze, 2.3);
    fill('M-198 46Q-130 19 -81 41Q-18 64 70 46Q134 29 191 54Q70 112 -90 81Z', deep, 2.4);
    stroke('M-181 49Q-130 45 -80 63M90 65Q134 50 172 53', 2.2, bronze);
    for (const [x, y, k] of [
      [-161, 48, 0.85],
      [-141, 47, 0.6],
      [159, 49, 0.62],
    ]) {
      at(x, y, 0, k, () => {
        stroke('M0 0Q9 -21 3 -38M-9 -3Q-9 -19 -21 -23M13 -7L21 -23', 3);
        disk(3, -38, 6, glow);
        disk(3, -38, 7, gold, 2);
        disk(21, -23, 4, ivory);
      });
    }
  }
  function lakeside() {
    fill('M-235 7Q-162 -28 -97 17T108 11Q172 -23 235 13Q157 59 4 60Q-165 60 -235 7Z', deep, 2);
    for (const [x, k] of [
      [-180, 0.68],
      [-204, 0.44],
      [164, 0.52],
      [182, 0.78],
      [206, 0.47],
    ]) {
      at(x, 11, 0, k, () => {
        fill('M0 -86L-22 -46H-12L-31 -16H-15L-34 4H34L16 -16H32L12 -46H22Z', haze, 2.8);
        stroke('M0 -59V11', 3);
      });
    }
    for (let i = 0; i < 3; i++)
      at(0, 24 + i * 13, 0, 1 - i * 0.085, () => {
        stroke('M-206 0Q-179 -6 -157 0T-110 0T-60 0M60 0Q86 -6 110 0T157 0T206 0', 2.4, i === 1 ? mid : gold);
      });
  }
  function landscape() {
    fill('M-248 21Q-187 -39 -103 0T74 2Q176 -41 248 11Q186 57 0 61Q-169 60 -248 21Z', haze, 2);
    fill('M-226 39Q-133 -7 -19 40Q83 65 216 10Q151 90 0 75Q-133 90 -226 39Z', deep, 2.4);
    stroke('M-196 46Q-117 22 -46 54M61 63Q140 55 187 30', 1.6, bronze);
    for (const [x, y, k] of [
      [-181, 38, 0.6],
      [-149, 51, 0.8],
      [171, 42, 0.68],
      [142, 60, 0.45],
    ]) {
      leaf(x, y, -0.75, k * 0.68, shade2);
      leaf(x, y, 0.4, k * 0.87, mid);
      leaf(x, y, 1.02, k * 0.64, bright);
    }
  }
  function book() {
    at(0, bookY, 0, sprout ? 1.24 : house ? 0.88 : 1, () => {
      fill('M-119 5Q-53 -10 0 18Q53 -10 119 5L124 25Q66 12 7 38Q0 43 -7 38Q-66 12 -124 25Z', deep, 4);
      mirror(() => {
        fill('M0 5Q50 -27 109 -13L117 15Q57 1 0 31Z', gold, 2.4, glint);
        fill('M0 4Q48 -32 105 -20L109 1Q53 -10 0 18Z', ivory, 2, gold);
        stroke('M4 21Q55 -7 111 6M5 27Q56 0 114 12', 2.1, dark);
        stroke('M12 6Q49 -14 90 -12M27 5Q57 -7 89 -6', 1.4, bronze);
      });
      stroke('M0 6V32', 2, dark);
      fill('M58 6L76 5L80 34L70 28L61 38Z', mid, 1.9);
    });
  }
  function caption() {
    const c = ctx(),
      y = gems ? 115 : 161,
      size = gems ? 43 : 52;
    c.save();
    c.textAlign = 'left';
    c.textBaseline = 'middle';
    c.fillStyle = glint;
    const value = String(m.number),
      unit = +m.number === 1 ? 'HOUR' : 'HOURS';
    const numberFont = '700 ' + size + 'px Georgia',
      unitFont = '700 21px Georgia';
    c.font = numberFont;
    const w = Math.min(167, c.measureText(value).width);
    c.font = unitFont;
    const u = c.measureText(unit).width;
    const start = -(w + 12 + u) / 2;
    c.fillText(unit, start + w + 12, y + size * 0.17);
    c.font = numberFont;
    c.fillText(value, start, y, 167);
    c.restore();
  }
  function specks() {
    for (const [x, y, r] of [
      [-170, -71, 9],
      [163, -80, 7],
      [-202, -24, 5],
      [196, -11, 8],
      [118, -137, 5],
      [-123, -128, 6],
    ])
      star(x, y, r);
    for (let i = 0; i < 22; i++) {
      const x = (i % 2 ? 1 : -1) * (102 + ((i * 37) % 93)),
        y = -111 + ((i * 63) % 122);
      disk(x, y, 1.5 + (i % 3) * 0.37, glint);
    }
  }
  function seedling() {
    moon(-70, -65, 67);
    stroke('M-205 -32H-160Q-154 -51 -139 -47M122 -91Q143 -108 155 -88H184', 2.2);
    landscape();
    fill('M-7 66C-21 15 19 -15 9 -51C26 -27 -5 24 7 66Z', gold, 2, glint);
    for (const [x, y, a, k, phase] of [
      [6, -24, -1.1, 1.87, 0],
      [10, -40, 0.81, 2.23, 1],
      [4, 20, 1.23, 1.12, 2],
    ]) {
      at(x, y, a, k, () => {
        part(
          [-21, -68, 42, 73],
          (t, s) => {
            const unfurl = (1 - Math.min(1, t / 1.65)) ** 2;
            return {
              angle: s * (Math.sign(a) * (-0.38 * unfurl) + 0.06 * sin4(2.5 * t + phase)),
              sx: 1 - 0.54 * s * unfurl,
              steps: 10,
              bend: (X, Y) => [s * 3 * (Y / 65) ** 2 * sin4(t * 2.5 + phase + Y * 0.021), 0],
            };
          },
          () => {
            blade(shade2, true);
            if (phase === 0) {
              disk(-7, -30, 4.6, haze);
              disk(-7, -30, 4.6, gold, 1.2);
              disk(-6, -32, 1.7, ivory);
            }
          }
        );
      });
    }
    fill('M0 78Q-34 76 -36 48Q-12 44 0 68Q13 44 34 49Q33 74 0 78Z', mid, 3);
    butterfly(140, -50, 0.89);
  }
  function butterfly(x, y, k) {
    at(x, y, 0.27, k, () => {
      part(
        [-37, -36, 74, 68],
        (t, s) => ({ sx: 1 - s * 0.67 * (0.5 - 0.5 * cos4(t * 11)), dy: -s * 6 * sin4(t * 3) }),
        () =>
          mirror(() => {
            fill('M0 1Q-34 -48 -33 -19Q-31 4 -13 5Q-30 12 -20 23Q-9 29 0 7Z', ivory, 2.5);
            stroke('M0 4L-21 -13M-2 6L-15 14', 2, dark);
            disk(-23, -15, 4, mid);
          })
      );
      part(
        [-11, -25, 22, 46],
        (t, s) => ({ dy: -s * 6 * sin4(t * 3) }),
        () => stroke('M0 16V-8L-8 -21M0 -8L9 -21', 3.5)
      );
    });
  }
  function canopy(x, y, r, tone) {
    at(x, y, 0, r, () => {
      const d =
        'M-53 9C-67 -5 -54 -24 -39 -25Q-38 -42 -18 -39Q-5 -57 13 -41Q33 -48 41 -29Q62 -25 56 -8C73 12 50 29 34 24Q20 39 5 29Q-22 42 -34 26Q-58 29 -53 9Z';
      fill(d, gradient(-42, 28, tone, shade2), 2.2);
      stroke('M-40 -13Q-36 -26 -21 -24Q-12 -39 0 -31M18 -22Q34 -29 40 -12', 2, glint);
      for (const [u, v] of [
        [-29, -7],
        [-13, -15],
        [15, -24],
        [42, 4],
      ])
        disk(u, v, 2.2, glint);
    });
  }
  function trunk() {
    fill(
      'M-67 63Q-13 46 -24 -12C-39 -46 -91 -31 -117 -87Q-83 -50 -57 -57L-63 -95Q-49 -57 -18 -45Q-22 -93 -2 -132Q-10 -62 8 -44Q48 -67 53 -110L50 -64Q79 -61 109 -105Q92 -59 46 -45Q4 -27 19 18Q28 48 70 60L29 55L51 69Q0 65 0 84L-38 69L-22 56Z',
      gold,
      2.5,
      glint
    );
    stroke('M-27 57Q13 27 -10 -22Q-19 -47 -56 -52M-4 50Q21 22 2 -22Q2 -36 27 -44', 3, dark);
    stroke('M-7 17Q-17 -3 -11 -7Q3 4 -7 17Z', 2, bronze);
  }
  function spray(x, y, a, k, phase) {
    at(x, y, a, k, () => {
      const d =
        'M0 0Q-64 -2 -77 -40L-56 -39Q-81 -54 -61 -88Q-39 -87 -30 -71Q-35 -99 -5 -115Q10 -100 10 -79Q21 -94 49 -91L45 -66Q69 -73 85 -51Q53 -9 0 0Z';
      const harvest = growing && stage === 3;
      const crown = harvest
        ? gradient(-111, 0, ink(110, 255, 121), deep)
        : gradient(-111, 0, phase % 2 ? glow : bright, shade2);
      fill(d, crown, 2.6);
      stroke('M0 -2Q-45 -20 -60 -53M0 -3Q-17 -42 -6 -91M0 -1Q19 -32 49 -48', 3);
      for (const [u, v, tilt] of [
        [-29, -22, -1.11],
        [-6, -41, -0.5],
        [1, -27, 0.55],
        [40, -35, 1.15],
      ]) {
        at(u, v, tilt, 0.51, () => fill('M0 0Q-31 -24 0 -62Q28 -37 0 0Z', harvest ? haze : mid, 3.5));
      }
      for (const [u, v] of [
        [-42, -55],
        [-22, -61],
        [20, -63],
        [31, -72],
        [16, -35],
      ])
        disk(u, v, 2.7, ivory);
    });
  }
  function bench() {
    at(103, 14, 0, 1, () => {
      fill('M-38 -14H38V6H-38Z', gold, 2);
      stroke('M-36 -4H36', 3, deep);
      stroke('M-32 -14V32M32 -14V32M-40 15H40', 5);
      stroke('M-40 12H40', 2, glint);
    });
  }
  function fireflies() {
    for (let i = 0; i < 9; i++) {
      const phase = i * 2.4;
      at((i % 2 ? 1 : -1) * (103 + ((i * 37) % 92)), -50 + ((i * 29) % 104), 0, 1, () => {
        part(
          [-12, -12, 24, 24],
          (t, s) => ({
            dx: s * 17 * sin4(t * 1.9 + phase),
            dy: s * 11 * cos4(t * 2.7 + phase),
            alpha: 1 - s * (0.4 + 0.38 * cos4(3 * t + phase)),
          }),
          () => {
            const c = ctx();
            const halo = c.createRadialGradient(0, 0, 1, 0, 0, 11);
            halo.addColorStop(0, glow);
            halo.addColorStop(1, 'rgba(124,255,199,0)');
            disk(0, 0, 11, halo);
            disk(0, 0, 3.3, ivory);
          }
        );
      });
    }
  }
  function moving(x, y, angle, k, bounds, pose, draw) {
    at(x, y, angle, k, () => part(bounds, pose, draw));
  }
  function pearl(x, y, r, tone = ivory, w = 2) {
    disk(x, y, r, tone);
    disk(x, y, r, gold, w);
  }
  function flutter(x, y, a, k, phase = 0) {
    moving(x, y, a, k, [-20, -68, 41, 72], hinge(0, 0, 0.18, 2.3, phase), () => blade(shade2, true));
  }
  function blossom(x, y, k, opening = false) {
    at(x, y, 0, k, () => {
      for (let i = 0; i < 5; i++)
        at(0, 0, (i * 2 * PI4) / 5, 1, () => {
          const petal = () =>
            fill('M0 1C-28 -13 -21 -46 0 -35C21 -46 28 -13 0 1Z', gradient(-34, 0, glow, shade2), 2.3);
          if (opening) part([-21, -43, 42, 46], petalPose(0.13 * i), petal);
          else petal();
        });
      pearl(0, 0, 7);
    });
  }
  function drift(kind) {
    const rain = kind === 'rain',
      snow = kind === 'snow';
    for (let i = 0; i < 12; i++) {
      const x = (i % 2 ? 1 : -1) * (43 + ((i * 49) % 145));
      part(
        [-11, -14, 22, 30],
        (t, s) => {
          const u = (t / (rain ? 1.2 : 3.9) + i * 0.317) % 1;
          return {
            dx: x + (rain ? -36 * u : 19 * sin4(7 * u + i)),
            dy: -150 + u * 202,
            angle: rain ? 0 : 5 * u + i,
            alpha: s * Math.min(1, 9 * u, 8 * (1 - u)),
          };
        },
        () => {
          if (rain) stroke('M2 -10L-2 10', 3, glint);
          else if (snow) disk(0, 0, 3.9, ivory);
          else fill('M-2 11Q-14 -5 4 -10Q13 4 -2 11Z', glow, 1.8);
        },
        true
      );
    }
  }
  function cloud(x, y, k) {
    moving(x, y, 0, k, [-54, -28, 108, 38], floatPose(13, 1, 0.95, x), () => {
      fill('M-49 4Q-45 -13 -26 -9C-15 -34 17 -29 21 -9Q42 -14 50 4Z', haze, 2.5);
      stroke('M-30 4H16', 2, glint);
    });
  }
  function hills() {
    fill('M-235 20L-121 -104L-81 -69L-32 -115L84 -15L140 -71L235 15Q0 98 -235 20Z', haze, 2.3);
    fill('M-158 -63L-121 -104L-81 -69L-106 -76L-119 -63L-132 -77Z', ivory, 1.7);
    fill('M105 -37L140 -71L178 -37L146 -49L130 -42L127 -53Z', ivory, 1.7);
    fill('M-236 22Q-161 -28 -48 29Q38 -15 233 15Q70 75 -135 57Z', deep, 2);
  }
  function beginnings() {
    const rain = hours === 3;
    landscape();
    if (rain) {
      cloud(-62, -120, 1.37);
      cloud(61, -112, 1);
      drift('rain');
      moving(
        0,
        -74,
        0,
        1,
        [-22, -32, 44, 58],
        (t, s) => ({ dy: 10 * s * sin4(3 * t), sy: 1 + 0.11 * s * cos4(3 * t) }),
        () => {
          fill('M0 -29C-7 -14 -35 8 0 22C35 8 7 -14 0 -29Z', bright, 3);
          stroke('M-10 0Q-14 9 -2 13', 3, glint);
        }
      );
      fill('M-4 66Q-96 60 -80 -18Q-29 -36 34 -10L6 7L24 21L-3 41Z', gradient(-26, 63, bright, shade2), 3);
      fill('M13 64L15 40L45 26L29 10L57 -7Q114 40 13 64Z', mid, 3);
      stroke('M-59 1Q-61 35 -20 47M-45 3Q-43 22 -33 26', 3, glint);
    } else if (hours === 1) {
      at(-6, -21, 0.39, 1, () => {
        fill('M-68 -19Q-76 57 0 90Q76 57 68 -19Z', gradient(-30, 90, glow, shade2), 3);
        stroke('M-46 0Q-44 41 -13 63M-34 2Q-32 24 -26 30', 3, glint);
        fill('M-77 -12Q-72 -73 0 -67Q72 -73 77 -12Q0 6 -77 -12Z', haze, 4);
        for (let i = -2; i <= 2; i++) at(i * 22, -35, 0, 1, () => stroke('M-11 -5L0 6L11 -5', 3));
        stroke('M-41 -46L-30 -36L-19 -46L-8 -36L3 -46L14 -36L25 -46L36 -36L47 -46', 2.7);
        stroke('M0 -67Q-11 -86 2 -114', 8);
        flutter(-2, -88, -1.62, 1.46, 1);
      });
      for (const sign of [-1, 1])
        moving(sign * 111, -38, 0, 1, [-22, -22, 44, 44], floatPose(4, 9, 2, sign), () => star(0, 0, 19));
    } else {
      moon(0, -48, 92);
      fill('M-5 41C-90 -41 50 -54 -1 -129C83 -77 -47 -24 7 41Z', shade2, 3);
      flutter(6, -54, -1.14, 1.06);
      fill('M-57 11L-26 24L-8 10L13 27L48 3Q72 61 0 74Q-59 68 -57 11Z', gradient(8, 68, bright, shade2), 3);
      stroke('M-39 35Q-32 54 -13 56', 3, glint);
      cloud(-136, -64, 0.83);
      cloud(147, -25, 0.9);
    }
  }
  function pine(x, y, k, snow = false) {
    at(x, y, 0, k, () => {
      stroke('M0 0V-147', 9);
      for (let i = 0; i < 3; i++)
        at(0, -30 - i * 35, 0, 1 - 0.18 * i, () => {
          fill('M-60 2Q-26 -18 0 -86Q26 -18 60 2Q0 20 -60 2Z', gradient(-83, 7, bright, shade2), 3);
          stroke('M-40 -1Q0 -19 0 -51Q0 -19 40 -1', 3);
          if (snow) fill('M-31 -28L0 -86L31 -28L14 -38L1 -21L-9 -42Z', ivory, 2);
        });
    });
  }
  function lamp(x, y, k, phase) {
    moving(x, y, 0, k, [-22, -4, 44, 82], hinge(0, 0, 0.2, 2.17, phase), () => {
      stroke('M0 0V21M0 56V74', 3.5);
      fill('M-11 19Q-28 36 -11 54H11Q28 36 11 19Z', gradient(17, 54, glow, shade2), 3);
      stroke('M-3 19Q-12 36 -3 54M3 19Q12 36 3 54', 1.9);
      stroke('M-13 19H13M-13 55H13', 5);
      pearl(0, 65, 3);
    });
  }
  function roof(y, k) {
    at(0, y, 0, k, () => {
      fill('M-96 0Q-34 -1 0 -44Q34 -1 96 0L79 12H-79Z', gradient(-46, 12, bright, shade2), 3.5);
      stroke('M-79 4Q-17 -2 0 -28Q17 -2 79 4', 2.7);
    });
  }
  function sapling(rank2) {
    if (rank2 < 3) moon(-129, -94 - rank2 * 8, 42 - rank2 * 4);
    else cloud(128, -104, 0.87);
    landscape();
    const size = 0.925 + rank2 * 0.015;
    at(0, bookY, 0, size, () => {
      fill('M-35 0Q-2 -20 -12 -81Q-22 -125 1 -184Q-9 -137 7 -89Q4 -15 35 1L0 9Z', gold, 3, glint);
      stroke('M-10 -4Q3 -25 -4 -71', 2.5, bronze);
      const shoots2 = [
        [-9, -94, -1.14, 1.86],
        [0, -158, 0.8, 1.86],
        [-2, -54, 1.24, 1.36],
        [-6, -121, -0.69, 1.53],
        [60, -112, 0.9, 1.31],
        [-65, -103, -0.65, 1.13],
        [66, -66, 1.25, 1.13],
        [9, -185, 0.17, 0.74],
        [-76, -64, -1.3, 1.04],
        [-108, -86, -1, 0.84],
        [109, -94, 0.7, 0.83],
      ];
      const forks = [
        'M-5 -90Q50 -77 66 -132M-10 -90Q-10 -125 -40 -153',
        'M-7 -58Q-65 -59 -79 -134M4 -34Q29 -74 96 -67',
        'M-7 -28Q-92 -43 -100 -74M-5 -132L11 -191',
        'M-71 -75Q-104 -77 -117 -99M83 -67Q117 -75 117 -112',
      ];
      for (const fork of forks.slice(0, rank2 - 1)) stroke(fork, 6);
      for (const [i, [x, y, a, k]] of shoots2
        .slice(0, rank2 < 3 ? 2 + 2 * rank2 : rank2 === 3 ? 7 : shoots2.length)
        .entries()) {
        moving(
          x,
          y,
          a,
          k * (1 - 0.065 * (rank2 - 1)),
          [-20, -68, 41, 72],
          (t, s) => {
            const open = i >= 2 * rank2 - 1 ? Math.max(0, 1 - t / 1.4) ** 2 : 0;
            return {
              sx: 1 - 0.6 * s * open,
              angle: s * (0.1 * sin4(2.3 * t + i) - 0.3 * open * Math.sign(a)),
            };
          },
          () => blade(i % 2 ? mid : shade2, true)
        );
      }
      if (rank2 === 1) butterfly(129, -128, 0.85);
      if (rank2 === 3) {
        spray(-60, -97, -0.39, 0.61, 1);
        spray(66, -86, 0.73, 0.47, 0);
      }
      if (rank2 >= 4) {
        spray(-48, -90, -0.52, 0.73, 1);
        spray(23, -120, 0.19, 0.78, 0);
      }
      if (rank2 === 5) {
        spray(82, -84, 0.48, 0.68, 1);
        nest(65, -68);
      }
    });
  }
  function nest(x, y) {
    at(x, y, 0, 1, () => {
      for (let i = -1; i <= 1; i++)
        moving(i * 17, -10, i * 0.26, 1, [-13, -19, 26, 34], hinge(0, 10, 0.14, 4, i * 2), () => {
          fill('M0 -17C-14 -10 -13 12 0 12C13 12 14 -10 0 -17Z', ivory, 2);
          disk(-3, -7, 1.9, mid);
        });
      fill('M-48 -9Q0 1 48 -9Q29 38 -26 19Z', deep, 3);
      stroke('M-38 -4Q-24 10 30 12M-25 14Q-8 1 42 -3', 3);
    });
  }
  function orchard(stage2, rank2) {
    const blooming = stage2 === 2,
      picking = stage2 === 3;
    const fullness = blooming ? rank2 : 8;
    const scale2 = 0.91 + fullness * 0.012;
    if (blooming && rank2 === 1) moon(136, -82, 40);
    if (blooming && rank2 === 3) cloud(120, -119, 0.78);
    if (blooming && rank2 === 4) cloud(-130, -117, 0.78);
    if (picking) {
      hills();
      cloud(-155, -106, 0.53);
    } else meadow();
    at(0, bookY - 68 * scale2, 0, scale2, () => {
      spray(-51, -52, -0.37, 0.82, 0);
      spray(67, -36, 0.46, 0.89, 1);
      spray(0, -63, 0.07, 0.92, 2);
      if (fullness >= 2) spray(-105, -32, -0.69, 0.62, 1);
      if (fullness >= 3) spray(108, -29, 0.77, 0.62, 0);
      trunk();
      if (fullness >= 4) spray(-91, -14, -0.42, 0.68, 1);
      if (fullness >= 6) spray(59, -35, 0.65, 0.6, 2);
      if (fullness >= 7) spray(-21, -55, -0.16, 0.72, 0);
      stroke('M-9 -4C-20 -33 -87 -10 -93 -40M6 -11Q48 -47 81 -36', 7);
      stroke('M-18 -22Q-64 -6 -112 -22M5 -8Q35 -38 100 -30', 3);
      for (const [i, x] of [-96, 64, -42, 118].entries()) flutter(x, -29 - i * 7, Math.sign(x) * 0.87, 0.67, i);
      if (blooming && rank2 <= 2) {
        nest(67, -46);
        const x = rank2 === 1 ? 65 : 131,
          y = rank2 === 1 ? -68 : -114;
        at(x, y, 0, rank2 === 1 ? 0.62 : 0.83, () => {
          fill('M-25 -9L-8 -8Q0 -38 19 -20L24 -14L38 -11L24 -9Q17 22 -12 8Z', ivory, 2.7);
          disk(11, -16, 3, deep);
          moving(-2, -5, 0, 1, [-44, -40, 50, 54], hinge(0, 0, rank2 === 1 ? 0.18 : 0.81, 7), () =>
            fill('M0 2Q-33 6 -39 -27Q-16 -26 0 2Z', mid, 2.4)
          );
        });
      }
      const tips = [
        [-62, -93],
        [17, -118],
        [100, -72],
        [-132, -60],
        [54, -55],
        [-10, -67],
        [-82, -46],
        [68, -110],
        [137, -48],
        [-53, -116],
      ];
      if (blooming) {
        const n = [0, 0, 1, 3, 4, 6, 8, 10][rank2 - 1];
        for (const [i, [x, y]] of tips.slice(0, n).entries()) {
          const k = (i === 0 ? 1 : 0.57 + 0.13 * (i % 2)) * (1 - 0.055 * (rank2 - 3));
          pearl(x, y, 31 * k, deep, 1.6);
          blossom(x, y, k, i < 3);
        }
        if (rank2 >= 4 && rank2 <= 6) butterfly(151, -102, 0.76);
        if (rank2 >= 5) {
          moving(-117, -35, 0, 0.81, [-45, -3, 90, 107], hinge(0, 0, 0.25, 2.7), () => {
            stroke('M-29 0V90M29 0V90', 4);
            fill('M-40 89H40L37 101H-37Z', gold, 3);
          });
        }
        if (rank2 >= 6) drift('petal');
        if (rank2 >= 7) bench();
      } else {
        const count = rank2 * 2 - 1;
        for (const [i, [x, y]] of tips.entries()) {
          if (i < count) fruit(x, y, 1 + 0.1 * (i % 2));
          else if (i < 7) blossom(x, y, 0.41);
        }
        if (rank2 <= 3) bench();
        if (rank2 >= 3) {
          stroke('M-189 47L-129 -20M-158 51L-98 -16', 4);
          for (let i = 0; i < 5; i++) stroke('M' + (-178 + 10 * i) + ' ' + (35 - i * 11) + 'l30 3', 3);
        }
        if (rank2 >= 4) basket(157, 27, rank2 === 5 ? 6 : 2);
        if (rank2 >= 3) drift('leaf');
      }
    });
  }
  function fruit(x, y, k) {
    moving(x, y, 0, k, [-23, -4, 46, 52], hinge(0, 0, 0.15, 2.2, x), () => {
      stroke('M0 0L-1 16', 3.5);
      fill('M-1 11C-32 2 -21 47 0 40C24 47 29 2 -1 11Z', gradient(10, 42, bright, shade2), 3.2, glint);
      stroke('M-7 16Q-14 18 -12 26', 3.3, glint);
      fill('M0 8Q8 -6 18 0Q14 9 0 8Z', deep, 2);
    });
  }
  function basket(x, y, count) {
    at(x, y, 0, 0.91, () => {
      stroke('M-39 4C-40 -58 40 -58 39 4', 5);
      for (const [u, v] of [
        [-16, -1],
        [15, -3],
        [0, -14],
        [-24, -17],
        [24, -14],
        [4, -28],
      ].slice(0, count))
        pearl(u, v, 11, bright);
      fill('M-47 0H47L35 34H-35Z', deep, 3);
      stroke('M-42 11H42M-38 23H38M-24 1L-19 34M24 1L19 34M0 0V34', 2.6);
    });
  }
  function shelf(x, y, k, rows) {
    at(x, y, 0, k, () => {
      fill('M-51 0V-' + rows * 36 + 'H51V0Z', deep, 4);
      for (let j = 0; j < rows; j++)
        at(0, -36 * j, 0, 1, () => {
          for (let i = 0; i < 7; i++)
            at(-43 + i * 14, 0, i === 6 ? -0.2 : 0, 1, () => {
              const h = 21 + ((i * 7 + j * 5) % 11);
              fill('M-5 -3V-' + h + 'h10V-3Z', [shade2, ivory, bright, haze][(i + 2 * j) % 4], 1.8);
              stroke('M-4 -11H4', 2, i % 4 === 1 ? bronze : glint);
            });
          stroke('M-54 0H54', 4);
        });
    });
  }
  function readingRoom(rank2) {
    if (rank2 >= 3) {
      fill('M-72 0V-51L-10 -101L55 -62H72V0Z', deep, 3.5);
      if (rank2 >= 4) {
        fill('M36 -73V-109H51V-73Z', haze);
        stroke('M33 -109H54', 4);
      }
      fill(
        'M-86 -46L-10 -116L35 -79L75 -78L88 -50H48L-10 -92L-72 -46Z',
        gradient(-116, -48, bright, shade2),
        3.5
      );
      stroke('M-79 -46L-10 -105L50 -50M40 -66H78', 2, glint);
      pearl(-10, -66, 12, rank2 >= 4 ? ivory : haze, 3);
      stroke('M-10 -77V-55M-21 -66H1', 2, bronze);
    }
    if (rank2 >= 2) shelf(-18, -1, rank2 >= 5 ? 0.65 : 0.82, rank2 > 2 ? 2 : 1);
    if (rank2 >= 3) {
      fill('M28 -1V-24A12 12 0 0 1 52 -24V-1Z', rank2 >= 5 ? ivory : haze, 3);
      stroke('M40 -34V-3M29 -19H51', 2, bronze);
    }
    if (rank2 >= 5) {
      fill('M-63 -38H-51V-13H-63Z', ivory, 2);
      stroke('M-63 -25H-51', 1.8, bronze);
    }
    fill('M-91 -2H93L86 7H-84Z', gold, 2);
    stroke('M-64 7L-20 29M63 7L13 31', 5);
    stroke('M-66 7L-92 57M-40 7L-66 57', 3.5);
    for (let i = 1; i <= 5; i++) stroke('M' + (-66 - i * 5) + ' ' + (7 + i * 10) + 'h26', 2.8);
  }
  function stacks(stage2, rank2) {
    const eternal = stage2 === 5;
    const room = eternal ? 8 : rank2;
    if (eternal) {
      forest(rank2);
      fill('M-54 45Q-22 24 -19 7H19Q16 35 54 45L0 ' + (bookY + 8) + 'Z', gold, 1.8);
      stroke('M-7 20L-9 42M13 35L1 ' + (bookY - 1), 2.8, bronze);
    } else {
      if (rank2 <= 3) moon(-127, -97, 38);
      lakeside();
    }
    const wide = eternal ? 0.84 : 1;
    at(0, -6, 0, wide, () => {
      canopy(-8, -111, 1.19, bright);
      canopy(-74, -86, 1.09, mid);
      canopy(83, -95, 1.13, glow);
      canopy(-121, -45, 0.91, bright);
      canopy(127, -59, 0.84, mid);
      trunk();
      stroke('M-10 5Q-105 10 -154 -50M10 11Q124 -22 146 -54', 7);
      for (const [x, y, a] of [
        [-109, -34, -0.8],
        [-74, -67, 0.1],
        [106, -47, 0.9],
        [86, -74, 0.65],
        [-98, -36, 0.54],
      ])
        leaf(x, y, a, 0.54, shade2);
      for (const sign of [-1, 1]) {
        flutter(112 * sign, -47, 0.88 * sign, 0.68, sign);
        if (room >= 6 + (sign > 0 ? 1 : 0)) {
          shelf(113 * sign, -4, 0.66, 2);
          at(114 * sign, -52, 0, 0.5, () => roof(0, 1));
        }
      }
      if (room <= 2) {
        for (const [x, y] of [
          [-125, -68],
          [79, -96],
          [6, -119],
          [108, -53],
          [-65, -93],
        ])
          fruit(x, y, 0.75);
        basket(152, 11, 6);
      }
      readingRoom(room);
      if (room >= 4) lamp(-107, -13, 0.69, 1);
      if (room >= 5) lamp(114, -12, 0.7, 2);
      if (room >= 8) {
        lamp(-161, -46, 0.58, 0);
        lamp(157, -43, 0.58, 3);
        if (!eternal || rank2 < 5) {
          pearl(-10, -123, 24, deep, 3.2);
          at(-10, -122, 0, 0.87, () =>
            fill('M0 -8Q-9 -16 -20 -12V9Q-9 5 0 13Q9 5 20 9V-12Q9 -16 0 -8Z', ivory, 2)
          );
        }
      }
    });
    if (room >= 4) fireflies();
    if (eternal && rank2 === 5) {
      at(0, -146, 0, 0.83, () => {
        cover(() => fill('M-34 26L-48 -22L-19 -5L0 -34L19 -5L48 -22L34 26Z', gold, 3, glint));
        stroke('M-33 15H33', 3, bronze);
        fill('M0 -17L10 -3L0 10L-10 -3Z', deep, 2.5);
        for (const x of [-47, 0, 47]) disk(x, x ? -22 : -34, 3.9, ivory);
      });
    }
  }
  function forest(rank2) {
    fill('M-230 24Q-147 -28 -46 19T229 16Q120 73 0 54Q-125 79 -230 24Z', haze, 2.5);
    if (rank2 >= 4) {
      for (const x of [-1, 1]) {
        pine(x * 140, 20, 0.94);
        pine(x * 198, 22, 0.76);
        if (rank2 === 5) {
          pine(x * 93, -35, 0.89);
          pine(x * 211, 21, 0.43);
        }
      }
    }
    for (const sign of [-1, 1]) {
      if (rank2 === 1) {
        at(sign * 164, 32, 0, 0.61, () => {
          stroke('M0 0L0 -46', 6);
          leaf(0, -18, -1, 0.92);
          flutter(0, -34, 0.71, 1, sign);
        });
        continue;
      }
      at(sign * 166, 26, 0, [0, 0, 0.43, 0.57, 0.68, 0.75][rank2], () => {
        canopy(0, -81, 1.1, mid);
        canopy(-41, -56, 0.79, bright);
        canopy(42, -56, 0.76, bright);
        at(0, -42, 0, 0.7, trunk);
        if (rank2 >= 3) shelf(0, -4, 0.69, rank2 === 5 ? 3 : 2);
        if (rank2 >= 4) {
          at(0, rank2 === 5 ? -80 : -56, 0, 0.54, () => roof(0, 1));
          lamp(sign * 49, -42, 0.72, sign);
        }
      });
    }
    if (rank2 >= 3)
      mirror(() => {
        stroke('M67 6Q116 45 166 9M67 -9Q117 28 166 -6', 3);
        for (let i = -2; i <= 2; i++) at(117 + 17 * i, 9 - 3 * i * i, 0, 1, () => stroke('M0 0V16', 2));
      });
    if (rank2 === 5) {
      for (let i = 0; i < 7; i++) {
        const angle = (i - 3) * 0.31;
        if (i === 3) continue;
        moving(
          186 * sin4(angle),
          -16 - 150 * cos4(angle),
          0,
          1,
          [-13, -13, 26, 26],
          (t, s) => {
            const k = 1 + 0.28 * s * sin4(3 * t + i);
            return { sx: k, sy: k };
          },
          () => star(0, 0, 10)
        );
      }
    }
  }
  specks();
  if (growing && stage === 1) sapling(rank);
  else if (growing && (stage === 2 || stage === 3)) orchard(stage, rank);
  else if (growing && stage >= 4) stacks(stage, rank);
  else if (sprout) seedling();
  else beginnings();
  cover(book);
  if (cosmos) {
    mirror((sign) =>
      at(0, bookY + 3, 0, 1, () => {
        part(
          [-3, -51, 104, 56],
          (t, s) => ({ angle: -s * (0.11 + 0.1 * sin4(2.8 * t + sign * 0.3)), sy: 1 + 0.1 * s * sin4(t * 3) }),
          () => {
            fill('M0 0Q43 -32 98 -33L86 -45Q38 -42 0 0Z', bright, 2.5, glint);
          }
        );
      })
    );
  }
  caption();
}

// eggs.js
const gaps = [7, 30, 90, 180, 365];
const entries = [
  ['ocean', '周末远航', 'WEEKEND', '周末累计阅读 120 分钟', '忙碌之外，还有自己的远方。', '154c72', '65e4de'],
  ['star', '沉浸星河', 'DEEP SPACE', '单日累计阅读 180 分钟', '一抬头，已经漫天星光。', '493566', 'f8c36c'],
  ['dust', '书架积灰', 'DUST OFF', 7, '你终于想起我了。', '42325c', 'eac4ff'],
  ['sleep', '冬眠结束', 'AWAKE', 30, '睡得还好吗？', '243668', 'ffbf70'],
  ['dino', '远古读者', 'JURASSIC', 90, '考古队终于找到你了。', '125451', 'a8dc82'],
  ['ghost', '失踪人口回归', 'FOUND', 180, '差点就要登寻人启事了。', '3b2863', 'c4b5ff'],
  ['relic', '文物出土', 'RELIC', 365, '这本书已经具有历史价值。', '614337', 'fcb457'],
  ['fish', '摸鱼大师', 'ON A BREAK', '连续 5 天每天有阅读且不足 5 分钟', '重在参与。', '164969', 'ff985a'],
  ['minute', '极限打卡', 'ONE MINUTE', '单日只读了 1 分钟', '来都来了。', '52214a', 'fb9dae'],
  [
    'sprint',
    '突然上进',
    'TURBO',
    '前一天读了不到 10 分钟，次日超过 3 小时',
    '今天受什么刺激了？',
    '42235d',
    'ff9a3e',
  ],
  [
    'sofa',
    '周末特种兵',
    'WEEKEND PRO',
    '同一个周末累计阅读 8 小时',
    '别人出去玩，你在精神旅行。',
    '1c465b',
    'e87565',
  ],
  ['spark', '新年第一页', 'FIRST PAGE', '01-01', '新年的第一行，写给自己。', '172963', 'ffbe44', 15, '元旦'],
  ['feast', '岁岁有书', 'REUNION', 'eve', '人间烟火，书里团圆。', '802537', 'ffbf62', 20, '除夕'],
  [
    'luck',
    '开卷大吉',
    'GOOD LUCK',
    'spring',
    '新岁第一卷，好运藏在字里行间。',
    'a52426',
    'ffd45b',
    10,
    '正月初一',
  ],
  [
    'tangyuan',
    '灯火阑珊',
    'LANTERNS',
    'lantern',
    '月亮和汤圆都圆了，这一页也读完了。',
    '8b3453',
    'ffe7ba',
    15,
    '元宵节',
  ],
  ['rosebud', '书中情人', 'DEAR YOU', '02-14', '书里有人，等你赴约。', '802046', 'ff95ae', 14, '情人节'],
  ['joker', '今天不骗人', 'NO JOKE', '04-01', '真的读了四十一分钟，没骗你。', '452764', 'ffaa55', 41, '愚人节'],
  [
    'globe',
    '以书为友',
    'BOOK DAY',
    '04-23',
    '一本书，带你去另一个世界。',
    '124474',
    '63dbac',
    42,
    '世界读书日',
  ],
  [
    'dragon',
    '粽有书香',
    'DRAGON BOAT',
    'dragon',
    '划过千行字，拆开一枚粽子。',
    '125351',
    'a2e874',
    15,
    '端午节',
  ],
  [
    'palace',
    '千里共婵娟',
    'MOONLIGHT',
    'autumn',
    '明月照书页，也照远方的人。',
    '2c366a',
    'ffdc83',
    20,
    '中秋节',
  ],
  ['pumpkin', '万圣奇遇', 'TRICK OR READ', '10-31', '不给糖也读书。', '422261', 'ff963c', 30, '万圣夜'],
  ['sleigh', '圣诞来信', 'NOEL', '12-25', '给你的礼物，藏在下一页。', '0d4d44', 'ff6558', 25, '圣诞节'],
  [
    'hourglass',
    '最后一页',
    'LAST PAGE',
    '12-31',
    '合上这一年，留一枚书签给明天。',
    '253255',
    'ffbe58',
    30,
    '跨年夜',
  ],
  ['trio', '三生有幸', 'TRIPLE', '单日恰好阅读 33 分钟', '三颗幸运星，落在同一页。', '40356a', 'e5adf4'],
  ['six', '六六大顺', 'LUCKY SIX', '单日恰好阅读 66 分钟', '连骰子也站在你这边。', '882a36', 'ffcc71'],
  ['fortune', '一路发发', 'FORTUNE', '累计阅读 888 小时', '知识是你攒下的第一桶金。', '693021', 'ffbe4b'],
  [
    'heart',
    '书海告白',
    'I LOVE BOOKS',
    '累计阅读 520 小时',
    '这封情书，你写了五百二十个小时。',
    '792445',
    'ff8d9e',
  ],
  ['knot', '一生一世', 'FOREVER', '累计阅读 1314 小时', '书页翻过，约定还在。', '722d26', 'ff9962'],
  [
    'leap',
    '时间旅行者',
    'LEAP DAY',
    '闰年 2 月 29 日有阅读',
    '在多出来的一天，借到一段时光。',
    '173955',
    '68cdeb',
  ],
  ['perfect', '完美主义者', 'PERFECT', '自然月内每天都有阅读', '一整个月，没有一格空白。', '125449', 'a2dfab'],
];
const eggs = entries.map(([key, name, top, condition, message, base2, trim, minutes, label], i) => ({
  key,
  pattern: 'egg_' + key,
  name,
  top,
  condition,
  message,
  enamel: '#' + base2,
  accent: '#' + trim,
  minutes,
  label,
  group: i < 2 ? '经典' : minutes ? '节日' : i < 11 ? '趣味' : '巧合',
  metal: i < 2 ? 'black' : minutes ? 'rose' : i < 11 ? 'violet' : 'champagne',
}));
const byKey = new Map(eggs.map((e) => [e.key, e]));
function eggOf(m) {
  if (!m.id?.startsWith('secret-')) return;
  const e = byKey.get(m.id.split('-')[1]);
  if (e && m.id === 'secret-' + e.key + (e.minutes ? '-' + m.issue?.slice(0, 4) : '')) return e;
}
const dayMs = 864e5;
const shift = (day, n) => new Date(Date.parse(day) + n * dayMs).toISOString().slice(0, 10);
// WebViews without a Chinese calendar can still display the studio editions.
// Each row gives Spring Festival, Dragon Boat Festival, and Mid-Autumn Festival.
const festivalTable = [
  '01-25 06-25 10-01', // 2020
  '02-12 06-14 09-21', // 2021
  '02-01 06-03 09-10', // 2022
  '01-22 06-22 09-29', // 2023
  '02-10 06-10 09-17', // 2024
  '01-29 05-31 10-06', // 2025
  '02-17 06-19 09-25', // 2026
  '02-06 06-09 09-15', // 2027
  '01-26 05-28 10-03', // 2028
  '02-13 06-16 09-22', // 2029
  '02-02 06-05 09-12', // 2030
  '01-23 06-24 10-01', // 2031
  '02-11 06-12 09-19', // 2032
  '01-31 06-01 09-08', // 2033
  '02-19 06-20 09-27', // 2034
  '02-08 06-10 09-16', // 2035
  '01-28 05-30 10-04', // 2036
  '02-15 06-18 09-24', // 2037
  '02-04 06-07 09-13', // 2038
  '01-24 05-27 10-02', // 2039
  '02-12 06-14 09-20', // 2040
];
const festivals = new Map();
function lunarDates(year) {
  if (festivals.has(year)) return festivals.get(year);
  // Some ICU builds place the 2027 new moon on Feb 7. Use the published
  // civil dates (Hong Kong Observatory, 2027 calendar) on every platform.
  if (year === 2027) return tableDates(year);
  const fmt = new Intl.DateTimeFormat('en-u-ca-chinese', {
    timeZone: 'Asia/Shanghai',
    month: 'numeric',
    day: 'numeric',
  });
  if (fmt.resolvedOptions().calendar !== 'chinese') throw Error('当前浏览器缺少农历支持');
  const dates = {},
    keys = { '1-1': 'spring', '1-15': 'lantern', '5-5': 'dragon', '8-15': 'autumn' };
  for (let d = year + '-01-15'; d <= year + '-10-15'; d = shift(d, 1)) {
    const fields = Object.fromEntries(fmt.formatToParts(new Date(d)).map((p) => [p.type, p.value]));
    const key = keys[fields.month + '-' + fields.day];
    if (key) dates[key] = d;
  }
  if (!dates.spring || !dates.lantern || !dates.dragon || !dates.autumn) throw Error('农历日期不可用');
  dates.eve = shift(dates.spring, -1);
  festivals.set(year, dates);
  return dates;
}
function tableDates(year) {
  const row = festivalTable[year - 2020];
  if (!row) return {};
  const [spring, dragon, autumn] = row.split(' ').map((s) => year + '-' + s);
  const dates = { spring, dragon, autumn, eve: shift(spring, -1), lantern: shift(spring, 14) };
  festivals.set(year, dates);
  return dates;
}
function festivalDates(year) {
  try {
    return lunarDates(year);
  } catch {
    return tableDates(year);
  }
}
function hiddenDesigns(year, base2) {
  const dates = festivalDates(year);
  return eggs
    .map((e, i) => {
      const { key, minutes, label, condition, name, pattern, top, message, enamel, metal } = e;
      const issue = minutes ? (condition.includes('-') ? year + '-' + condition : dates[condition]) : '';
      if (minutes && !issue) return null;
      const description = minutes
        ? label + '当天阅读至少 ' + minutes + ' 分钟'
        : typeof condition === 'number'
          ? '停读满 ' + condition + ' 天后重新阅读'
          : condition;
      const tones = ['#652b51', '#183f56', '#6a3129', '#46386b', '#0b504a', '#772542'];
      const glaze = minutes && year !== 2026 ? tones[(year + i) % tones.length] : enamel;
      return {
        ...base2('secret', key + (minutes ? '-' + year : ''), i + 1),
        name,
        pattern,
        issue,
        top,
        message,
        enamel: glaze,
        metal,
        description,
        bottom: minutes
          ? year + '  •  ' + issue.slice(5).replace('-', ' / ')
          : ['DISCOVERY', 'WILD CARD', 'LUCKY FIND'][i < 2 ? 0 : i < 11 ? 1 : 2],
        weekend: key === 'ocean' ? 120 : 0,
        peak: key === 'star' ? 180 : 0,
        minutes: ({ fortune: 888, heart: 520, knot: 1314 }[key] || 0) * 60,
      };
    })
    .filter(Boolean);
}
function findEgg(m, rows, through) {
  const e = eggOf(m);
  if (!e || m.weekend || m.peak || m.minutes) return null;
  return discoveryDay(e, m.issue, rows, through);
}
function discoveryDay(e, issue, rows, through) {
  const exact = { minute: 1, trio: 33, six: 66 }[e.key];
  let previous = '',
    prevSec = 0,
    run = 0;
  for (const [day, sec] of rows) {
    if (day > through) break;
    if (e.minutes) {
      if (day === issue && sec >= e.minutes * 60) return day;
      if (day > issue) break;
      continue;
    }
    if (exact) {
      if (day < through && Math.floor(sec / 60) === exact) return day;
      continue;
    }
    const elapsed = previous ? (Date.parse(day) - Date.parse(previous)) / dayMs : 0;
    if (
      typeof e.condition === 'number' &&
      elapsed > 7 &&
      gaps.reduce((last, n) => (elapsed > n ? n : last), 0) === e.condition
    )
      return day;
    if (e.key === 'fish') {
      run = sec < 300 ? (elapsed === 1 ? run + 1 : 1) : 0;
      if (day < through && run >= 5) return day;
    }
    if (e.key === 'sprint' && elapsed === 1 && prevSec < 600 && sec > 10800) return day;
    if (e.key === 'sofa') {
      const dow = new Date(day).getUTCDay();
      if ((dow === 6 && sec >= 28800) || (dow === 0 && sec + (elapsed === 1 ? prevSec : 0) >= 28800))
        return day;
    }
    if (e.key === 'leap' && day.endsWith('-02-29')) return day;
    if (e.key === 'perfect') {
      run = elapsed === 1 ? run + 1 : 1;
      if (run >= Number(day.slice(8)) && shift(day, 1).endsWith('-01')) return day;
    }
    previous = day;
    prevSec = sec;
  }
  return '';
}

// months.js
const months = [
  ['crane', '雪野仙鹤', '#203e67', '#b7e4f2', '读过寒夜，白鹤飞向新岁。'],
  ['festival', '花灯照夜', '#82233e', '#ffae46', '灯下读过的故事，点亮了这个月。'],
  ['kite', '纸鸢乘风', '#116668', '#f1c15a', '好奇心牵着你，飞过又一页。'],
  ['parasol', '杏雨江南', '#405d82', '#ff9290', '檐外春雨细，伞下书香长。'],
  ['wisteria', '紫藤垂香', '#49386e', '#d198f6', '花影在书页上，春天在字里行间。'],
  ['lotus', '小荷初绽', '#0a6556', '#ffadad', '一瓣一瓣，读到夏日深处。'],
  ['carp', '锦鲤戏水', '#125279', '#ff7644', '愿你在书海里游得自在。'],
  ['balloon', '云端远行', '#363777', '#ffac62', '翻开书，世界就在脚下。'],
  ['osmanthus', '桂影满月', '#132e56', '#ffd478', '花香过窗，月光落在读过的那一页。'],
  ['ginkgo', '银杏流金', '#225148', '#ffd34f', '拾一片金秋，为这个月作书签。'],
  ['migration', '雁过千山', '#633251', '#ff9566', '雁阵南去，书中的山水留在心里。'],
  ['express', '冬夜列车', '#163954', '#81deca', '这一年的故事，载你驶向下一站。'],
].map(([pattern, name, enamel, accent, message]) => ({ pattern, name, enamel, accent, message }));
const monthArt = Object.fromEntries(months.map((m) => [m.pattern, m.name]));
const accents = Object.fromEntries(
  [...months, ...eggs, ...Object.values(hourArt)].map((m) => [m.pattern, m.accent])
);
function paintMonth(id, { ctx, part, cover, path, disk, line, star, ink, gold, glint, dark }) {
  const { sin: sin4, cos: cos4, PI: PI4 } = Math;
  const sea = ink(85, 255, 97),
    sky = ink(66, 255, 110),
    jet = ink(75, 255, 77);
  const accent = ink(108, 255, 247),
    shade2 = ink(83, 255, 178),
    pearl = ink(140, 38, 215);
  const at = (x, y, r, a, fn) => {
    const c = ctx();
    c.save();
    c.translate(x, y);
    c.rotate(a);
    c.scale(r, r);
    fn();
    c.restore();
  };
  const fill = (d, color2 = accent, w = 4, edge = gold) => {
    path(d, color2);
    if (w) path(d, edge, w);
  };
  const stroke = (d, w = 3, col = glint) => path(d, col, w);
  const orb = (x, y, r, color2 = accent) => {
    disk(x, y, r, color2);
    disk(x, y, r, gold, 4);
  };
  const hills = () => {
    fill('M-288 8L-175 -62L-119 -24L-48 -75L18 -11L131 -70L264 -4V290H-288Z', sea, 3);
    fill('M-287 23Q-153 -32 -48 39T284 -12V290H-287Z', jet, 3);
    stroke('M-246 85Q-151 4 -13 66T246 57', 3, gold);
  };
  const lake = () => {
    fill('M-260 65Q-169 33 -90 61T94 58T262 60V290H-260Z', jet, 3);
    for (let i = 0; i < 6; i++)
      stroke('M-251 ' + (70 + i * 15) + 'q46 -15 92 0t92 0t92 0t92 0t92 0t92 0', 2, i % 2 ? sky : gold);
  };
  const floret = (x, y, r, col = accent) =>
    at(x, y, r, 0, () => {
      for (let i = 0; i < 5; i++)
        at(0, 0, 1, (2 * PI4 * i) / 5, () => fill('M0 0Q-26 -28 -6 -35L0 -31L6 -35Q26 -28 0 0', col, 2));
      disk(0, 0, 7, glint);
    });
  const leaf = (x, y, r, a, col = sky) =>
    at(x, y, r, a, () => {
      fill('M0 0Q-34 -58 0 -96Q37 -54 0 0', col, 3);
      stroke('M0 0L0 -78M0 -41L-11 -57', 2);
    });
  const skyPath = ctx().createLinearGradient(0, -204, 0, 180);
  skyPath.addColorStop(0, jet);
  skyPath.addColorStop(0.67, sky);
  skyPath.addColorStop(1, sea);
  path('M-282 -276H282V276H-282Z', skyPath);
  for (let j = 0; j < 41; j++)
    disk(((j * 137) % 390) - 195, -153 + ((j * 71) % 216), 1.2 + (j % 3) * 0.65, glint);
  for (const [x, y, r] of [
    [-159, -79, 10],
    [146, -108, 14],
    [-95, -142, 8],
    [181, -52, 6],
  ])
    star(x, y, r);
  switch (id) {
    case 'crane':
      orb(55, -67, 84, shade2);
      lake();
      stroke('M-76 117L-30 25M-29 121L-12 15', 5);
      fill(
        'M-147 25Q-80 -30 14 -8C73 -20 -36 -74 41 -124Q72 -147 93 -125L165 -112L88 -111C52 -125 13 -94 56 -56C137 12 49 57 -4 44Z',
        pearl,
        5
      );
      fill('M89 -125L166 -111L89 -111Z', gold, 2);
      disk(75, -122, 5, jet);
      for (const x of [-180, -162, 149, 171])
        at(x, 122, 1, x * 88e-5, () => {
          stroke('M0 0V-76M0 -21L-13 -40M0 -36L11 -56', 3);
          stroke('M0 -68V-93', 8, gold);
        });
      part([-163, -79, 194, 134], hinge(10, 6, 0.16, 1.85), () => {
        fill('M12 8Q-50 -67 -155 -49L-106 -24L-150 -21L-106 -5L-130 8Q-56 40 12 8Z', sea);
        stroke('M-139 -45Q-35 -26 3 8M-114 -21Q-57 2 -9 11M-103 5Q-69 21 -23 14', 3);
      });
      break;
    case 'festival':
      stroke('M-205 -87Q0 -141 205 -87', 5);
      for (const [x, y, r] of [
        [-135, -21, 0.54],
        [135, -21, 0.54],
        [0, -10, 1],
      ]) {
        at(x, y, r, 0, () => {
          line(0, x ? -178 : -132, 0, -108, gold, 4);
          part([-96, -118, 192, 305], hinge(0, -108, 0.13, 2.3, x / 96), () => {
            orb(0, -15, 91, shade2);
            fill('M-36 -98Q-113 -11 -36 69H36Q113 -11 36 -98Z');
            stroke('M-11 -97Q-38 -13 -11 68M11 -97Q38 -13 11 68', 3);
            fill('M-42 -109H42V-96H-42ZM-42 66H42V79H-42Z', gold);
            line(0, 81, 0, 125, gold, 6);
            orb(0, 104, 10);
            fill('M0 116L16 161H-16Z', shade2);
            star(0, -14, 38, 8);
          });
        });
      }
      break;
    case 'kite':
      hills();
      for (const [x, y, r] of [
        [-127, 41, 0.57],
        [-84, 8, 0.36],
        [131, 64, 0.66],
      ])
        at(x, y, r, 0, () => {
          fill('M-74 3Q-52 -35 -23 -23C-20 -73 40 -72 43 -24Q72 -29 86 3Z', sky, 4);
          stroke('M-41 16H67', 3);
        });
      stroke('M-82 140C-203 -55 -31 122 37 -80', 4);
      at(37, -80, 1, 0.22, () => {
        part([-114, -86, 232, 265], hinge(0, 0, 0.21, 2.9), () => {
          fill('M0 -75L102 0L0 117L-102 0Z');
          fill('M0 -75V0H-102ZM0 0H102L0 117Z', sea, 3);
          stroke('M0 117Q-20 146 7 164', 4);
          fill('M-42 119L21 153L28 128L-38 147Z', shade2);
          stroke('M-77 0L0 -56L77 0L0 93Z', 3, gold);
          star(0, 0, 25);
        });
      });
      break;
    case 'parasol':
      lake();
      stroke('M-40 123L34 -106', 9);
      at(10, -56, 1, 0.3, () => {
        part([-191, -108, 382, 180], hinge(0, 0, 0.105, 1.7), () => {
          fill(
            'M-180 40Q-134 -64 0 -91Q131 -68 180 40Q123 10 90 48Q32 23 0 54Q-37 27 -90 48Q-138 13 -180 40Z',
            accent,
            5
          );
          fill(
            'M-90 48Q-68 -59 0 -91Q-37 -14 0 54Q-34 28 -90 48ZM90 48Q70 -55 0 -91Q112 -45 180 40Q129 15 90 48Z',
            shade2,
            3
          );
          stroke('M-157 14Q-59 -33 0 11Q69 -32 157 14', 3);
          disk(0, -91, 9, gold);
        });
      });
      floret(-106, 76, 1.2);
      floret(99, 31, 0.76);
      break;
    case 'wisteria':
      stroke('M-211 -25Q-141 -147 11 -112T213 -63', 12, gold);
      for (let i = 0; i < 5; i++) {
        const x = (i - 2) * 63,
          len = 221 - 37 * Math.abs(i - 2);
        at(x, -107 + Math.abs(i - 2) * 10, 0.96, 0, () => {
          part([-48, -10, 96, len + 50], branch(i, len, true), () => {
            line(0, 0, 0, len, gold, 4);
            for (let j = 0; j < 9; j++)
              at(0, (j * len) / 9, 1.1 - j * 0.074, j % 2 ? 0.58 : -0.58, () => {
                fill('M0 0Q-40 27 0 53Q40 27 0 0', j % 3 ? accent : shade2, 3);
                stroke('M0 9V28', 2);
              });
          });
        });
      }
      leaf(-143, -80, 0.95, -1.87);
      leaf(109, -82, 0.8, 1.23);
      break;
    case 'lotus':
      lake();
      fill('M-186 79Q-135 1 31 73Q122 1 180 78Q98 139 -12 92Q-114 125 -186 79', sky);
      for (const i of [-3, 3, -2, 2, -1, 1, 0])
        at(0, 69, 1, i * 0.45, () => {
          part([-57, -184, 114, 188], petalPose(0.49 - 0.13 * Math.abs(i)), () => {
            const glaze = ctx().createLinearGradient(0, 0, 0, -175);
            glaze.addColorStop(0, ink(80, 255, 151));
            glaze.addColorStop(0.32, ink(120, 255, i % 2 ? 174 : 198));
            glaze.addColorStop(0.77, ink(133, 255, i % 2 ? 199 : 227));
            glaze.addColorStop(1, ink(116, 255, i % 2 ? 202 : 231));
            fill('M0 0Q-98 -68 0 -175Q98 -68 0 0', glaze, 4);
            stroke('M0 -12Q-28 -83 0 -156', 3);
          });
        });
      at(104, -119, 0.8, -0.31, () =>
        part([-85, -33, 170, 79], floatPose(14, 10, 3), () => {
          fill('M0 0Q-89 -48 -74 -4Q-56 18 0 0Q78 -48 74 -4Q61 17 0 0', pearl, 3);
          stroke('M0 -12V41', 5);
        })
      );
      break;
    case 'carp':
      for (let k = 0; k < 4; k++) disk(-22, 9, 91 + k * 24, k % 2 ? sea : gold, 2);
      for (const i of [0, 1])
        at(0, -6, 1, i * PI4, () => {
          part(
            [-141, -170, 289, 238],
            (t, s) => ({
              angle: 0.52 * s * sin4(1.35 * t),
              steps: 16,
              bend: (x, y) => [s * 11 * sin4(y * 0.043 + t * 5) * Math.max(0, x / 135), 0],
            }),
            () => {
              fill('M57 -79Q122 -88 137 -21L107 -35L96 8Q57 -12 57 -79', i ? pearl : shade2);
              fill('M-128 -18C-145 -121 -22 -163 80 -61Q20 -81 -18 -15Q-81 60 -128 -18Z', i ? pearl : accent);
              stroke('M-80 -89Q-39 -62 -62 4M-50 -104Q-3 -84 -24 -30', 4);
              fill('M-21 -38Q1 -12 34 -28L-7 -64Z', gold, 3);
              disk(-99, -37, 8, jet);
              disk(-97, -39, 3, glint);
            }
          );
        });
      break;
    case 'balloon':
      hills();
      at(0, 0, 0.9, 0, () => {
        part([-117, -164, 234, 308], floatPose(19, 19, 1.54), () => {
          fill('M-43 59C-218 -131 18 -216 87 -107Q144 -47 43 59Z', shade2, 5);
          fill('M-31 59C-148 -184 144 -197 31 59Z', accent);
          fill('M-8 59Q-39 -148 0 -147Q39 -148 8 59Z', sea);
          stroke('M-41 58L-22 99M41 58L22 99M-94 -51Q0 20 94 -51', 5);
          fill('M-33 92H33L24 132H-24Z', gold);
          for (let j = -2; j <= 2; j++)
            at(j * 30, -16 - j * j * 4, 0.9, j * -0.13, () => fill('M-14 0L0 23L14 0Z', j % 2 ? sea : gold, 2));
          star(0, -52, 24, 8);
        });
      });
      break;
    case 'osmanthus':
      orb(4, -31, 120);
      disk(4, -31, 109, glint, 3);
      fill('M-225 101Q-160 64 -55 101Q21 36 201 62L243 115L-188 151Z', sea, 3);
      stroke('M-201 87Q-100 81 -26 12L67 -50M-81 53L-93 -73', 10, gold);
      leaf(-72, 40, 1, -1.58, jet);
      leaf(-88, -8, 0.83, -0.69, sea);
      leaf(17, -15, 0.82, 1.41, jet);
      for (const [x, y, r] of [
        [-93, -65, 0.86],
        [-52, 36, 1],
        [48, -37, 0.88],
        [8, -34, 0.55],
        [99, 68, 0.66],
      ])
        at(x, y, r, 0, () => part([-44, -44, 88, 88], petalPose(0.4 + x * 3e-3), () => floret(0, 0, 1, pearl)));
      break;
    case 'ginkgo':
      stroke('M-80 164Q-76 96 -3 34M-61 114L-116 6M-49 95L97 46', 6);
      for (const [x, y, r, a] of [
        [-103, 34, 0.66, -0.67],
        [84, 59, 0.78, 0.65],
        [0, 53, 1.06, 0],
      ]) {
        at(x, y, r, a, () =>
          part([-128, -181, 256, 190], hinge(0, 0, 0.16, 2.6, a * 2), () => {
            fill(
              'M0 0Q-8 -97 -117 -104Q-122 -144 -72 -145Q-59 -178 -15 -165L0 -119L18 -165Q64 -177 80 -140Q128 -140 118 -104Q21 -97 0 0',
              a ? shade2 : accent,
              5
            );
            for (const i of [-4, -3, -2, -1, 1, 2, 3, 4])
              stroke('M0 -5Q' + i * 9 + ' -99 ' + i * 24 + ' ' + (-159 + Math.abs(i) * 10), 2.6, gold);
          })
        );
      }
      break;
    case 'migration':
      orb(-53, -68, 87);
      hills();
      for (const [x, y, r] of [
        [-128, 75, 0.89],
        [33, 112, 1.1],
        [158, 42, 0.62],
      ])
        at(x, y, r, 0, () => {
          const ridge = 'M-240 62Q-124 48 -31 -76L12 -47L53 -91Q132 14 240 56';
          path(ridge + 'V290H-240Z', sea);
          stroke(ridge, 3, gold);
          fill(
            'M-31 -76L-72 -33L-37 -50L-19 -35L-13 -56L12 -47ZM53 -91L28 -63L45 -67L59 -51L57 -72L91 -45Z',
            shade2,
            1
          );
        });
      for (const [x, y, r] of [
        [3, 0, 0.98],
        [-119, -100, 0.35],
        [90, -117, 0.45],
      ])
        at(x, y, r, 0, () => {
          for (const d of [-1, 1]) {
            ctx().save();
            ctx().scale(d, 1);
            part(
              [-8, -103, 161, 139],
              (t, s) => ({ sy: 1 - s * 0.71 * (0.5 + 0.5 * cos4(4 * t + r)) }),
              () => {
                fill('M0 0Q37 -86 145 -88Q114 -51 49 -26L0 24Z', pearl, 4);
                stroke('M8 3L95 -66', 3);
              }
            );
            ctx().restore();
          }
          fill('M-10 7Q-12 -63 4 -52L12 6L0 41Z', gold);
        });
      break;
    case 'express':
      orb(81, -93, 65, shade2);
      hills();
      for (const x of [-147, -113, 137, 173])
        at(x, 41, 1, 0, () => fill('M0 -127L-30 -62L-13 -67L-43 -13L38 -13L16 -63L31 -61Z', sea, 3));
      stroke('M-262 98H262M-251 106H251', 5);
      part([-174, -64, 344, 161], floatPose(31, 0, 1.5), () => {
        fill('M-166 65V-22H-49V63ZM-32 65V-51H51V-4H92V-47H123V-3L143 14V65Z', jet, 5);
        for (const x of [-151, -119, -87, -16, 15]) fill('M' + x + ' 18v-29h21v29Z', accent, 2);
        stroke('M-46 -51H63M83 -47H132M-164 45H136', 7);
        for (const x of [-134, -79, 0, 48, 104]) {
          orb(x, 71, 19, shade2);
          disk(x, 71, 10, jet);
          disk(x, 71, 4, gold);
        }
        stroke('M-134 70H-79M0 70H104', 4);
        fill('M143 46L163 65H143Z', gold, 2);
        disk(132, 16, 7, accent);
      });
      for (let i = 0; i < 5; i++)
        part(
          [90, -75, 33, 28],
          (t, s) => {
            const u = (t * 0.55 + i / 5) % 1;
            return {
              px: 106,
              py: -61,
              dx: s * (31 * sin4(1.5 * t) - 106 * u),
              dy: -s * 87 * u,
              sx: 1 + u,
              sy: 1 + u,
              alpha: s * sin4(PI4 * u),
            };
          },
          () => disk(106, -61, 12, pearl),
          true
        );
      break;
  }
  cover(() => {
    fill('M-76 116Q-35 102 0 123Q35 102 76 116L83 153Q39 139 0 162Q-39 139 -83 153Z', jet, 5);
    stroke('M-68 124Q-27 113 0 135Q27 113 68 124M-69 134Q-27 123 0 145Q27 123 69 134M0 126V158', 3);
  });
}

// scenes.js
const extraArt = {
  post: '雪中信箱',
  fir: '雾凇银杉',
  ice: '冰湖极光',
  lamp: '长明台灯',
  peaks: '群峰飞瀑',
  hearth: '炉火',
  harp: '里拉琴',
  lantern: '提灯',
  owl: '松枝夜枭',
  bell: '岁末钟声',
  flake: '六角冰晶',
  canopy: '林间光束',
  dew: '荷叶凝露',
  mail: '花束信封',
  wander: '登山客',
  clouds: '云层日光',
  willow: '垂柳石桥',
  lane: '樱花小径',
  nest: '衔枝归燕',
  tea: '早茶与书',
  bookmark: '蝉翼书签',
  butterfly: '春蝶',
  ripple: '珍珠贝',
  pursuit: '向日葵',
  anchor: '港湾船锚',
  whale: '鲸尾',
  constellation: '北斗星河',
  surf: '跃浪海豚',
  buoy: '航标浮灯',
  pages: '海风书页',
  plane: '水上飞机',
  sextant: '航海罗盘',
  dusk: '海上夕照',
  wind: '风车',
  forest: '秋日鹿影',
  rabbit: '桂月白兔',
  letter: '红叶信笺',
  ridge: '层峦宝塔',
  window: '月下花窗',
  journal: '羽笔札记',
  trail: '落叶木径',
  candle: '烛火',
  barn: '谷仓',
  fox: '枫林赤狐',
  ...monthArt,
  ...Object.fromEntries(eggs.map((e) => [e.pattern, e.name])),
  ...Object.fromEntries(treeDies.map((d) => [d.pattern, '阅读之树 · ' + d.motif])),
};
const groups = {
  snow: 'post fir snow peaks owl bell flake crane express',
  petals: 'blossom mail lane butterfly',
  leaves: 'maple letter trail forest ridge fox',
  stars: 'ice moon orbit constellation sextant rabbit window',
  water: 'ship ripple anchor whale wave surf pages dusk',
  beam: 'tower',
  dawn: 'sun canopy clouds pursuit plane',
  object:
    'festival kite wisteria lotus carp balloon osmanthus ginkgo migration sprout willow wheat bookmark barn harp journal flower laurel days wind swallow buoy',
  fire: 'lamp hearth lantern candle tea',
  flight: 'nest wander',
  rain: 'dew parasol',
};
const byMotif = Object.fromEntries(
  Object.entries(groups).flatMap(([key, list]) => list.split(' ').map((id) => [id, key]))
);
for (const die2 of [...eggs, ...treeDies]) byMotif[die2.pattern] = 'object';
function themeEffect(m) {
  if (m.effect === 'auto' || (m.effect === 'beam' && m.pattern !== 'tower')) return byMotif[m.pattern];
  return m.effect;
}
function illustrate(
  id,
  {
    c,
    part: record,
    cover,
    path,
    disk,
    line,
    star,
    tree,
    gold,
    glint,
    dark,
    sky,
    deep,
    eye,
    enamel,
    mist,
    snow,
    ink,
  }
) {
  const plate = c;
  function part(bounds, pose, paint, transient = false) {
    if (c !== plate) return paint();
    record(
      bounds,
      pose,
      (ctx) => {
        const base2 = c;
        c = ctx;
        try {
          paint();
        } finally {
          c = base2;
        }
      },
      transient
    );
  }
  const { sin: sin4, cos: cos4 } = Math;
  const tau3 = 2 * Math.PI;
  const fill = (d, col = gold, edge = dark, w = 3) => {
    path(d, col);
    path(d, edge, w);
  };
  const stroke = (d, w = 4, col = glint) => path(d, col, w);
  const at = (x, y, scale2, angle, fn) => {
    c.save();
    c.translate(x, y);
    c.rotate(angle);
    c.scale(scale2, scale2);
    fn();
    c.restore();
  };
  const mirror = (fn) => {
    for (const s of [-1, 1]) {
      c.save();
      c.scale(s, 1);
      fn(s);
      c.restore();
    }
  };
  const radial = (n, fn) => {
    for (let j = 0; j < n; j++) at(0, 0, 1, (tau3 * j) / n, () => fn(j));
  };
  const ring = (x, y, r, col = deep) => {
    disk(x, y, r, col);
    disk(x, y, r, glint, 4);
  };
  const rays = (x, y, r, R, n = 30) =>
    at(x, y, 1, 0, () => radial(n, (j) => line(0, -r, 0, -R + (j % 2) * 16, gold, j % 2 ? 2 : 4)));
  const hills = () => {
    fill('M-250 2L-131 -90L-27 -19L62 -59L228 5V170H-250Z', mist, glint);
    fill('M-250 -8Q-86 68 0 21T256 -6V190H-250Z', deep, gold);
  };
  const sea = (y = 2) =>
    at(0, y, 1, 0, () => {
      path('M-240 0H240V210H-240Z', deep);
      for (let i = 0; i < 9; i++)
        at((i % 3) * 14, 12 * i, 1, 0, () =>
          stroke(
            'M-265 0q19 -9 38 0t38 0t38 0t38 0t38 0t38 0t38 0t38 0t38 0t38 0t38 0t38 0t38 0',
            i % 2 ? 3 : 2,
            i % 3 ? mist : glint
          )
        );
    });
  const petal = (x, y, r) =>
    at(x, y, r / 30, 0.2, () => {
      part([-38, -38, 76, 76], petalPose((x + 180) / 360 + y * 2e-3), () => {
        radial(5, () => fill('M0 0Q-29 -37 0 -30Q29 -37 0 0', snow, gold, 2));
        disk(0, 0, 7, gold);
      });
    });
  const leaf = (x, y, s, a) =>
    at(x, y, s, a, () => {
      const blade = () => {
        fill('M0 0Q-50 -36 0 -95Q48 -39 0 0');
        stroke('M0 0V-74M0 -33L-15 -54M0 -45L13 -62', 3, dark);
      };
      part([-32, -101, 64, 107], branch(x * 0.07, 95), blade);
    });
  const flame = (x, y, s) =>
    at(x, y, s, 0, () => {
      part([-50, -122, 108, 126], flamePose(116, x * 0.18), () => {
        fill('M0 0Q-56 -11 -20 -77L-17 -47Q5 -73 -6 -116Q75 -32 0 0');
        fill('M0 -5Q-17 -18 4 -54Q28 -18 0 -5', glint);
      });
    });
  const bird = (x, y, r) => at(x, y, r, 0, () => stroke('M-28 -9Q-10 -12 0 4Q9 -11 28 -6', 5));
  const bars = (n, x, y, dx, h) => {
    for (let j = 0; j < n; j++) line(x + dx * j, y, x + dx * j, y + h, dark, 3);
  };
  const crystal = (x, y, r) =>
    at(x, y, r / 115, 0.08, () =>
      radial(6, () => {
        stroke('M0 0V-113M-28 -91L0 -63L28 -91M-21 -52L0 -31L21 -52', 8);
        disk(0, -116, 7, gold);
      })
    );
  for (let j = 0; j < 64; j++) {
    const a = j * 2.4,
      r = 81 + ((j * 73) % 128);
    disk(r * Math.cos(a), r * Math.sin(a), (j % 3) + 1, glint);
  }
  star(-131, -122, 10);
  star(129, -103, 13);
  star(48, -171, 7);
  switch (id) {
    case 'post':
      hills();
      tree(-139, 99, 170);
      tree(149, 90, 130);
      fill('M-16 136V-4H13V136Z');
      fill('M-109 11V-62A48 48 0 0 1 -61 -110H47Q96 -110 96 -60V11Z', gold);
      fill('M-108 7V-61A47 47 0 0 1 -14 -61V7Z', deep, glint);
      stroke('M-80 -53H-42M-53 -113H62Q82 -111 94 -86', 11, snow);
      part([18, -162, 65, 144], hinge(27, -28, 0.45, 1.8), () => {
        stroke('M27 -28V-153H74V-125H28', 9);
      });
      fill('M-89 -25H-28V15H-89ZM-89 -25L-58 1L-28 -25', snow);
      break;
    case 'fir':
      rays(0, -52, 77, 156);
      disk(0, -52, 69, mist);
      for (const x of [-163, -115, 115, 163]) tree(x, 94, 168 - Math.abs(x) * 0.35);
      tree(0, 85, 258);
      for (let j = 0; j < 9; j++) {
        const x = (j % 2 ? -1 : 1) * (17 + j * 4),
          y = -112 + j * 18;
        part(
          [x - 11, y - 6, 22, 12],
          (t, s) => {
            const u = (t * 0.62 + j * 0.36) % 1;
            return {
              dx: Math.sign(x) * s * 38 * u,
              px: x,
              dy: u * u * 109,
              alpha: s * sin4(Math.PI * u),
              sx: 1 - u * 0.65,
            };
          },
          () => {
            disk(x, y, 4, snow);
            disk(x + 6, y, 3, snow);
            disk(x - 5, y - 2, 2, glint);
          },
          true
        );
      }
      star(0, -169, 25, 6);
      for (let j = 0; j < 5; j++)
        at(0, -98 + j * 34, 0.5 + j * 0.14, 0, () => stroke('M-61 0Q0 48 61 0', 5, gold));
      break;
    case 'ice':
      for (let i = 0; i < 2; i++) {
        part(
          [-218, -163, 434, 202],
          (t, s) => ({ dy: s * 10 * sin4(t * 2 + i), dx: s * 22 * sin4(t * 1.3 + i * 0.71) }),
          () => {
            for (let j = i; j < 16; j += 2)
              at(0, j * 5, 1, 0, () =>
                stroke('M-209 -51C-60 -237 -54 -15 24 -118S151 -83 205 -136', 3, j % 4 ? mist : glint)
              );
          }
        );
      }
      cover(() => fill('M-230 2L-142 -49L-103 -11L-18 -34L56 -5L123 -70L235 1V111H-230Z', deep, glint));
      sea(7);
      stroke('M-147 6L-77 41L-126 50L-47 74M84 7L36 33L75 57L0 92', 5, snow);
      star(6, -84, 32, 8);
      break;
    case 'lamp':
      fill('M-112 77L-54 -61H46L99 77Z', mist, gold);
      stroke('M-45 -145H-110V66H33', 12, gold);
      for (const y of [-145, 66]) ring(-110, y, 12);
      fill('M-91 -64L-54 -138H44L85 -64Z');
      stroke('M-83 -75H77M-40 -134L-53 -79M37 -134L51 -79', 4, dark);
      disk(-2, -55, 16, glint);
      part([49, -69, 24, 81], hinge(61, -63, 0.43, 3.7), () => {
        stroke('M61 -63V-7');
        disk(61, -2, 7, gold);
      });
      fill('M-46 31H71V56H-46ZM-56 5H46V31H-56Z', deep, gold);
      break;
    case 'peaks':
      part(
        [49, -155, 86, 84],
        (t, s) => ({ dx: s * 19 * sin4(0.88 * t), dy: -s * 22 * (1 - cos4(0.88 * t)) }),
        () => disk(92, -114, 36, glint)
      );
      fill('M-255 50L-128 -90L-92 -63L-21 -173L48 -88L78 -105L237 55V171H-255Z', deep, gold, 5);
      fill('M-93 -61L-21 -173L46 -88L9 -103L-11 -66L-25 -99L-62 -43L-56 -88Z', snow, glint);
      stroke('M-202 16L-129 -89L-77 -4L-30 -37L15 16L87 -82L166 -13', 6);
      fill('M-32 -28Q52 -2 -27 28Q-68 53 45 102L-65 99Q-120 45 -54 21Q14 1 -32 -28', mist, glint);
      tree(134, 87, 120);
      tree(-153, 83, 104);
      break;
    case 'hearth':
      fill('M-118 93V-97H118V93ZM-135 -96V-120H135V-96Z');
      for (let i = 0; i < 6; i++) line(-116, -78 + i * 29, 116, -78 + i * 29, dark, 3);
      fill('M-81 85V-12A81 71 0 0 1 81 -12V85Z', enamel, glint, 6);
      flame(0, 51, 1);
      flame(-35, 51, 0.58);
      flame(40, 54, 0.43);
      stroke('M-62 51L58 68M-58 71L54 47', 9);
      ring(0, -151, 27);
      stroke('M0 -168V-151L15 -147', 4);
      break;
    case 'harp':
      mirror(() => {
        fill('M0 68Q-83 52 -105 -102L-119 -139L-64 -111Q-74 -58 -49 -6L0 26Z');
        ring(-103, -128, 17, gold);
      });
      stroke('M-86 -87H86M-49 68H49', 13, gold);
      for (let i = -4; i <= 4; i++) {
        const len = 113 - Math.abs(i) * 13;
        at(i * 14, -83, 1, 0, () =>
          part([-4, -2, 8, len + 5], stringPose(i, len), () => line(0, 0, 0, len, glint, 3))
        );
      }
      for (let j = 0; j < 4; j++)
        at(-51 + 34 * j, -95, 1, -0.2, () =>
          part(
            [-11, -27, 26, 37],
            notePose(j),
            () => {
              disk(-2, 0, 6, glint);
              stroke('M3 0V-21L12 -15', 3);
            },
            true
          )
        );
      star(0, -144, 16, 8);
      break;
    case 'lantern':
      stroke('M-42 -118C-90 -226 90 -226 42 -118', 7);
      fill('M-86 -70L0 -136L86 -70ZM-80 -70H80L57 53H-57Z', gold);
      fill('M-58 -59H58L40 38H-40Z', enamel, glint);
      flame(0, 31, 0.7);
      stroke('M-74 54H74M-87 -72H87', 10);
      rays(0, -16, 95, 175, 18);
      break;
    case 'owl':
      stroke('M-180 81Q-2 39 176 73M86 59L170 1', 11, gold);
      fill('M-91 -162L-48 -119Q0 -141 48 -119L91 -162L87 -59Q140 73 0 75Q-140 73 -87 -59Z');
      mirror((side) => {
        ring(42, -65, 43, enamel);
        ring(42, -65, 22, gold);
        part(
          [26, -82, 33, 33],
          (t, s) => ({
            px: 42,
            py: -66,
            dx: side * 6 * s * sin4(t * 2),
            sy: 1 - s * Math.max(0, cos4(t * 3)) ** 46,
          }),
          () => {
            disk(42, -66, 12, eye);
            disk(42 - side * 4, -72, 5, snow);
          }
        );
        stroke('M57 -9Q29 16 65 51M5 20L22 35L38 20', 5, dark);
        stroke('M34 52V70M46 52V70', 6);
      });
      fill('M-18 -35H18L0 -3Z', glint);
      break;
    case 'bell':
      ring(0, -155, 19);
      part([-28, 15, 56, 56], hinge(0, -88, 0.31, 4.3, 0.8), () => {
        disk(0, 43, 24, gold);
      });
      part([-121, -141, 242, 182], hinge(0, -141, 0.16, 4.3), () => {
        fill('M-112 28C-53 -2 -101 -135 0 -135S53 -2 112 28Z');
        stroke('M-108 31H108M-73 -4H73M-55 -88H55', 8, dark);
        star(0, -46, 34, 6);
      });
      mirror(() => stroke('M111 -105Q146 -74 128 -26M135 -123Q178 -72 154 -25', 6));
      break;
    case 'flake':
      part([-137, -186, 274, 270], hinge(0, -52, 0.53, 1.4), () => {
        crystal(0, -52, 123);
        ring(0, -52, 26);
        star(0, -52, 18, 6);
      });
      crystal(-141, 10, 29);
      crystal(150, -31, 31);
      break;
    case 'canopy':
      rays(10, -38, 37, 205, 23);
      disk(10, -38, 32, glint);
      mirror(() => {
        fill('M81 113Q115 15 86 -61L22 -125L86 -91L77 -201H169L124 -74L198 -151L138 -26L147 116Z', deep, gold);
        stroke('M122 74L110 -93M106 -42L62 -93', 5);
        for (let j = 0; j < 9; j++) disk(138 - 13 * j, -140 - (j % 3) * 22, 34, j % 2 ? mist : deep);
        for (let j = 0; j < 6; j++) leaf(57 + j * 20, -126 + j * 7, 0.42, 2.6);
      });
      break;
    case 'dew':
      fill('M-180 5Q-73 -64 76 -29Q219 3 139 58Q23 114 -180 5', mist, gold, 5);
      for (let i = -3; i <= 3; i++) stroke('M8 29L' + i * 46 + ' ' + (i % 2 ? 61 : 4), 3, gold);
      part(
        [-76, -177, 152, 200],
        (t, s) => {
          const p = (t * 0.55) % 1;
          const drop = sin4(Math.PI * p) ** 8;
          return {
            py: 16,
            dy: -s * 36 * drop,
            sy: 1 + s * 0.13 * sin4(tau3 * p) * drop,
            sx: 1 - s * 0.09 * sin4(tau3 * p) * drop,
          };
        },
        () => {
          fill('M0 -168C-12 -119 -117 -36 0 16C117 -36 12 -119 0 -168Z', deep, glint, 7);
          stroke('M-17 -84Q-53 -39 -6 -19', 9, snow);
        }
      );
      ring(97, -9, 17, mist);
      ring(140, 12, 10, mist);
      break;
    case 'mail':
      fill('M-116 -57L0 -146L116 -57V73H-116Z', deep, gold, 6);
      leaf(-18, -24, 0.95, -0.87);
      leaf(20, -21, 1, 0.82);
      for (const [x, y, r] of [
        [-72, -73, 37],
        [63, -83, 46],
        [-17, -118, 44],
        [-7, -51, 54],
      ])
        petal(x, y, r);
      cover(() => fill('M-116 -60L0 12L116 -60V68H-116Z'));
      stroke('M-115 65L-24 -1M115 65L24 -1', 4, dark);
      ring(0, 15, 19);
      star(0, 15, 13);
      break;
    case 'wander':
      hills();
      disk(82, -119, 32, gold);
      stroke('M-233 69L-69 5L7 58L101 -8L235 60', 5);
      disk(-35, -94, 28, glint);
      stroke('M-74 -98H9', 10, gold);
      fill('M-58 -62Q-26 -83 -9 -47L-16 0L27 18L34 79H13L-1 36L-39 20L-76 77H-104L-59 0Z');
      fill('M-63 -62H-93L-109 -5L-69 5Z', deep, glint);
      part(
        [-41, -72, 112, 169],
        (t, s) => {
          const step = (1 - cos4(3.1 * t)) * 0.5;
          return { px: -31, py: -54, angle: -s * 0.32 * step };
        },
        () => {
          stroke('M-31 -54L4 -18L46 -42', 13, gold);
          stroke('M58 -65L29 90', 5);
        }
      );
      tree(142, 84, 116);
      break;
    case 'clouds':
      rays(27, -75, 69, 131, 25);
      ring(27, -75, 57, gold);
      part([-217, -105, 267, 124], floatPose(34, 3, 1.34), () => {
        fill('M-208 11Q-210 -42 -155 -39C-146 -130 -32 -105 -36 -44Q30 -59 43 11Z', mist, glint, 6);
      });
      part([-80, -78, 314, 146], floatPose(-22, 2, 1.34), () => {
        fill('M-67 57Q-65 6 -21 9Q1 -60 64 -24Q135 -96 166 -5Q212 -9 220 57Z', enamel, gold, 6);
      });
      break;
    case 'willow':
      sea(12);
      fill('M-211 44Q0 -155 211 44L160 77Q0 -77 -160 77Z', gold);
      stroke('M-200 8Q0 -182 200 8', 6);
      for (let j = -5; j <= 5; j++) line(j * 32, -86 + j * j * 2.4, j * 32, -44 + j * j * 2.4, glint, 5);
      stroke('M-203 124Q-112 -10 -140 -94Q-147 -171 86 -164', 17, gold);
      for (let j = 0; j < 8; j++) {
        const u = 0.38 + j * 0.087,
          v = 1 - u;
        at(-140 * v * v - 294 * u * v + 86 * u * u, -94 * v * v - 342 * u * v - 164 * u * u, 1, 0, () => {
          const y = 47 + ((j * 27) % 95);
          part([-22, -4, 49, y + 51], branch(j, y, true), () => {
            stroke('M0 0Q26 27 -6 ' + y, 3, gold);
            leaf(-6, y, 0.39, 3.5);
            leaf(5, y * 0.6, 0.3, 2.6);
          });
        });
      }
      break;
    case 'lane':
      fill('M-149 135L-38 -54H38L149 135Z', mist, gold);
      for (let i = 0; i < 6; i++) line(-39 - i * 13, -41 + i * 23, 39 + i * 13, -41 + i * 23, gold, 5);
      mirror(() => {
        stroke('M129 106Q155 11 104 -74L67 -153M107 -57L175 -123', 14, gold);
        for (let j = 0; j < 9; j++) petal(19 + j * 19, -145 + (j % 3) * 24, j % 2 ? 26 : 40);
        for (let j = 0; j < 4; j++) petal(51 + j * 28, 2 + j * 12, 12 + j * 3);
      });
      break;
    case 'nest':
      fill('M-116 -15Q0 3 116 -15Q0 143 -116 -15Z', deep, gold, 7);
      for (let i = 0; i < 6; i++)
        at(0, i * 7, 1 - i * 0.075, (i % 2 ? 1 : -1) * 0.13, () => stroke('M-128 -19Q0 58 128 -19', 5, gold));
      for (const x of [-41, 14, 59]) {
        disk(x, -28, 17, glint);
        fill('M' + x + ' -40l-8 -19l25 18Z');
      }
      part([-148, -173, 293, 150], floatPose(16, 18, 3.1), () => {
        fill('M-137 -115Q-40 -157 8 -114L60 -166L46 -114L133 -95L35 -80Q-2 -48 -18 -85L-62 -46L-44 -96Z');
        stroke('M-87 -71L-3 -91', 3);
        leaf(-62, -76, 0.36, -1.7);
      });
      break;
    case 'tea':
      fill('M26 -41C173 -96 136 46 57 25', deep, glint, 12);
      fill('M-125 -65H74Q72 65 -24 65Q-114 65 -125 -65Z');
      fill('M-123 -63C-124 -93 74 -93 74 -63S-123 -33 -123 -63', deep, glint, 4);
      stroke('M-147 53Q-44 94 125 53', 10);
      for (let j = 0; j < 3; j++)
        at(-76 + j * 43, -95, 1, 0, () =>
          part(
            [-20, -82, 45, 88],
            (t, s) => ({
              dy: -s * 18 * (0.5 + 0.5 * sin4(3 * t + j)),
              steps: 10,
              bend: (x, y) => [s * 9 * sin4(t * 4 + y * 0.071 + j), 0],
            }),
            () => {
              stroke('M0 0C25 -29 -28 -37 6 -74', 5, snow);
            }
          )
        );
      leaf(-38, 33, 0.77, 0.57);
      break;
    case 'bookmark':
      fill('M-89 -116L72 -154L116 58L-46 88Z', deep, glint, 7);
      stroke('M-68 -107L-33 63M-46 -97L54 -121M-31 -66L59 -87M-26 -38L63 -60M-21 -9L72 -31', 4, gold);
      part(
        [-7, -166, 108, 275],
        (t, s) => ({
          steps: 12,
          bend: (x, y) => [s * 19 * Math.max(0, (y + 145) / 245) ** 2 * sin4(3.6 * t - y * 0.012), 0],
        }),
        () => {
          fill('M0 -149L43 -159L93 91L66 68L46 100Z');
          star(44, -23, 23, 6);
        }
      );
      ring(-108, -30, 23);
      stroke('M-99 -54Q-87 -155 11 -154', 6);
      break;
    case 'butterfly':
      mirror(() => {
        part(
          [-6, -154, 166, 230],
          (t, s) => ({ sx: 1 - s * 0.69 * (0.5 + 0.5 * sin4(t * 7)) }),
          () => {
            fill('M0 -40Q49 -162 145 -134Q150 -40 62 -22Q122 -6 86 49Q20 73 0 -40', mist, gold, 8);
            fill('M21 -45Q72 -128 122 -110Q95 -55 21 -45', deep, glint);
            ring(56, 12, 20, gold);
          }
        );
        stroke('M1 -41Q2 -119 39 -136', 5);
        disk(40, -136, 6, gold);
      });
      stroke('M0 -79V29', 14, gold);
      break;
    case 'ripple':
      fill('M-94 46C-233 -109 -85 -186 0 -167C85 -186 233 -109 94 46Z', mist, gold, 6);
      for (let j = -6; j <= 6; j++)
        line(0, 37, Math.sin(j * 0.19) * 147, -Math.cos(j * 0.19) * 146 - 17, gold, 5);
      fill('M-134 17Q0 -53 134 17Q0 142 -134 17Z', deep, glint, 6);
      part(
        [-65, -83, 130, 130],
        (t, s) => ({ dy: -s * 52 * sin4(1.5 * t) ** 4 }),
        () => {
          ring(0, -18, 58, gold);
          disk(-17, -37, 17, snow);
        }
      );
      stroke('M-114 23Q0 86 114 23', 6);
      break;
    case 'pursuit':
      at(0, -55, 1, 0, () => {
        radial(16, (j) =>
          part([-27, -138, 54, 96], petalPose(0.062 * j, -49), () =>
            fill('M-12 -48Q-31 -97 0 -131Q31 -97 12 -48', gold)
          )
        );
        ring(0, 0, 53);
        for (let i = 1; i <= 62; i++) {
          const r = Math.sqrt(i) * 6;
          disk(r * Math.cos(i * 2.4), r * Math.sin(i * 2.4), 3.4, gold);
        }
      });
      leaf(-47, 63, 0.93, -1.34);
      leaf(47, 63, 0.93, 1.34);
      break;
    case 'anchor':
      sea(48);
      ring(0, -133, 31);
      stroke('M0 -103V53M-77 -76H77', 19, gold);
      stroke('M-126 -24Q-94 45 0 56Q94 45 126 -24', 18, gold);
      mirror(() => fill('M103 -26L139 -60L144 -10Z'));
      at(0, -119, 1, 0, () =>
        part([-65, -7, 149, 214], branch(0, 200, true), () =>
          stroke('M23 0C143 101 -103 42 -15 142Q45 168 1 200', 6, snow)
        )
      );
      break;
    case 'whale':
      sea(9);
      part(
        [-179, -139, 358, 198],
        (t, s) => ({ py: 37, angle: 0.18 * s * sin4(t * 2.2), dy: 22 * s * cos4(t * 2.2) }),
        () => {
          fill(
            'M-22 50C-11 -70 -125 -24 -167 -116Q-79 -124 0 -73Q86 -136 169 -110C119 -17 6 -59 23 50Z',
            enamel,
            glint,
            7
          );
          mirror(() => stroke('M2 -49Q85 -104 145 -104M3 -30Q74 -82 114 -79', 5, gold));
        }
      );
      for (let j = 0; j < 14; j++) disk(j * 22 - 139, 6 - ((j * 31) % 34), 4, snow);
      break;
    case 'constellation': {
      const stars = [
        [-141, 14],
        [-108, -63],
        [-52, -80],
        [-15, -54],
        [64, -32],
        [118, -105],
        [36, -129],
        [-15, -54],
      ];
      for (let j = 1; j < stars.length; j++) line(...stars[j - 1], ...stars[j], gold, 3);
      stars.slice(0, -1).forEach(([x, y], i) => {
        part(
          [x - 29, y - 29, 58, 58],
          (t, s) => {
            const pulse = 1 + s * 0.55 * Math.max(0, cos4(t * 3 - i * 0.8)) ** 6;
            return { px: x, py: y, sx: pulse, sy: pulse };
          },
          () => {
            star(x, y, 24, 6);
            disk(x, y, 13, snow, 2);
          }
        );
      });
      stroke('M-147 78Q-6 -16 147 -161M-122 88Q20 7 156 -148', 3, mist);
      break;
    }
    case 'surf':
      sea(39);
      part(
        [-176, -138, 348, 210],
        (t, s) => ({
          dx: 24 * s * sin4(t * 2.4),
          dy: 34 * s * (1 - cos4(t * 2.4)),
          angle: 0.28 * s * sin4(t * 2.4),
        }),
        () => {
          fill(
            'M-138 44Q-127 -19 -103 -53L-143 -87Q-95 -97 -66 -80C-10 -148 95 -143 121 -90L161 -64L104 -62Q45 -78 -5 -21L-21 23L-54 -3Q-82 2 -110 46L-73 57L-163 61Z'
          );
          stroke('M-131 25Q-14 -112 116 -70', 6, snow);
          disk(96, -88, 6, eye);
        }
      );
      break;
    case 'buoy':
      sea(27);
      part([-98, -152, 196, 218], bob, () => {
        fill('M-90 7H90L51 57H-51ZM-64 4L-27 -93H27L64 4Z');
        stroke('M-46 -4L29 -88M46 -4L-29 -88M-79 26H79', 7, dark);
        ring(0, -116, 28);
        star(0, -116, 26, 6);
      });
      break;
    case 'pages':
      sea(40);
      for (let j = 0; j < 3; j++)
        at(-103 + j * 97, 5 - j * 32, 0.78, -0.8 + j * 0.66, () => {
          part(
            [-67, -105, 131, 182],
            (t, s) => ({ py: 47, angle: s * 0.19 * sin4(t * 3 + j), dy: 10 * s * sin4(t * 3.4 + j) }),
            () => {
              fill('M-59 -94Q-2 -73 53 -96L55 50Q0 72 -59 50Z', j === 1 ? gold : mist, glint);
              for (let k = 0; k < 6; k++) stroke('M-41 ' + (-60 + 15 * k) + 'q41 13 76 0', 4, dark);
            }
          );
        });
      break;
    case 'plane':
      sea(50);
      part([-192, -148, 387, 255], floatPose(28, -22, 1.65), () => {
        at(0, -43, 1, -0.3, () => {
          fill(
            'M-162 -54L-106 -13L-31 -19L-94 -111L-50 -111L41 -21Q163 -24 162 1L43 16L-64 110H-105L-33 20L-120 11L-169 34L-139 0Z'
          );
          stroke('M-122 -2H109M127 -37V37', 6, dark);
          stroke('M34 -3H77', 9, deep);
        });
      });
      break;
    case 'sextant':
      at(0, -45, 1, 0.22, () => {
        ring(0, 0, 133);
        ring(0, 0, 119);
        radial(48, (i) => line(0, -112, 0, i % 3 ? -101 : -91, gold, 3));
        part([-116, -116, 232, 232], hinge(0, 0, 0.77, 2.15), () => {
          radial(4, () => {
            fill('M0 -109L26 -8L-26 -8Z');
            fill('M0 -109L26 -8H0Z', mist);
            fill('M19 -20L63 -63L23 -10Z', gold);
          });
          ring(0, 0, 20, gold);
        });
      });
      break;
    case 'dusk':
      disk(0, 5, 120, gold);
      for (let j = 0; j < 6; j++) {
        const y = j * 15 - 78;
        line(-Math.sqrt(14e3 - y * y), y, Math.sqrt(14e3 - y * y), y, sky, 3 + j);
      }
      sea(1);
      for (let i = 0; i < 7; i++) line(-77 + i * 9, i * 11, 77 - i * 9, i * 11, glint, 5);
      bird(-100, -125, 0.84);
      bird(101, -94, 1);
      break;
    case 'wind':
      hills();
      fill('M-67 87L-35 -65H36L74 87Z');
      bars(6, -40, 20, 16, 44);
      at(0, -62, 1, 0.47, () => {
        part([-135, -135, 270, 270], rotorPose, () => {
          radial(4, () => {
            fill('M-4 0L-5 -128L37 -112L19 -38L3 -41L4 0Z', mist, glint, 4);
            for (let i = 0; i < 4; i++) line(1, -51 - i * 17, 21 + i * 3, -51 - i * 17, gold, 3);
          });
          ring(0, 0, 18, gold);
        });
      });
      break;
    case 'forest':
      for (let i = 0; i < 3; i++) mirror(() => tree(117 + i * 33, 88, 143 + i * 23));
      fill('M-57 5L-102 -38L-54 -32L-32 -12Q0 -36 32 -12L54 -32L102 -38L57 5L24 61L0 79L-24 61Z');
      mirror(() => {
        stroke('M24 -11Q115 -52 70 -154M69 -62L122 -100M81 -96L49 -137M57 -41Q35 -69 33 -105', 9, gold);
        part(
          [17, 3, 25, 20],
          (t, s) => ({ py: 13, sy: 1 - s * Math.max(0, cos4(t * 2.53 - 2.3)) ** 38 }),
          () => disk(29, 13, 7, eye)
        );
      });
      disk(0, 52, 11, eye);
      break;
    case 'rabbit':
      ring(0, -51, 134, gold);
      disk(0, -51, 124, mist);
      fill(
        'M-91 50Q-117 -37 -45 -44Q-53 -83 -34 -90Q-88 -173 -55 -164L-7 -110Q16 -184 32 -146L19 -94Q86 -40 18 -32Q79 -20 94 54Z',
        glint
      );
      part(
        [8, -76, 19, 20],
        (t, s) => ({ py: -66, sy: 1 - s * Math.max(0, cos4(t * 3.5 - 1.9)) ** 45 }),
        () => disk(17, -66, 6, eye)
      );
      ring(-90, 22, 23, snow);
      petal(100, 30, 31);
      petal(132, -16, 24);
      break;
    case 'letter':
      at(-11, -38, 1, -0.21, () => {
        fill('M-97 -113H66L101 -76V116H-97Z', mist, gold, 6);
        fill('M66 -113L101 -76H66Z');
        for (let j = 0; j < 6; j++) {
          const y = -66 + j * 26;
          part(
            [-78, y - 6, 132, 12],
            (t, s, clock) => ({
              reveal: 1 - (clock?.amount || 0) * (1 - Math.min(1, Math.max(0, t * 2.1 - j))),
            }),
            () => line(-73, y, 46 - (j % 3) * 21, y, gold, 4)
          );
        }
      });
      leaf(42, 61, 1.42, 0.59);
      leaf(42, 62, 0.87, 1.4);
      break;
    case 'ridge':
      for (let j = 0; j < 4; j++)
        at(j % 2 ? 45 : -37, -46 + j * 32, 1, 0, () =>
          fill('M-300 43L-120 -42L-40 -4L64 -51L186 16L300 -20V119H-300Z', j % 2 ? deep : mist, gold)
        );
      stroke('M-18 -182V19', 6);
      for (let j = 0; j < 3; j++)
        at(-18, -129 + 46 * j, 0.73 + j * 0.19, 0, () => {
          fill('M-42 0H42V51H-42Z', gold);
          bars(5, -30, 9, 15, 32);
          for (const sign of [-1, 1])
            at(sign * 77, 9, 1, 0, () =>
              part([-14, -3, 28, 39], hinge(0, 0, 0.66, 3.8, j + sign * 0.5), () => {
                stroke('M0 0V16', 3, gold);
                fill('M-8 26Q-7 2 0 15Q7 2 8 26Z', gold, glint, 2);
                disk(0, 29, 3, glint);
              })
            );
          fill('M-89 7Q-26 -1 0 -42Q22 -1 89 7Q0 32 -89 7Z', deep, glint);
        });
      break;
    case 'window':
      fill('M-122 -146H122V77H-122Z', deep, glint, 7);
      disk(26, -54, 64, glint);
      stroke('M-122 -104H122M-122 25H122M-79 -144V69M73 -144V69M-23 -144V69', 8, gold);
      stroke('M-136 79Q-138 -22 -5 7L42 -33', 7);
      petal(-79, 5, 26);
      petal(1, -4, 18);
      petal(40, -37, 17);
      break;
    case 'journal':
      fill('M-132 63L-82 -74H111L94 63Z', mist, gold, 7);
      for (let i = 0; i < 5; i++) line(-76 - i * 5, -54 + i * 19, -23 - i * 4, -54 + i * 19, gold, 4);
      part(
        [-78, 18, 98, 39],
        (t, s, clock) => {
          const n = pen(t, s, clock);
          return { reveal: (3 + 89 * n.progress) / 98, alpha: n.ink };
        },
        () => {
          let d = '';
          for (let i = 0; i <= 80; i++) {
            const u = i / 80;
            d += (i ? 'L' : 'M') + (-75 + 89 * u) + ' ' + (42 - 7 * Math.sin(u * tau3 * 5) - 12 * u);
          }
          stroke(d, 5, deep);
        },
        true
      );
      part([-70, -156, 236, 238], pen, () => {
        fill('M-47 61C-8 -105 75 -147 156 -149L122 -75L85 -65L106 -53L26 1Z');
        stroke('M-62 75L127 -128M33 -28L69 -32M7 4L12 -39', 5, dark);
        fill('M-62 75L-54 52L-40 49L-41 62Z', deep, dark, 2);
      });
      break;
    case 'trail':
      hills();
      mirror(() => {
        stroke('M118 109L36 -41M193 50L49 -90', 9, gold);
        for (let j = 0; j < 5; j++) line(51 + j * 29, -95 + j * 28, 48 + j * 15, -13 + j * 23, glint, 5);
        leaf(106, -71, 0.9, 0.68);
        leaf(108, -71, 0.65, -0.41);
      });
      for (let j = 0; j < 8; j++) line(-35 - j * 10, -37 + j * 17, 35 + j * 10, -37 + j * 17, mist, 8);
      break;
    case 'candle':
      rays(0, -88, 66, 114, 22);
      flame(0, -42, 1.08);
      fill('M-51 66V-32H51V66Z', gold);
      fill('M-51 -32Q-35 -44 51 -32V-17Q39 -23 31 19Q19 36 14 -2Q-1 -23 -14 4Q-26 35 -32 -5L-51 -9Z', snow);
      stroke('M-106 32Q0 116 106 32', 13);
      ring(110, 15, 26);
      break;
    case 'barn':
      hills();
      fill('M-109 70V-42L-60 -106H60L109 -42V70Z', gold);
      bars(9, -93, -38, 23, 100);
      fill('M-127 -33L-80 -105L0 -153L80 -105L127 -33Z', deep, glint, 7);
      fill('M-48 72V-18H48V72Z', deep, glint);
      for (const side of [-1, 1])
        at(side * 47, -17, 1, 0, () =>
          part(
            [-54, -5, 108, 101],
            (t, s) => ({ sx: 1 - 0.75 * s * (0.5 - 0.5 * cos4(t * 2)) }),
            () => {
              fill('M0 0h' + -side * 47 + 'v89h' + side * 47 + 'Z', deep, gold);
              stroke('M0 0l' + -side * 47 + ' 44L0 88', 5);
            }
          )
        );
      ring(0, -79, 22);
      for (let i = 0; i < 3; i++)
        at(61 + i * 19, -96 + i * 11, 1, 0, () =>
          part(
            [-5, -7, 10, 14],
            (t, s) => {
              const f = (t * 0.44 + i / 3) % 1;
              return {
                dx: s * (f * 65 + 7 * sin4(t * 3 + i)),
                dy: s * 135 * f * f,
                alpha: s * sin4(Math.PI * f),
                angle: t * 3,
              };
            },
            () => fill('M0 -6Q9 1 0 6Q-9 1 0 -6', glint, gold, 1),
            true
          )
        );
      for (const x of [-124, 118]) {
        ring(x, 21, 36, gold);
        disk(x, 21, 24, deep, 4);
        disk(x, 21, 12, deep, 3);
      }
      break;
    case 'fox':
      fill('M-74 8Q-165 118 22 90C169 70 155 -89 121 -144Q122 -60 62 -34L68 -152L-19 -105L-127 -158L-105 -36Z');
      fill('M-106 -33L-62 -17L-23 26L22 -22L65 -43L-23 64Z', snow);
      fill('M95 -51Q128 -93 121 -144Q166 -81 122 0Z', snow);
      stroke('M-94 -105L-68 -83M43 -105L15 -82M-81 -35L-55 -22M32 -35L8 -22', 7, dark);
      disk(-23, 26, 10, eye);
      break;
    default:
      throw Error('未定义的浮雕图案 ' + id);
  }
}
const effectCodes = {
  snow: 1,
  petals: 2,
  leaves: 3,
  stars: 4,
  water: 5,
  beam: 6,
  dawn: 7,
  object: 8,
  fire: 9,
  flight: 10,
  rain: 11,
  off: 0,
};
const subjects = { snow: 6, tea: 7 };
function effectUniforms(m, clock) {
  const code = effectCodes[themeEffect(m)] || 0;
  const extent = { circle: 213, star: 106, shield: 145, hex: 155, oct: 157 }[m.shape];
  const subject = m.effect === 'auto' ? subjects[m.pattern] || 0 : 0;
  let seed2 = 0;
  for (const ch of m.pattern) seed2 = (seed2 * 31 + ch.charCodeAt(0)) % 997;
  return [
    code,
    subject,
    extent,
    (clock?.time || 0) * (0.93 + seed2 * 15e-5) + seed2 * 2e-3,
    ((clock?.amount || 0) * m.intensity) / 100,
  ];
}
const motionGLSL = `
uniform int fx, subject;
uniform float extent, clockSec, amount;
const float TAU=6.2831853;
mat2 spin(float a){float s=sin(a),c=cos(a);return mat2(c,s,-s,c);}
float fadeEdge(vec2 p){return 1.-smoothstep(extent-18.,extent,length(p));}
float band(float d,float w){return 1.-smoothstep(w*.45,w+1.,abs(d));}
float glow(vec2 d,float r){return exp(-dot(d,d)/(r*r));}
float hash(float v){return fract(52.982*fract(v*.06711056));}
vec3 animatePlate(vec3 base,vec2 p,float power){
  if(power<=0. || fx==0)return base;
  float t=clockSec;
  vec3 light=vec3(1.,.81,.44);
  vec3 ice=vec3(.73,.92,1.);
  vec3 tint=light;
  float dust=0.,spark=0.;
  if(fx<=3){
    // Snowflakes, turning petals and pointed maple leaves, in separate lanes.
    for(int i=0;i<18;i++){
      float k=float(i),r=hash(k+1.);
      float phase=fract(.61*k+t*(.13+.17*r));
      vec2 d=p-vec2(-187.+374.*hash(k+23.)+(12.+16.*r)*sin(k+t*1.7),phase*438.-222.);
      float size=(fx==1?2.8:8.)*(.62+r);
      if(dot(d,d)>size*size*2.)continue;
      if(fx==1)dust+=glow(d,size*.83);
      else {
        vec2 q=spin(k+t*(2.+r))*d/size;
        q.x/=max(.25,abs(sin(t*2.3+k)));
        float rad=length(q);
        float a=atan(q.y,q.x+.00001);
        float edge=fx==2?.72+.24*cos(a)-.19*cos(2.*a):.79+.27*cos(5.*a);
        dust+=1.-smoothstep(edge-.12,edge+.12,rad);
      }
    }
    tint=fx==1?vec3(.92,.98,1.):fx==2?vec3(1.,.69,.83):vec3(1.,.45,.075);
    if(subject==6){
      spark+=glow(p-vec2(2.,24.),53.)*(.49+.22*sin(t*4.));
    }
  }else if(fx==4){
    for(int i=0;i<11;i++){
      float k=float(i);
      vec2 d=p-vec2(334.*(hash(k+5.)-.5),-164.+213.*hash(k+29.));
      float pulse=pow(.5+.5*sin(3.2*t+k*2.1),4.);
      spark+=pulse*(glow(d,7.)+(band(d.x,1.7)+band(d.y,1.7))*glow(d,17.));
    }
    vec2 trail=spin(-.48)*(p-vec2(530.*fract(.32*t)-270.,-90.));
    spark+=glow(trail,6.)+band(trail.y,2.)*smoothstep(-95.,0.,trail.x)*(1.-step(0.,trail.x));

    light=ice;
  }else if(fx==5||fx==11){
    float x=p.x,y=p.y;
    float wave=sin(y*.44+sin(x*.062+2.5*t)*1.7+t*3.);
    spark+=smoothstep(.59,.99,wave)*smoothstep(.14,.92,sin(x*.077-t*2.+y*.02))*
      smoothstep(-42.,5.,y)*(1.-smoothstep(50.,98.,y));
    if(fx==11){
      vec2 drops=mod(p+vec2(y*.23,-t*192.),vec2(51.,83.))-vec2(25.,41.);
      spark+=.75*band(drops.x,1.3)*band(drops.y,10.)*(1.-smoothstep(-60.,3.,y));
      spark+=band(length((p-vec2(0.,29.))*vec2(1.,3.))-125.*fract(.73*t),3.)*(1.-fract(.73*t));
    }
    light=ice;
  }else if(fx==6){
    vec2 d=p-vec2(-44.,-120.);
    spark+=(1.1+.25*sin(t*3.2))*glow(d,19.);
  }else if(fx==7){
    vec2 d=p-vec2(0.,-19.-70.*(.5+.5*sin(t*1.42)));
    float a=atan(d.y,d.x+.00001);
    spark+=.67*glow(d,57.)+.34*pow(.5+.5*sin(18.*a+t*1.4),5.)*glow(d,178.);
  }else if(fx==9){
    vec2 d=p-vec2(0.,-38.+6.*sin(t*3.));
    spark+=glow(d,63.)*(.6+.12*sin(8.*t)+.15*cos(t*5.3));
    for(int i=0;i<7;i++){
      float k=float(i),a=fract(t*.4+k*.33);
      vec2 puff=vec2(38.*sin(k*4.4)+12.*sin(a*5.+t),7.-188.*a);
      spark+=(1.-a)*glow(p-puff,subject==7?11.:4.);
    }
    light=vec3(1.,.58,.16);
  }else if(fx==10){
    for(int i=0;i<3;i++){
      float k=float(i);
      vec2 b=p-vec2(-280.+560.*fract(t*.25+k*.09),-104.+41.*sin(k*2.+1.2*t));
      float span=abs(b.x)/21.;
      spark+=band(b.y+sin(t*8.+k)*span*12.+5.*sin(span*3.14),3.)*(1.-smoothstep(.6,1.,span));
    }
  }
  return mix(base,tint,min(1.,power*dust))+light*power*spark;
}`;

// model.js
const metals = {
  gold: ['黄金', '#efb75c'],
  silver: ['白银', '#c9d1de'],
  bronze: ['古铜', '#c47c48'],
  rose: ['玫瑰金', '#e5a892'],
  platinum: ['铂金', '#dedacf'],
  black: ['黑金', '#706a63'],
  violet: ['紫黑金', '#836699'],
  champagne: ['香槟金', '#efcd94'],
};
const art = {
  snow: '雪夜书屋',
  ship: '远帆',
  sun: '林间破晓',
  orbit: '星河',
  tower: '灯塔',
  flower: '月历花窗',
  laurel: '月桂时长',
  days: '月桂天数',
  sprout: '春芽',
  blossom: '樱花',
  swallow: '飞燕',
  wave: '海浪',
  maple: '枫叶',
  wheat: '麦穗',
  moon: '松间月',
  ...extraArt,
};
const criteria = {
  minutes: '累计分钟',
  days: '阅读天数',
  peak: '单日分钟',
  weekend: '周末分钟',
  streak: '连续天数',
};
const fonts = {
  serif: 'Georgia, "Songti SC", serif',
  sans: 'Arial, "PingFang SC", sans-serif',
  mono: 'Menlo, monospace',
};
function allowsFrameDecor(m) {
  if (m.period === 'month' && m.ornament) return false;
  return !/^hours-/.test(m.id);
}
const animationDefaults = { effect: 'auto', speed: 100, intensity: 80, duration: 5 };
function thinFrameFor(shape) {
  return {
    thinFrame: true,
    thickness: 1.6,
    rounding: shape === 'star' ? 46 : 36,
    bevel: 3,
    border: 5,
    edge: 'plain',
  };
}
const defaults = {
  ...animationDefaults,
  accent: '',
  ornament: 0,
  name: '雪夜书屋',
  series: '冬日阅读',
  description: '每周限定纪念章',
  message: '愿每一个冬夜都有书相伴。',
  number: '051',
  shape: 'circle',
  ...thinFrameFor('circle'),
  metal: 'gold',
  finish: 'polished',
  relief: 'raised',
  depth: 1,
  roughness: 22,
  reflection: 90,
  enamel: '#133962',
  opacity: 100,
  gloss: 68,
  pattern: 'snow',
  decor: 'laurel',
  top: 'WINTER TALES',
  bottom: '{year}  •  WEEK {week}',
  font: 'serif',
  size: 25,
  spacing: 7,
  arc: 108,
  offset: 0,
  // Keep the old rim fields readable in backups and stored awards.
  backTop: '',
  backBottom: '',
  nickname: '林间读者',
  backFont: 'serif',
  backSize: 25,
  backSpacing: 8,
  backArc: 110,
  backOffset: 0,
  direction: -125,
  brightness: 100,
  shadow: 65,
  ground: 'felt',
  color: '#163e35',
  growth: 'fixed',
  period: 'week',
  issue: '',
  minutes: 180,
  days: 3,
  peak: 45,
  weekend: 60,
  streak: 5,
  need: 3,
};
function validDay(day) {
  if (typeof day !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(day)) return false;
  const d = new Date(day + 'T00:00:00Z');
  return Number.isFinite(+d) && d.toISOString().slice(0, 10) === day;
}

// rules.js

function calendar(day) {
  const d = new Date(day + 'T00:00:00Z'),
    dow = (d.getUTCDay() + 6) % 7;
  const thursday = new Date(+d + (3 - dow) * dayMs),
    year = thursday.getUTCFullYear();
  const week = String(1 + Math.floor((thursday - Date.UTC(year, 0, 1)) / dayMs / 7)).padStart(2, '0');
  return {
    day,
    year,
    week,
    month: day.slice(5, 7),
    dow,
    weekKey: year + '-W' + week,
    monthKey: day.slice(0, 7),
  };
}
function periodKey(day, period) {
  if (period === 'life') return 'life';
  const c = calendar(day);
  return period === 'week' ? c.weekKey : c.monthKey;
}
function readDays(stats) {
  if (!Array.isArray(stats?.daily)) throw Error('没有可用的逐日记录');
  const records = new Map();
  for (const { date, sec } of stats.daily) {
    const day = String(date).replace(/^(\d{4})(\d{2})(\d{2})$/, '$1-$2-$3');
    if (validDay(day) && Number.isSafeInteger(sec) && sec > 0)
      records.set(day, Math.max(sec, records.get(day) || 0));
  }
  return [...records].sort(([a], [b]) => a.localeCompare(b));
}
const levels = [
  { days: 7, minutes: 300, metal: 'bronze', name: '一星月章' },
  { days: 15, minutes: 900, metal: 'silver', name: '二星月章' },
  { days: 22, minutes: 1800, metal: 'gold', name: '三星月章' },
  { days: 28, minutes: 3e3, metal: 'platinum', name: '四星典藏章' },
];
const grows = (m) => m.period === 'month' && m.growth === 'ladder';
function progress(m, s) {
  if (grows(m)) {
    const passed2 = levels.filter((l) => s.days >= l.days || s.minutes >= l.minutes).length;
    return { goals: ['minutes', 'days'], passed: passed2, won: passed2 > 0 };
  }
  if (eggOf(m) && !m.peak && !m.weekend && !m.minutes)
    return { goals: [], won: !!s.earned, passed: s.earned ? 1 : 0 };
  const goals = Object.keys(criteria).filter((k) => m[k] > 0);
  const passed = goals.filter((k) => s[k] >= m[k]).length;
  return { goals, passed, won: passed >= m.need };
}
function evaluate(m, rows, through) {
  const periods = new Map();
  const empty = () => ({
    minutes: 0,
    days: 0,
    peak: 0,
    weekend: 0,
    streak: 0,
    run: 0,
    seconds: 0,
    weekendSec: 0,
    last: null,
    earned: '',
    level: 0,
  });
  const special = findEgg(m, rows, through);
  if (special !== null) {
    const current = { ...empty(), earned: special };
    return {
      key: 'life',
      current,
      wins: special ? [{ id: m.id, period: 'life', date: special, level: 0 }] : [],
    };
  }
  const issue = m.issue ? periodKey(m.issue, m.period) : null;
  const monday = issue && m.period === 'week' ? Date.parse(m.issue) - calendar(m.issue).dow * dayMs : null;
  const first = monday === null ? null : new Date(monday).toISOString().slice(0, 10);
  const last = monday === null ? null : new Date(monday + 6 * dayMs).toISOString().slice(0, 10);
  for (const [day, sec] of rows) {
    if (day > through) break;
    if (first && day < first) continue;
    if (last && day > last) break;
    if (issue && m.period === 'month' && !day.startsWith(issue)) continue;
    const key2 = periodKey(day, m.period);
    if (issue && key2 !== issue) continue;
    const s = periods.get(key2) || empty();
    periods.set(key2, s);
    s.seconds += sec;
    s.days++;
    s.minutes = Math.floor(s.seconds / 60);
    s.peak = Math.max(s.peak, Math.floor(sec / 60));
    if (new Date(day).getUTCDay() % 6 === 0) s.weekendSec += sec;
    s.weekend = Math.floor(s.weekendSec / 60);
    const time = Date.parse(day);
    s.run = s.last !== null && time - s.last === dayMs ? s.run + 1 : 1;
    s.last = time;
    s.streak = Math.max(s.streak, s.run);
    const p = progress(m, s);
    if (!s.earned && p.won) s.earned = day;
    if (grows(m)) s.level = p.passed;
  }
  const key = issue || periodKey(through, m.period);
  const step = hourOf(m);
  if (step?.slots && periods.has(key)) periods.get(key).gems = litGems(step, periods.get(key).minutes);
  return {
    key,
    current: periods.get(key) || empty(),
    wins: [...periods]
      .filter(([, s]) => s.earned)
      .map(([period, s]) => ({
        id: m.id,
        period,
        date: s.earned,
        level: s.level,
        ...(s.gems ? { gems: s.gems } : {}),
      })),
  };
}

// annual.js
const families = {
  week: ['周纪念章', 'circle'],
  month: ['月纪念章', 'oct'],
  hours: ['累计阅读', 'hex'],
  secret: ['隐藏成就', 'star'],
};
const familyOf = (m) => m.id.split('-')[0];
const pad = (n) => String(n).padStart(2, '0');

function weekStart(year) {
  const jan4 = year + '-01-04';
  return shift(jan4, -calendar(jan4).dow);
}
export const themes = [
  [
    '初雪来信 雾松晨光 冰湖星轨 寒灯照卷 雪夜书屋 月落松林 远山新霁 星海漫游 炉边小记 冬日长歌 微光守夜 松间望月 岁末回声 凛冬序曲',
    'FIRST SNOW|FROST LIGHT|ICE ORBIT|NIGHT LAMP|WINTER TALES|MOON PINES|CLEAR SKY|STAR VOYAGE|BY THE FIRE|WINTER SONG|LAST LIGHT|PALE MOON|YEAR END|OVERTURE',
    'post fir ice lamp snow moon peaks orbit hearth harp lantern owl bell flake',
    '153960 335269 303368 205976 173557 343956 215273 413461 244265 265469 184466 293953 103457 414670',
    '愿夜深时，仍有一页书为你亮着。',
  ],
  [
    '春芽初醒 樱落书间 燕子归来 晨光入林 雨后新叶 花信如约 春山过客 云开见日 青枝微风 樱雪满径 飞燕衔春 绿野晨读 夏前一页 春末拾光',
    'FIRST BUD|SAKURA|SWALLOWS|DAYBREAK|NEW LEAF|IN BLOOM|SPRING HILLS|SUNRISE|GREEN WIND|PETAL PATH|ON THE WING|MEADOW|LATE SPRING|MAY LIGHT',
    'sprout blossom swallow canopy dew mail wander clouds willow lane nest tea bookmark butterfly',
    '18765a b95172 30786d 357655 27845f b85477 276556 5d854b 38835c b96478 22695e 27683f 288675 b95d70',
    '愿读过的文字，在心里慢慢发芽。',
  ],
  [
    '风起扬帆 海角灯塔 潮汐之歌 盛夏追光 远帆归港 蓝湾守望 浪花手记 星河入梦 乘风破浪 暮色航标 海风翻页 晴空远行 夏夜星航 海上余晖',
    'SET SAIL|THE BEACON|TIDES|SUN CHASER|HOMEWARD|BLUE BAY|WHITE CAPS|STAR RIVER|TAILWIND|DUSK LIGHT|SEA BREEZE|OPEN SEA|STAR SAIL|AFTERGLOW',
    'ship tower ripple pursuit anchor whale wave constellation surf buoy pages plane sextant dusk',
    '136090 126773 146e8f 177697 1a709d 114f71 207a87 294477 115685 175469 236994 146e88 295283 144f73',
    '愿你循着书页，去看更远的海。',
  ],
  [
    '金风入卷 枫红山径 秋日山林 桂月初升 麦浪成诗 霜叶如笺 层林尽染 月满书窗 丰收笔记 落枫小径 林间破晓 秋夜微光 归仓时节 晚秋枫影',
    'GOLDEN WIND|MAPLE PATH|WOODLAND|HARVEST MOON|GOLDEN GRAIN|RED LEAVES|AUTUMN SUN|FULL MOON|HARVEST|FALLING LEAF|FIRST LIGHT|LATE LIGHT|GRAIN STORE|LAST MAPLE',
    'wind maple forest rabbit wheat letter ridge window journal trail sun candle barn fox',
    'aa621d 982f21 904519 9c5423 b67521 9c3a20 984623 884221 aa6423 9e3224 8d391b 853228 a8621f 952514',
    '愿日积月累的阅读，成为你的收获。',
  ],
].map(([names, titles, patterns, colors, wish]) => ({
  names: names.split(' '),
  titles: titles.split('|'),
  patterns: patterns.split(' '),
  colors: colors.split(' '),
  wish,
}));
const wishes = [
  '雪落得很轻，你又读完了一周。|松枝上的霜亮了，早读也有了回音。|把这一周读到的星光，收进冰湖。|一卷书，一盏灯，抵过窗外的冷。|雪夜有书，回家的路就亮着。|月亮落下，故事还在心里。|合上这一章，远山正放晴。|沿着字里行间的星光，再走一程。|炉火正暖，给喜欢的那页折个角。|把冬日读长，把好句读慢。|这一周，你为自己留了一盏灯。|今晚的月色，刚好够读一页。|留一句今年最喜欢的话给明年。|第一行字，是冬天的前奏。',
  '藏了一个冬天的好奇心，发芽了。|花瓣落在书里，替你记住这一周。|燕子回来了，你也如约翻开了书。|穿过林梢的光，照亮了新的一章。|雨停之后，重读的句子有了新意。|这一回，春天准时赴了你的约。|山路很长，书陪你走过一段。|翻过难懂的那一页，天也晴了。|风吹动青枝，你翻动书页。|落花铺满小径，也落在你的书签上。|衔来一行好句，给忙碌的春天。|把清晨最安静的几分钟留给自己。|带着春天读过的故事走进夏天。|春光将尽，好故事才开头。',
  '第一阵风来了，书页已经扬帆。|只要还记得那句话，就找得到方向。|阅读有自己的潮汐，感谢你再次回来。|盛夏的长日，多了一段读书的时光。|读到这里，可以安心靠岸了。|给这一周留一处安静的海湾。|记下打动你的那句，别让浪花带走。|星光落进梦里，故事陪你入眠。|迎着风读下去，岸就在下一章。|黄昏里，总有一本书为你亮灯。|风替你翻页，你为好句停留。|这一周，又从书桌出发去了一趟远方。|今夜，沿着星光读到下一座岛。|最后一缕晚霞，夹在合上的书里。',
  '秋风翻开书卷，收获从这一页开始。|读过的每一页，都在枫林里留下脚印。|山林换了颜色，旧书也有新发现。|月亮渐圆，故事也慢慢完整。|一行一行，读出了金色的麦浪。|把想说的话，写在这枚红叶上。|这一周的阅读，给秋天添了一层颜色。|月光照到哪一页，就从那里继续。|挑一句最喜欢的话，收进本周的笔记。|一路读，一路拾起秋天。|晨光穿过枝叶，你也读到了新的开始。|夜色渐深，手边还有一点光。|这一季的好句，够你回味很久。|最后一片枫叶，为秋天作了书签。',
].map((line) => line.split('|'));
const season = (month) => Math.floor((month % 12) / 3);
function base(type, key, number) {
  const [series, shape] = families[type];
  return {
    ...defaults,
    ...thinFrameFor(shape),
    id: type + '-' + key,
    series,
    shape,
    number: String(number),
    period: 'life',
    days: 0,
    minutes: 0,
    weekend: 0,
    peak: 0,
    streak: 0,
    need: 1,
  };
}
function edition(year) {
  const list = [],
    counts = [0, 0, 0, 0];
  const end = weekStart(year + 1);
  for (let day = weekStart(year), i = 1; day < end; day = shift(day, 7), i++) {
    const thursday = shift(day, 3),
      month = Number(thursday.slice(5, 7)),
      s = season(month),
      t = themes[s];
    const j = (counts[s]++ + (s === 0 ? 5 : 0)) % t.names.length;
    list.push({
      ...base('week', year + '-W' + pad(i), pad(i)),
      period: 'week',
      issue: day,
      name: t.names[j],
      pattern: t.patterns[j],
      enamel: '#' + t.colors[j],
      top: t.titles[j],
      message: wishes[s][j],
      description: '每周 5 项挑战达成 3 项',
      need: 3,
      minutes: 180,
      days: 3,
      peak: 45,
      weekend: 60,
      streak: 5,
    });
  }
  for (let n = 1; n <= 12; n++) {
    const key = year + '-' + pad(n),
      t = months[n - 1];
    list.push({
      ...base('month', key, pad(n)),
      period: 'month',
      issue: key + '-01',
      growth: 'ladder',
      name: t.name,
      pattern: t.pattern,
      enamel: t.enamel,
      metal: 'gold',
      ornament: 1,
      top: [
        'JANUARY',
        'FEBRUARY',
        'MARCH',
        'APRIL',
        'MAY',
        'JUNE',
        'JULY',
        'AUGUST',
        'SEPTEMBER',
        'OCTOBER',
        'NOVEMBER',
        'DECEMBER',
      ][n - 1],
      bottom: '{year}',
      message: t.message,
      description: '阅读 7 天或 5 小时获得一星月章',
    });
  }
  for (const [i, n] of hourSteps.entries()) {
    const medal = base('hours', n, n);
    const die2 = hourOf(medal);
    list.push({
      ...medal,
      name: die2.motif,
      pattern: die2.pattern,
      minutes: n * 60,
      metal: 'gold',
      ornament: 1 + Math.floor((i * 5) / hourSteps.length),
      enamel: die2.enamel,
      top: die2.top,
      bottom: '',
      description: '累计阅读 ' + n + ' 小时',
      message: die2.message,
    });
  }
  list.push(...hiddenDesigns(year, base));
  return list;
}
function graded(m, level) {
  if (!level) return m;
  return m.ornament ? { ...m, ornament: level, metal: 'gold' } : { ...m, metal: levels[level - 1].metal };
}

// treasures.js
function treasure(m, { ctx, part, path, disk, line, star, ink, gold, glint, label, year }) {
  const id = m.pattern.slice(4),
    { cos: cos4, sin: sin4, PI: PI4 } = Math,
    T = 2 * PI4;
  const bright = ink(112, 255, 244),
    shade2 = ink(80, 255, 179),
    deep = ink(76, 255, 78),
    blue = ink(80, 255, 118);
  const fill = (d, col = bright, w = 5) => {
    path(d, col);
    path(d, glint, w);
  };
  const draw = (d, w = 4, col = glint) => path(d, col, w);
  const dot = (x, y, r, col = bright) => {
    disk(x, y, r, col);
    disk(x, y, r, glint, 4);
  };
  const at = (x, y, s, a, fn) => {
    const c = ctx();
    c.save();
    c.translate(x, y);
    c.rotate(a);
    c.scale(s, s);
    fn();
    c.restore();
  };
  const repeat = (n, fn) => {
    for (let j = 0; j < n; j++) at(0, 0, 1, (T * j) / n, () => fn(j));
  };
  const pulse =
    (i, rate = 3) =>
    (t, s) => {
      const scale2 = 1 + s * 0.38 * sin4(rate * t + i);
      return { sx: scale2, sy: scale2 };
    };
  const orbit = (radius, phase, rate) => (t, s) => {
    const a = phase + t * rate;
    return {
      dx: radius * (cos4(phase) + s * (cos4(a) - cos4(phase))),
      dy: radius * (sin4(phase) + s * (sin4(a) - sin4(phase))),
    };
  };
  const heart = (col = bright) => fill('M0 85C-195 -36 -52 -139 0 -51C56 -139 192 -37 0 85Z', col);
  const bubbles = (x, y, n = 4) => {
    for (let i = 0; i < n; i++)
      at(x, y, 1, 0, () =>
        part(
          [-12, -12, 24, 24],
          (t, s) => {
            const u = (t * 0.58 + i / n) % 1;
            return { dy: -u * 91, dx: 13 * sin4(6 * u + i), alpha: s * sin4(PI4 * u) };
          },
          () => disk(0, 0, 5 + i, glint),
          true
        )
      );
  };
  const lamp = (x, y, r) =>
    at(x, y, r, 0, () => {
      line(0, -70, 0, -39, gold, 4);
      part([-38, -49, 76, 130], hinge(0, -41, 0.32, 3.1, x), () => {
        dot(0, -5, 33);
        draw('M-19 -37H19M-19 27H19M0 28V64', 6);
        draw('M-7 -36Q-29 -5 -7 27M7 -36Q29 -5 7 27', 3, gold);
      });
    });
  const face = (x, y, s) =>
    at(x, y, s, 0, () => {
      for (const d of [-1, 1]) disk(19 * d, 0, 5, deep);
      draw('M-10 10Q0 21 10 10', 4, deep);
    });
  const scroll = (x, y, r) =>
    at(x, y, r, 0, () => {
      fill('M-67 -85Q-19 -109 67 -85V86Q-12 65 -67 86Z', blue);
      draw('M-81 -85H81M-81 86H81', 10);
    });
  const grad = ctx().createRadialGradient(0, -18, 20, 0, 0, 258);
  grad.addColorStop(0, blue);
  grad.addColorStop(1, deep);
  path('M-320 -410H320V410H-320Z', grad);
  for (let j = 0; j < 36; j++) disk(((137 * j) % 390) - 195, ((73 * j) % 260) - 130, 1.5 + (j % 3), gold);
  for (const d of [-1, 1]) {
    star(d * 173, -61, 15, 4);
    star(d * 157, 82, 9, 4);
    if (m.issue && m.id.startsWith('secret-')) {
      const count = 1 + (year % 4);
      for (let j = 0; j < count; j++) star(d * (180 - j * 6), -22 + j * 21, 7, 4 + (year % 3));
    }
  }
  switch (id) {
    case 'ocean':
      for (let j = 0; j < 4; j++)
        draw(
          'M-190 ' + (62 + 21 * j) + 'q23 -12 46 0t46 0t46 0t46 0t46 0t46 0t46 0t46 0',
          4,
          j % 2 ? glint : shade2
        );
      part(
        [-164, -128, 328, 198],
        (t, s) => ({ dy: s * 10 * sin4(3 * t), angle: s * 0.06 * sin4(3 * t + 1), py: 32 }),
        () => {
          fill('M-150 -7H137L92 54H-102Z', bright);
          fill('M-88 -9V-57H65L101 -8Z', deep);
          draw('M-104 -59H78M-37 -60V-103H12V-61', 8);
          for (let i = 0; i < 5; i++) dot(i * 34 - 72, 21, 9, deep);
        }
      );
      bubbles(-43, -85);
      break;
    case 'star':
      at(0, -4, 1, -0.46, () => {
        for (let j = 0; j < 3; j++)
          at(0, 0, 1, (j * T) / 3, () => draw('M0 0C188 99 93 -112 -13 -108C158 -95 188 158 0 0', 5, bright));
        star(0, 0, 65, 8);
        dot(0, 0, 15, glint);
        for (let j = 0; j < 4; j++)
          part([-19, -19, 38, 38], orbit(85 + j * 10, j * 1.57, 1.3), () => star(0, 0, 16));
      });
      break;
    case 'dust':
      fill('M-144 98H144V125H-144Z', shade2);
      for (let i = 0; i < 5; i++)
        at(i * 46 - 104, 91, 1, i === 4 ? 0.31 : 0, () => {
          const h = [139, 171, 122, 158, 148][i];
          fill('M-19 0V-' + h + 'h38V0Z', i % 2 ? deep : shade2);
          line(-15, -h + 19, 15, -h + 19, glint, 6);
          draw('M-13 -22H12', 5);
        });
      at(-116, -98, 1, 0, () => {
        for (let i = 0; i < 5; i++) at(0, 0, 1, i * 0.38, () => draw('M0 0H127', 2));
        for (let i = 1; i < 5; i++) draw('M' + i * 25 + ' 0Q' + i * 20 + ' ' + i * 20 + ' 0 ' + i * 25, 3);
      });
      part(
        [36, -126, 87, 184],
        (t, s) => ({ dy: 52 * s * sin4(2.4 * t) }),
        () => {
          draw('M77 -122V-10', 2);
          draw('M43 -29L73 2L42 27M113 -29L80 2L113 27M42 -2H113', 5);
          dot(77, -3, 21);
          face(77, -8, 0.6);
        }
      );
      break;
    case 'sleep':
      dot(-69, -50, 77);
      disk(-37, -78, 68, blue);
      fill('M-152 82Q0 25 152 82L135 117H-132Z', shade2);
      part(
        [-99, -71, 198, 171],
        (t, s) => ({ py: 91, sy: 1 + 0.09 * s * sin4(3 * t) }),
        () => {
          for (const d of [-1, 1]) dot(d * 61, -29, 27);
          dot(0, 11, 78, bright);
          draw('M-54 8Q-39 26 -21 8M54 8Q39 26 21 8M-7 33H7L0 41Z', 7, deep);
        }
      );
      for (let i = 0; i < 3; i++)
        at(79 + i * 23, -50 - i * 34, 0.8 + i * 0.19, 0, () =>
          part([-22, -22, 44, 44], floatPose(4, 14, 2, i), () => draw('M-13 -14H14L-14 14H13', 6))
        );
      break;
    case 'dino':
      fill(
        'M-148 12Q-112 41 -77 0L-40 -29L-6 -43V-94L43 -119H121L143 -54L84 -21L63 28L111 35L98 47L53 42L4 84V125H-36L-43 72L-85 123H-123L-91 62Z'
      );
      fill('M-129 17L-113 -14L-93 5L-87 -31L-61 -14L-53 -57L-23 -43L-26 -85L-4 -78', shade2);
      disk(43, -77, 11, deep);
      disk(46, -80, 4, glint);
      part([47, -47, 104, 68], hinge(53, -30, 0.39, 4), () => fill('M53 -34L139 -41L128 -17L68 2Z', shade2));
      draw('M79 -35L92 -21L103 -40L116 -24L124 -44', 4);
      break;
    case 'ghost':
      part([-110, -113, 220, 229], floatPose(24, 21, 2.7), () => {
        fill('M-98 99V-8C-98 -145 97 -145 97 -8V99L65 75L34 101L0 75L-34 101L-65 75Z');
        for (const d of [-1, 1]) disk(d * 33, -14, 13, deep);
        draw('M-14 12Q0 34 14 12', 7, deep);
      });
      star(-119, -84, 20);
      break;
    case 'relic':
      fill('M-50 -107H50L32 -63C154 -23 88 65 46 100L55 126H-55L-46 100C-88 65 -154 -23 -32 -63Z', shade2);
      draw('M-47 -61H47M-93 -4H93M-78 51H78M-53 101H53', 6);
      draw('M-84 5L-55 43L-26 5L3 43L32 5L61 43L85 5', 5, bright);
      part([-163, -134, 140, 195], hinge(-120, -111, 0.42, 3.2), () => {
        draw('M-128 -118L-76 -29', 13);
        fill('M-95 -19L-59 -43L-25 2L-71 30Z');
      });
      break;
    case 'fish':
      part([-98, -95, 147, 189], hinge(27, 0, 0.35, 5.1), () =>
        fill('M31 -7Q-62 -17 -89 -87Q-64 0 -89 87Q-22 27 31 7Z', shade2)
      );
      fill('M-21 0Q32 -126 149 -3Q58 115 -21 0Z');
      draw('M75 -53Q40 0 75 53M29 -20L8 -1L32 19', 5);
      disk(102, -11, 11, deep);
      disk(105, -14, 4, glint);
      draw('M-143 -85V2Q-143 39 -116 30L-109 4L-120 11', 5);
      bubbles(144, -14);
      break;
    case 'minute':
      dot(0, 10, 102, deep);
      draw('M0 -94V-121M-26 -124H26M84 -60L105 -81', 12);
      at(0, 10, 1, 0, () => {
        repeat(12, () => draw('M0 -86V-73', 4));
        part(
          [-10, -78, 20, 90],
          (t, s, clock) => ({ angle: clock ? (T * t) / (clock.span || 5) : 0 }),
          () => {
            draw('M0 0V-68', 7, bright);
            dot(0, 0, 8);
          }
        );
      });
      break;
    case 'sprint':
      at(0, -6, 1, 0.61, () => {
        fill('M-39 37L-89 80L-54 -19H57L91 80L37 37', shade2);
        fill('M-40 64Q-71 -53 0 -138Q71 -53 40 64Z');
        dot(0, -42, 24, deep);
        draw('M-34 46H34', 7);
        at(0, 67, 1, PI4, () =>
          part([-34, -110, 68, 118], flamePose(98, 0), () => fill('M-27 0L-17 -48L-7 -37L0 -102L28 0Z', shade2))
        );
      });
      break;
    case 'sofa':
      fill('M-124 60V-41Q-111 -105 -10 -61Q93 -105 124 -41V60Z', shade2);
      fill('M-126 99L-152 20Q-144 -25 -95 12L-78 46H78L95 12Q144 -25 152 20L126 99Z');
      draw('M-102 98V125M102 98V125M-105 72H105', 9);
      part(
        [-85, -106, 170, 135],
        (t, s) => ({ dy: s * 12 * sin4(3.4 * t) }),
        () => {
          fill('M0 -74Q-46 -110 -77 -86V-3Q-37 -18 0 17Q37 -18 77 -3V-86Q46 -110 0 -74Z', deep);
          draw('M0 -71V13');
          for (let i = 0; i < 3; i++) at(0, i * 18, 1, 0, () => draw('M-63 -67L-12 -53M63 -67L12 -53'));
        }
      );
      break;
    case 'spark':
      for (const [x, y, r] of [
        [-94, 14, 0.65],
        [60, -35, 1],
        [92, 90, 0.48],
      ]) {
        at(x, y, r, 0, () =>
          part(
            [-103, -103, 206, 206],
            (t, s) => {
              const k = 1 - s * 0.75 * (0.5 + 0.5 * cos4(t * 3 + x));
              return { sx: k, sy: k };
            },
            () =>
              repeat(14, (j) => {
                line(0, -21, 0, -68, j % 2 ? glint : bright, 6);
                disk(0, -89, 6, bright);
              })
          )
        );
      }
      break;
    case 'feast':
      fill('M-148 -14H148Q110 136 0 108Q-110 136 -148 -14Z', shade2);
      draw('M-142 4H142M-61 114H61', 12);
      for (const x of [-81, 0, 81])
        at(x, -18, 0.81, 0, () => fill('M-51 0Q-37 -64 -18 -38Q0 -72 15 -39Q38 -63 51 0Z'));
      for (const x of [-67, 0, 67])
        at(x, -62, 1, 0, () =>
          part([-22, -74, 44, 84], flamePose(70, x), () => draw('M0 0Q-23 -20 0 -33T0 -67', 5))
        );
      star(0, 51, 35, 8);
      break;
    case 'luck':
      scroll(0, 6, 1.29);
      part(
        [-71, -136, 142, 156],
        (t, s) => ({ dy: -s * 19 * (1 - cos4(t * 2.2)) }),
        () => {
          fill('M-65 -83H65V2H-65Z', bright);
          label('鼠牛虎兔龙蛇马羊猴鸡狗猪'[(year - 4) % 12], -43, 58, deep, 'Georgia');
        }
      );
      fill('M-87 -1L0 34L87 -1V114H-87Z', shade2);
      dot(0, 44, 23);
      draw('M-7 37H7V51H-7Z', 5, deep);
      break;
    case 'tangyuan':
      lamp(-113, -45, 0.87);
      lamp(113, -45, 0.87);
      fill('M-144 13H144Q105 124 0 119Q-105 124 -144 13Z', shade2);
      for (let i = -1; i <= 1; i++)
        at(i * 78, -4, 1, 0, () =>
          part([-43, -45, 86, 90], floatPose(0, 10, 3.1, i * 2), () => {
            dot(0, 0, 37);
            face(0, -4, 0.78);
          })
        );
      draw('M-108 51Q0 107 108 51', 6);
      break;
    case 'rosebud':
      fill('M-7 124Q-50 12 -9 -25Q-16 66 10 124Z', gold);
      fill('M-17 81Q-121 96 -133 13Q-49 9 -17 81ZM-8 97Q23 15 134 21Q107 98 -8 97Z', blue);
      at(0, -36, 1, 0, () =>
        part([-97, -103, 194, 155], petalPose(0.25, 43), () => {
          fill('M0 45Q-89 43 -85 -50L-46 -51Q-51 -103 6 -82Q88 -87 82 -31Q84 34 0 45Z');
          draw('M-84 -50Q27 -27 16 43M-46 -51Q-1 -17 4 -36Q25 -68 -18 -60M17 6Q22 -50 81 -31', 5, deep);
        })
      );
      break;
    case 'joker':
      fill('M-101 23Q-112 -97 -161 -67Q-103 -136 -57 -71Q-5 -166 63 -74Q112 -120 161 -67Q113 -95 101 23Z');
      fill('M-58 -72Q0 -151 63 -74L23 21H-23Z', blue);
      for (const x of [-151, 151, 0])
        at(x, x ? -55 : -104, 1, 0, () =>
          part([-24, -26, 48, 52], hinge(0, -29, 0.64, 6, x), () => dot(0, 0, 16))
        );
      fill('M-110 6H110L84 93L25 111L0 83L-25 111L-84 93Z', shade2);
      draw('M-78 40L-38 53M78 40L38 53M-28 70Q0 95 28 70', 8, deep);
      break;
    case 'globe':
      dot(0, -26, 99, blue);
      draw('M-99 -26H99M0 -125Q-119 -26 0 73Q119 -26 0 -125Z', 3);
      fill(
        'M-88 -61L-56 -98L-16 -81L-9 -51L-41 -38L-26 -11L-42 36L-66 -11ZM31 -97L82 -66L48 -41L73 -4L31 32L7 -14L21 -36L4 -63Z',
        bright,
        3
      );
      fill('M0 74Q-48 26 -132 52L-142 96Q-63 83 0 130Q63 83 142 96L132 52Q48 26 0 74Z', deep);
      draw('M0 74V126M-115 66L-26 86M115 66L26 86');
      part([-20, -20, 40, 40], orbit(126, 3.1, 1.65), () => star(0, 0, 18));
      break;
    case 'dragon':
      for (let j = 0; j < 3; j++)
        draw('M-194 ' + (65 + j * 20) + 'q24 -13 48 0t48 0t48 0t48 0t48 0t48 0t48 0t48 0', 4, glint);
      fill(
        'M-159 -32Q-81 19 48 -6L59 -86L33 -121L78 -105L94 -126L108 -88L166 -61L139 -33L101 -39L86 17Q-20 111 -159 -32'
      );
      disk(97, -71, 9, deep);
      draw('M32 -60Q-28 -96 -11 -38', 6);
      for (let j = 0; j < 3; j++)
        at(-88 + j * 49, 1, 1, 0, () =>
          part([-22, -53, 44, 157], hinge(0, 0, 0.58, 3.8), () => {
            draw('M0 -45V48', 6);
            fill('M-13 35H13V87H-13Z', shade2);
          })
        );
      break;
    case 'palace':
      dot(-25, -14, 113);
      for (let i = 0; i < 3; i++)
        at(20, -79 + i * 60, 0.68 + i * 0.24, 0, () => {
          fill('M-54 6H54V57H-54Z', deep);
          draw('M-34 13V56M34 13V56M0 14V56', 6);
          fill('M-105 2Q-45 18 0 -45Q45 18 105 2Q71 40 0 24Q-71 40 -105 2Z', shade2);
        });
      part([-174, 23, 224, 116], floatPose(31, 3, 2), () =>
        fill('M-161 104Q-176 53 -120 65Q-88 3 -48 65Q-10 54 40 108Z', blue)
      );
      break;
    case 'pumpkin':
      fill('M-15 -65Q-43 -128 30 -124L10 -71Z', gold);
      for (const x of [-72, 72, 0])
        at(x, 11, 1, 0, () => fill('M0 -94C-91 -103 -87 105 0 98C87 105 91 -103 0 -94Z', x ? shade2 : bright));
      for (const d of [-1, 1])
        at(57 * d, -17, 1, 0, () =>
          part(
            [-32, -29, 64, 58],
            (t, s) => ({ sy: 1 - s * 0.95 * Math.max(0, sin4(3.5 * t)) ** 18 }),
            () => fill('M-25 16L0 -23L25 16Z', deep)
          )
        );
      fill('M-89 24L-46 46L-22 31L8 51L31 31L52 40L93 16Q31 124 -89 24Z', deep, 3);
      break;
    case 'sleigh':
      for (let j = 0; j < 3; j++)
        at(-78 + j * 56, -4, 1, 0.1 * j, () => {
          fill('M-29 -63H29V9H-29Z', j === 1 ? blue : shade2);
          draw('M0 -64V7M-32 -44H32M0 -64Q-43 -107 -25 -67H28Q41 -104 0 -64');
        });
      fill('M-140 -69Q-67 11 36 -5L137 -40L97 56H-85Z');
      draw('M-55 57V92M64 57V92M-135 94H111Q164 88 150 50', 10);
      for (let i = 0; i < 6; i++)
        at(-134 + i * 54, -111, 1, 0, () =>
          part(
            [-13, -13, 26, 26],
            (t, s) => ({
              dx: -s * 30 * sin4(t + i),
              dy: s * 135 * ((t * 0.57 + i * 0.17) % 1),
              alpha: s * sin4(PI4 * ((t * 0.57 + i * 0.17) % 1)),
            }),
            () => star(0, 0, 10),
            true
          )
        );
      break;
    case 'hourglass':
      fill('M-80 -112H80Q80 -33 9 0Q80 44 80 109H-80Q-80 40 -9 0Q-80 -42 -80 -112Z', blue);
      draw('M-107 -121H107M-107 119H107M-95 -120V116M95 -120V116', 11);
      part(
        [-71, -88, 142, 90],
        (t, s) => ({ sy: 1 - (s * 0.83 * (t % 5)) / 5 }),
        () => fill('M-62 -77H62L0 -3Z')
      );
      part(
        [-78, 34, 156, 79],
        (t, s) => ({ py: 104, sy: 1 - s * 0.8 * (1 - (t % 5) / 5) }),
        () => fill('M-70 104L0 41L70 104Z')
      );
      for (let i = 0; i < 4; i++)
        part(
          [-7, -7, 14, 14],
          (t, s) => ({ dy: 89 * ((t * 1.4 + i * 0.25) % 1), alpha: s }),
          () => disk(0, 0, 5, bright),
          true
        );
      break;
    case 'trio':
      draw('M-145 71Q-47 34 0 -80L121 30', 3);
      for (let j = 0; j < 3; j++)
        at((j - 1) * 94, j === 1 ? -63 : 45, 1, 0, () =>
          part([-55, -55, 110, 110], pulse(j, 4), () => {
            let d = '';
            for (let k = 0; k < 10; k++) {
              const r = k % 2 ? 25 : 48;
              d += (k ? 'L' : 'M') + r * sin4((k * PI4) / 5) + ' ' + -r * cos4((k * PI4) / 5);
            }
            fill(d + 'Z');
            star(0, 0, 16);
          })
        );
      break;
    case 'six':
      for (const d of [-1, 1])
        at(d * 65, d * 37, 1, -0.23, () =>
          part(
            [-62, -62, 124, 124],
            (t, s) => ({ dy: -s * 44 * Math.max(0, sin4(4 * t + d * 1.57)) ** 2 }),
            () => {
              fill('M-39 -55H39Q55 -55 55 -39V39Q55 55 39 55H-39Q-55 55 -55 39V-39Q-55 -55 -39 -55Z');
              for (const x of [-25, 25]) for (const y of [-30, 0, 30]) disk(x, y, 10, deep);
            }
          )
        );
      break;
    case 'fortune':
      for (let i = -1; i <= 1; i++)
        at(i * 82, i ? -7 : 37, 0.82, 0, () => {
          for (let j = 0; j < (i ? 3 : 6); j++)
            at(0, 66 - j * 21, 1, 0, () =>
              fill('M-49 -19Q0 -31 49 -19V2Q0 16 -49 2Z', j % 2 ? bright : shade2)
            );
        });
      part(
        [-43, -135, 86, 88],
        (t, s) => ({ px: 0, py: -92, sx: 1 - 0.98 * s * sin4(4 * t) ** 2, dy: -s * 24 * sin4(2.5 * t) }),
        () => {
          dot(0, -92, 36);
          fill('M-10 -102H10V-82H-10Z', deep);
        }
      );
      break;
    case 'heart':
      draw('M-158 0H-105M105 0H158M110 -28L157 0L110 28', 9);
      part(
        [-103, -98, 206, 196],
        (t, s) => {
          const k = 1 + s * 0.23 * Math.max(0, sin4(5 * t)) ** 4;
          return { sx: k, sy: k };
        },
        () => {
          heart();
          draw('M-70 -1H-30L-13 -32L10 26L24 -1H70', 7, deep);
        }
      );
      break;
    case 'knot':
      for (let i = 0; i < 2; i++)
        at(0, -26, 1, (i * PI4) / 2, () => {
          draw('M0 0C-157 -115 -157 115 0 0C157 -115 157 115 0 0', 21, gold);
          draw('M0 0C-157 -115 -157 115 0 0C157 -115 157 115 0 0', 12, bright);
        });
      dot(0, -26, 25, deep);
      star(0, -26, 18);
      for (const d of [-1, 1])
        at(d * 21, 61, 1, 0, () =>
          part([-22, -8, 44, 87], hinge(0, 0, 0.39, 3.1, d * 0.35), () => {
            draw('M0 0V66', 8);
            fill('M0 12L-19 70H19Z');
          })
        );
      break;
    case 'leap':
      dot(0, 0, 121, deep);
      repeat(12, () => draw('M0 -117V-98', 5));
      part(
        [-10, -106, 20, 212],
        (t, s, clock) => ({ angle: clock ? (T * t) / (clock.span || 5) : 0 }),
        () => {
          draw('M0 81V-92', 7, bright);
          dot(0, -91, 7);
        }
      );
      fill('M-74 -63H74V66H-74Z', blue);
      draw('M-74 -35H74M-42 -81V-58M42 -81V-58', 9);
      label('29', 14, 77, bright);
      break;
    case 'perfect':
      fill('M-126 -99H126V112H-126Z', deep);
      draw('M-122 -62H121M-77 -118V-86M0 -118V-86M77 -118V-86', 10);
      for (let i = 0; i < 28; i++)
        at(((i % 7) - 3) * 32, Math.floor(i / 7) * 38 - 33, 1, 0, () =>
          part(
            [-15, -15, 30, 30],
            (t, s) => ({ reveal: 1 - s * (1 - Math.min(1, Math.max(0, t * 8 - i))) }),
            () => draw('M-10 0L-3 8L11 -9', 6, bright)
          )
        );
      break;
  }
}

// die.js
const { sin: sin2, cos: cos2, sqrt, PI: PI2, round, min, max, abs } = Math;
const tau2 = 2 * PI2;
let seed;
function rand() {
  seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
  return seed / 4294967296;
}
const layouts = {
  hex: [
    [198, 133, 8],
    [198, 133, 8],
  ],
  oct: [
    [207, 124, 16],
    [207, 124, 16],
  ],
  shield: [
    [205, 172, 18],
    [181, 143, 49],
  ],
  star: [
    [142, 141, 39],
    [146, 124, -6],
  ],
};
function artworkScale(m) {
  if (!m.thinFrame || m.previewDie) return 1;
  return m.shape === 'circle' ? 301 / 215 : 284 / 264;
}
function weeklyFace(m) {
  return m.period === 'week' && m.thinFrame && m.shape === 'circle' && !m.previewDie;
}
function paintDie(m, reverse, size, date, stamp, contour, parts) {
  if (m.previewDie) return m.previewDie(m, reverse, size, stamp, contour, parts);
  const shaped = m.shape !== 'circle';
  const hourStep = hourOf(m);
  const drawDecor = !reverse && m.decor !== 'plain' && allowsFrameDecor(m);
  const name = m.name,
    num = m.number,
    theme = Object.keys(art).indexOf(m.pattern);
  const kind = m.pattern === 'flower' ? 1 : ['laurel', 'days'].includes(m.pattern) ? 2 : 0;
  const cal = calendar(date);
  const fields = { ...cal, year: m.period === 'week' ? cal.year : date.slice(0, 4), number: num };
  const fill = (str) => str.replace(/[{](year|month|week|number)[}]/g, (_, key) => fields[key]);
  const n = size,
    R = n / 2,
    cv = document.createElement('canvas');
  cv.width = cv.height = n;
  let c = cv.getContext('2d', { willReadFrequently: true });
  function redirect(ctx, fn) {
    const base2 = c;
    c = ctx;
    try {
      fn(ctx);
    } finally {
      c = base2;
    }
  }
  function part(bounds, pose, paint, transient = false) {
    if (!parts) {
      if (!transient) paint(c);
      return;
    }
    parts.add(c.getTransform(), bounds, pose, (ctx) => redirect(ctx, paint));
  }
  function cover(fn) {
    fn();
    if (parts) parts.cover(c.getTransform(), (ctx) => redirect(ctx, fn));
  }
  c.setTransform(n / 600, 0, 0, n / 600, R, R);
  c.lineJoin = 'round';
  c.lineCap = 'round';
  const ink = (h, g = 0, b = 0) => 'rgb(' + h + ',' + g + ',' + b + ')';
  const weekly = !reverse && weeklyFace(m);
  const soft = weekly || shaped || reverse;
  const gold = ink(170),
    glint = ink(212),
    dark = ink(soft ? 112 : 49),
    sky = ink(57, 255, 114),
    eye = weekly ? sky : dark,
    deep = soft ? ink(80, 255, 82) : ink(64, 255, 46),
    enamel = weekly ? ink(111, 255, 180) : deep,
    mist = ink(85, 232, 208),
    snow = ink(128, 39, 230);
  function path(d, col, w = 0) {
    let p = new Path2D(d);
    if (w) {
      c.lineWidth = w;
      c.strokeStyle = col;
      c.stroke(p);
    } else {
      c.fillStyle = col;
      c.fill(p);
    }
  }
  function disk(x, y, r, color2, w = 0) {
    c.beginPath();
    c.arc(x, y, r, 0, tau2);
    if (w) {
      c.lineWidth = w;
      c.strokeStyle = color2;
      c.stroke();
    } else {
      c.fillStyle = color2;
      c.fill();
    }
  }
  function line(x, y, X, Y, col, w = 2) {
    path('M' + x + ' ' + y + 'L' + X + ' ' + Y, col, w);
  }
  function label(txt, y, sz, col, font = 'Georgia', bold = 700, width) {
    c.fillStyle = col;
    c.textBaseline = 'middle';
    c.textAlign = 'center';
    c.font = bold + ' ' + sz + 'px ' + font;
    c.fillText(txt, 0, y, width ?? (sz >= 80 ? 220 : sz >= 34 ? 240 : 285));
  }
  function inset(radius, color2, width = 0, dots = false) {
    const path2 = new Path2D();
    path2.addPath(contour, new DOMMatrix().scale(radius));
    if (!color2) return path2;
    if (!width) {
      c.fillStyle = color2;
      c.fill(path2);
      return;
    }
    c.save();
    if (dots) c.setLineDash([0.2, 10]);
    c.lineWidth = width;
    c.strokeStyle = color2;
    c.stroke(path2);
    c.restore();
  }
  function legend(text, bottom) {
    const [height, w, rise] = layouts[m.shape][Number(bottom)];
    const dir = bottom ? 1 : -1;
    const bend = rise * (1 + (m.arc - 110) / 220);
    const y = (x) => dir * (height - bend * (x / w) ** 2);
    const offset = m.offset;
    const size2 = m.size;
    const space = m.spacing;
    const font = fonts[m.font];
    const chars = Array.from(fill(text));
    if (!chars.length) return;
    c.save();
    const extent = w + 7;
    const band = new Path2D();
    band.moveTo(-extent, y(extent) + dir * offset);
    band.quadraticCurveTo(0, 2 * y(0) - y(extent) + dir * offset, extent, y(extent) + dir * offset);
    const reserve = (ctx) => {
      ctx.lineWidth = size2 + 12;
      ctx.strokeStyle = deep;
      ctx.stroke(band);
    };
    if (kind === 2) reserve(c);
    if (parts) parts.cover(c.getTransform(), reserve);
    c.font = '700 ' + size2 + 'px ' + font;
    const natural = chars.map((ch) => c.measureText(ch).width);
    const available = (2 * w - natural.reduce((a, b) => a + b, 0)) / chars.length;
    const widths = natural.map((width) => width + min(space, max(1.5, available)));
    const length = widths.reduce((a, b) => a + b, 0);
    if (length > 0) {
      const scale3 = min(1, (2 * w) / length);
      let x = (-length * scale3) / 2;
      for (const [i, ch] of chars.entries()) {
        const advance = widths[i] * scale3;
        x += advance / 2;
        c.save();
        c.translate(x, y(x) + dir * offset);
        c.rotate(Math.atan((-dir * 2 * bend * x) / (w * w)));
        c.scale(scale3, 1);
        label(ch, 1, size2, glint, font);
        c.restore();
        x += advance / 2;
      }
    }
    c.restore();
  }
  function arc(text, bottom = false) {
    const chars = Array.from(fill(text));
    const font = fonts[m.font];
    const radius = 244 + m.offset;
    const sz = m.size;
    const spacing = m.spacing;
    const angle = (m.arc * PI2) / 180;
    c.font = '700 ' + sz + 'px ' + font;
    const widths = chars.map((ch) => c.measureText(ch).width + spacing);
    const sum = widths.reduce((a, b) => a + b, 0);
    if (!sum) return;
    const span = min(angle, ((sum / radius) * angle) / 1.4);
    const scale3 = min(1, (radius * span) / sum);
    let start = -span / 2;
    chars.forEach((ch, i) => {
      const step = (widths[i] * span) / sum;
      c.save();
      c.rotate((bottom ? -1 : 1) * (start + step / 2));
      c.translate(0, bottom ? radius : -radius);
      c.scale(scale3, 1);
      label(ch, 1, sz, ink(175), font);
      c.restore();
      start += step;
    });
  }
  function star(x, y, r, k = 4) {
    let d = '';
    for (let j = 0; j < 2 * k; j++) {
      const t = (j * PI2) / k,
        s = j % 2 ? r * 0.31 : r;
      d += (j ? 'L' : 'M') + (x + sin2(t) * s) + ' ' + (y - cos2(t) * s);
    }
    path(d + 'Z', reverse ? ink(102, 0, 145) : glint);
  }
  function weekStamp() {
    const { year, week } = m.issue ? calendar(m.issue) : cal;
    const radius = 193,
      size2 = 23,
      font = '"Helvetica Neue", Arial, sans-serif';
    const glyphs = Array.from(year + ' ✦ W' + week);
    c.save();
    c.font = '700 ' + size2 + 'px ' + font;
    const widths = glyphs.map((ch) => (ch === '✦' ? 9 : c.measureText(ch).width + 1.45));
    let x = -widths.reduce((sum, width) => sum + width, 0) / 2;
    glyphs.forEach((ch, i) => {
      c.save();
      c.rotate(-(x + widths[i] / 2) / radius);
      c.translate(0, radius);
      if (ch === '✦') star(0, 0, 5.5);
      else label(ch, 0, size2, glint, font);
      c.restore();
      x += widths[i];
    });
    c.restore();
  }
  function openBook() {
    const pageMetal = (h) => ink(h, 0, 220 + 35 * Math.min(1, Math.max(0, (h - 170) / 64)));
    path(
      'M-158 61Q-67 50 0 102Q67 50 158 61L181 135Q92 122 11 169Q0 176 -11 169Q-92 122 -181 135Z',
      pageMetal(170)
    );
    const top = 'M-151 52Q-69 39 -6 92Q0 97 6 92Q69 39 151 52';
    function paper(lift) {
      const gradient = c.createLinearGradient(-152, 0, 152, 0);
      for (const [x, h] of [
        [0, 0],
        [0.22, 22],
        [0.47, 2],
        [0.5, -22],
        [0.53, 2],
        [0.78, 22],
        [1, 0],
      ]) {
        gradient.addColorStop(x, pageMetal(h + lift));
      }
      return gradient;
    }
    path(top + 'L174 124Q86 115 7 161Q0 165 -7 161Q-86 115 -174 124Z', paper(167));
    const spread = top + 'L160 83Q75 73 6 120Q0 124 -6 120Q-75 73 -160 83Z';
    path(spread, paper(196));
    const edge = paper(208),
      writing = paper(232);
    for (const s of [-1, 1]) {
      c.save();
      c.scale(s, 1);
      path('M18 92Q70 55 135 60M18 100Q70 63 135 68M18 108Q55 82 105 77', writing, 2.8);
      for (let i = 0; i < 3; i++) {
        path('M7 130Q73 84 ' + (158 + 4 * i) + ' 94', edge, 3.5);
        c.translate(0, 11);
      }
      c.restore();
    }
  }
  function tree(x, y, h) {
    c.save();
    c.translate(x, y);
    c.scale(h / 100, h / 100);
    path('M-3 0L0 -100L4 0Z', gold);
    for (let j = 0; j < 6; j++) {
      const v = -100 + j * 13,
        w = 7 + 3 * j;
      for (let a of [-1, 1]) {
        c.save();
        c.scale(a, 1);
        path('M0 ' + v + 'q' + w * 0.45 + ' 15 ' + w + ' 24l-' + w + ' -5Z', weekly ? sky : deep);
        path('M0 ' + v + 'q' + w * 0.45 + ' 15 ' + w + ' 24l-' + w * 0.65 + ' -7', snow, 2.8);
        c.restore();
      }
    }
    c.restore();
  }
  seed = 333 + theme + (!reverse && m.id.startsWith('week-') ? Number(cal.week) * 137 : 0);
  const scale2 = artworkScale(m);
  const windowRadius = m.thinFrame ? 301 / scale2 : 264;
  c.scale(scale2, scale2);
  if (shaped) {
    c.fillStyle = ink(129);
    c.fillRect(-300, -300, 600, 600);
    if (!m.thinFrame) {
      inset(291, dark, 4);
      inset(284, glint, 4, true);
      inset(275, dark, 5);
      inset(269, gold, 6);
    }
    c.save();
    c.clip(inset(windowRadius));
    c.fillStyle = reverse ? ink(122) : kind === 0 ? sky : deep;
    c.fillRect(-300, -300, 600, 600);
    if (reverse && !m.thinFrame) {
      inset(250, dark, 3);
      inset(241, glint, 3, true);
    }
    if (!reverse) {
      if (m.shape === 'star') {
        c.translate(0, 3);
        c.scale(0.86, 0.68);
      } else if (m.shape === 'shield') {
        c.translate(0, -16);
        c.scale(1, 0.84);
      } else if (m.shape === 'hex') {
        c.scale(1, 0.95);
      }
    }
  } else {
    if (!m.thinFrame) {
      disk(0, 0, 305, ink(121));
      disk(0, 0, 279, dark);
      disk(0, 0, 274, ink(106));
      for (let i = 0; i < 156; i++) {
        const a = (i * tau2) / 156;
        disk(270 * cos2(a), 270 * sin2(a), 3, glint);
      }
      disk(0, 0, 263, ink(143), 2);
      disk(0, 0, 260, dark, 2);
      disk(0, 0, 228, dark, 4);
      disk(0, 0, 223, gold, 6);
      if (!reverse) {
        arc(m.top);
        if (!hourStep) arc(m.bottom, true);
      }
      if (drawDecor)
        for (let s of [-1, 1]) {
          star(s * 244, 0, 12, 8);
          if (m.decor === 'stars') {
            for (let t of [-1, 1]) {
              star(s * 239, t * 47, 9);
              star(s * 228, t * 87, 6);
            }
            continue;
          }
          const gap = PI2 / 2 - (m.arc * PI2) / 360;
          if (gap < 0.32) continue;
          for (let j = 0; j < 2; j++) {
            c.save();
            c.scale(s, j ? -1 : 1);
            c.beginPath();
            c.arc(0, 0, 244, 0.095, gap - 0.06);
            c.strokeStyle = gold;
            c.lineWidth = 2;
            c.stroke();
            for (let k = 0; k < Math.floor((gap - 0.18) / 0.081); k++) {
              c.rotate(k ? 0.081 : 0.105);
              path('M244 0Q258 6 254 20Q245 15 244 0M244 0Q230 6 234 20Q243 15 244 0', gold);
            }
            c.restore();
          }
        }
      disk(0, 0, 217, dark);
    }
    c.save();
    c.beginPath();
    c.arc(0, 0, 215, 0, tau2);
    c.clip();
  }
  if (parts) {
    const windowPath = shaped ? inset(windowRadius) : new Path2D();
    if (!shaped) windowPath.arc(0, 0, 214, 0, tau2);
    const mask = new Path2D();
    mask.addPath(windowPath, new DOMMatrix().scale(scale2));
    parts.window(mask);
  }
  const timeDie = Object.hasOwn(hourArt, m.pattern);
  if (!reverse && hourStep && shaped && !hourArt[m.pattern]?.tree) {
    c.translate(0, m.shape === 'shield' ? 36 : m.shape === 'star' ? 16 : 25);
  }
  if (!reverse && timeDie) {
    if (!shaped) c.scale(0.87, 0.87);
    const paint = paintReadingTree;
    paint(m, { ctx: () => c, part, cover, path, disk, line, star, ink, gold, glint, dark, sky, label });
  } else if (!reverse && m.pattern.startsWith('egg_')) {
    treasure(m, {
      ctx: () => c,
      part,
      path,
      disk,
      line,
      star,
      ink,
      gold,
      glint,
      label,
      year: +date.slice(0, 4),
    });
  } else if (!reverse && Object.hasOwn(monthArt, m.pattern)) {
    c.save();
    if (!shaped) c.scale(0.85, 0.85);
    paintMonth(m.pattern, { ctx: () => c, part, cover, path, disk, line, star, ink, gold, glint, dark });
    c.restore();
  } else if (!reverse && kind === 2) {
    if (!shaped) disk(0, 0, 218, deep);
    for (let j = 0; j < 90; j++) {
      let a = (j * tau2) / 90;
      line(sin2(a) * 130, cos2(a) * 130, sin2(a) * 214, cos2(a) * 214, j % 3 ? sky : mist, 2);
    }
    if (!shaped) {
      disk(0, 0, 174, glint, 3);
      disk(0, 0, 165, sky);
    }
    for (let side of [-1, 1]) {
      c.save();
      c.scale(side, 1);
      path('M5 194Q235 104 149 -102', gold, 5);
      for (let j = 0; j < 12; j++) {
        c.save();
        c.rotate(-0.2 - j * 0.164);
        c.translate(0, 184);
        part([-4, -38, 52, 64], hinge(0, 0, 0.31, 3.2, j * 0.48 + side), () => {
          path('M0 0Q15 -35 38 -30Q26 -7 0 0M0 0Q15 20 41 11Q25 -3 0 0', gold);
          path('M0 0L27 -20M0 0L29 8', ink(115), 2);
        });
        c.restore();
      }
      c.restore();
    }
    cover(() => {
      if (!shaped) {
        disk(0, 0, 130, deep);
        disk(0, 0, 130, gold, 3);
      } else {
        inset(145, deep);
        inset(145, gold, 3);
      }
    });
    if (!m.ornament) {
      star(0, -162, 35, 8);
      star(-64, -149, 14);
      star(64, -149, 14);
    }
    c.save();
    c.font = '700 100px Georgia';
    const numberSize = min(125, 22200 / max(1, c.measureText(num).width));
    label(num, -10, numberSize, glint);
    c.restore();
    label(m.pattern === 'days' ? 'D A Y S' : 'H O U R S', 66, 24, gold);
    path('M-36 151Q-15 147 0 157Q18 147 36 151L34 175Q16 170 0 180Q-15 170 -34 175ZM0 157V180', glint, 4);
  } else if (!reverse && kind === 1) {
    if (!shaped) disk(0, 0, 218, deep);
    for (let j = 0; j < 12; j++) {
      c.save();
      c.rotate((j * tau2) / 12);
      part(
        [-38, -216, 76, 129],
        (t, s) => ({
          py: -116,
          sx: 1 - s * 0.25 * (1 + cos2(2.8 * t - j * 0.524)),
          sy: 1 - s * 0.07 * (1 + cos2(2.8 * t - j * 0.524)),
        }),
        () => {
          path('M0 -210Q55 -158 0 -91Q-55 -158 0 -210Z', sky);
          path('M0 -210Q55 -158 0 -91Q-55 -158 0 -210Z', gold, 4);
          path('M0 -190Q30 -157 0 -127Q-30 -157 0 -190Z', mist);
          star(0, -160, 19, 6);
        }
      );
      c.rotate(PI2 / 12);
      disk(0, -186, 6, glint);
      line(0, -169, 0, -108, gold, 3);
      c.restore();
    }
    cover(() => disk(0, 0, 117, gold));
    disk(0, 0, 109, deep);
    disk(0, 0, 101, gold, 2);
    star(0, -76, 13, 8);
    label(
      ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X', 'XI', 'XII'][Number(cal.month) - 1],
      -2,
      72,
      glint
    );
    label(date.slice(0, 4).split('').join(' '), 58, 24, gold);
  } else if (!reverse) {
    if (!shaped) disk(0, 0, 218, sky);
    if (Object.hasOwn(extraArt, m.pattern)) {
      illustrate(m.pattern, {
        c,
        part,
        cover,
        path,
        disk,
        line,
        star,
        tree,
        gold,
        glint,
        dark,
        sky,
        deep,
        eye,
        enamel,
        mist,
        snow,
        ink,
      });
    } else {
      for (let i = 0; i < 115; i++) {
        let x = rand() * 430 - 215,
          y = rand() * 223 - 215;
        disk(x, y, rand() * 1.65 + 0.7, glint);
      }
      for (let [x, y, r] of [
        [-114, -139, 10],
        [9, -117, 13],
        [147, -102, 9],
        [-158, -69, 8],
        [10, -184, 6],
        [115, -46, 6],
        [-72, -79, 6],
      ])
        star(x, y, r);
      const motif = m.pattern;
      if (motif === 'moon') {
        part(
          [-93, -176, 186, 186],
          (t, s) => ({ dx: s * 26 * sin2(0.9 * t), dy: s * 25 * (1 - cos2(0.9 * t)) }),
          () => {
            disk(0, -83, 88, gold);
            disk(0, -83, 81, glint);
            disk(0, -83, 75, mist);
            for (let j = 0; j < 5; j++) line(-56 + j * 4, -104 + j * 10, -14 + j * 4, -104 + j * 10, gold, 2);
          }
        );
      } else if (theme === 2) {
        part(
          [-251, -296, 502, 404],
          (t, s) => ({ dy: s * 32 * cos2(1.04 * t) }),
          () => {
            for (let j = 0; j < 46; j++) {
              let t = (tau2 * j) / 46;
              line(sin2(t) * 76, cos2(t) * 76 - 55, sin2(t) * 240, cos2(t) * 240 - 55, gold, j % 2 ? 1.5 : 3);
            }
            disk(0, -55, 70, gold);
            disk(0, -55, 62, glint, 3);
          }
        );
      } else if (theme === 3) {
        c.save();
        c.translate(0, -82);
        part(
          [-163, -100, 326, 200],
          (t, s) => ({ dx: s * 24 * sin2(0.94 * t), dy: s * 14 * sin2(1.88 * t) }),
          () => {
            c.rotate(-0.34);
            const ring = 'M-135 0 C-135 -31 135 -31 135 0 C135 31 -135 31 -135 0Z';
            path(ring, gold, 7);
            disk(0, 0, 71, gold);
            disk(0, 0, 61, ink(121));
            for (let j = -4; j < 5; j++)
              line(-sqrt(3600 - j * j * 169), j * 13, sqrt(3600 - j * j * 169), j * 13, glint, 4);
            path('M-135 0C-135 33 135 33 135 0', dark, 16);
            path('M-135 0C-135 33 135 33 135 0', glint, 7);
          }
        );
        c.restore();
      } else {
        disk(69, -124, 43, glint);
        disk(81, -134, 38, sky);
      }
      if (['sprout', 'blossom', 'maple', 'wheat', 'swallow', 'wave'].includes(motif)) {
        path('M-240 44Q-140 -34 -16 38T260 -16V116H-250Z', deep);
        for (let j = 0; j < 6; j++) {
          c.save();
          c.translate(0, j * 9);
          path('M-240 44Q-140 -34 -16 38T260 -16', j % 2 ? mist : gold, 2.4);
          c.restore();
        }
        if (motif === 'wave') {
          path('M-220 42Q-135 41 -63 -65Q22 -181 107 -76Q28 -105 13 -43T146 24Q40 128 -220 78Z', mist);
          for (let j = 0; j < 8; j++) {
            c.save();
            c.translate(-8 * j, 9 * j);
            c.scale(1 - j * 0.05, 1 - j * 0.043);
            path('M-224 34C-50 85 -67 -188 99 -79', j % 2 ? deep : glint, 5);
            c.restore();
          }
          part(
            [-107, -142, 244, 123],
            (t, s) => ({
              steps: 12,
              bend: (x, y) => [
                s * 18 * sin2(3 * t + y * 0.018) * (-y / 128),
                s * 13 * cos2(3 * t) * (-y / 128),
              ],
            }),
            () =>
              path(
                'M-100 -28Q-54 -132 42 -128Q119 -126 126 -40Q102 -81 84 -53Q78 -88 49 -63Q56 -87 22 -71Q3 -42 -37 -54L-31 -31L-77 -36Z',
                snow
              )
          );
          for (let j = 0; j < 33; j++) {
            const x = rand() * 177 - 73,
              y = -45 - rand() * 98,
              r = rand() * 4 + 1;
            part(
              [x - 6, y - 6, 12, 12],
              (t, s) => {
                const u = (t * 0.84 + j * 0.381) % 1;
                return { dx: s * 41 * u, dy: -s * 163 * u * (1 - u), alpha: 1 - s * (1 - sin2(PI2 * u)) };
              },
              () => disk(x, y, r, glint)
            );
          }
        } else if (motif === 'swallow') {
          for (const [x, y, scale3] of [
            [-18, -67, 1],
            [99, 5, 0.38],
            [-129, -108, 0.31],
          ]) {
            c.save();
            c.translate(x, y);
            c.scale(scale3, scale3);
            c.rotate(-0.23);
            const flap = (side) => (t, power) => {
              const a = power * (0.48 + 0.45 * sin2(t * 10 + scale3 * 3));
              return { px: -10, py: -8, sy: 1 - 0.55 * a, angle: side * 0.16 * a };
            };
            part([-145, -95, 154, 110], flap(-1), () => {
              path('M-138 -89Q-43 -69 4 -16L-4 6L-21 1Z', gold);
              path('M-98 -64L-11 -9M-64 -39L-9 -4', dark, 3);
            });
            part([-24, -26, 98, 150], flap(1), () => {
              path('M-13 -11L39 -20Q10 27 61 116Q-7 71 -13 26Z', gold);
              path('M11 24L38 81M3 21L21 66', dark, 3);
            });
            path('M-23 -7Q20 -45 47 -30L70 -23L45 -15Q40 3 -13 26L-108 81L-55 23L-141 36L-20 -1Z', gold);
            path('M-81 29L-8 12', dark, 3);
            disk(33, -25, 4, eye);
            c.restore();
          }
        } else if (motif === 'maple') {
          c.save();
          c.translate(0, -50);
          c.rotate(-0.24);
          part(
            [-144, -132, 288, 260],
            (t, s) => ({
              steps: 18,
              bend: (x, y) => {
                const flex = ((121 - y) / 252) ** 2;
                return [s * flex * 24 * sin2(t * 2.2 - 0.014 * y), s * flex * 7 * sin2(t * 2.2)];
              },
            }),
            () => {
              path(
                'M0 108V-124L27 -76L49 -92L38 -17L80 -57L85 -35L126 -40L111 -4L136 1L68 52L79 74L8 62L-7 62L-79 74L-68 52L-136 1L-111 -4L-126 -40L-85 -35L-80 -57L-38 -17L-49 -92L-27 -76L0 -124Z',
                gold
              );
              line(0, -103, 0, 121, glint, 6);
              for (const sign of [-1, 1]) {
                c.save();
                c.scale(sign, 1);
                path('M2 48L98 -16M3 18L30 -52M22 36L74 46M50 18L66 -17', dark, 4);
                c.restore();
              }
            }
          );
          c.restore();
        } else if (motif === 'blossom') {
          path('M-178 77Q-29 50 25 -105M-124 69Q-163 -33 -91 -130M-66 30Q35 51 143 -49', gold, 6);
          for (const [x, y, r] of [
            [-84, -92, 39],
            [5, -44, 67],
            [-105, 5, 47],
            [112, -23, 42],
            [-29, -150, 24],
            [77, 42, 24],
          ]) {
            c.save();
            c.translate(x, y);
            c.scale(r / 60, r / 60);
            for (let j = 0; j < 5; j++) {
              c.rotate(tau2 / 5);
              const petal = 'M0 0C-26 -15 -36 -63 -10 -61L0 -52L10 -61C36 -63 26 -15 0 0';
              part([-30, -69, 60, 75], petalPose((x + 106) * 4e-3 + j * 0.087), () => {
                path(petal, mist);
                path(petal, gold, 4);
                line(0, 0, 0, -32, glint, 3);
              });
            }
            cover(() => disk(0, 0, 11, glint));
            c.restore();
          }
        } else {
          const wheat = motif === 'wheat';
          for (const a of wheat ? [-0.44, 0, 0.44] : [0]) {
            c.save();
            c.translate(0, 77);
            c.rotate(a);
            const stem = () => path('M0 0Q-8 -89 0 -209', glint, 5);
            if (wheat) {
              part([-40, -268, 80, 278], branch(a * 4, 250), () => {
                stem();
                for (let j = 0; j < 12; j++) {
                  c.save();
                  c.translate(0, -98 - j * 9);
                  c.scale(j % 2 ? -1 : 1, 1);
                  path('M0 0Q-3 -23 24 -34Q26 -13 0 0Z', gold);
                  line(24, -34, 32, -57, glint, 2);
                  c.restore();
                }
              });
            } else {
              part([-12, -215, 24, 220], stemPose, stem);
              for (let j = 0; j < 4; j++) {
                const root = -33 - j * 37;
                c.save();
                c.translate(-3, root);
                c.scale(j % 2 ? -1 : 1, 1);
                part([-4, -85, 131, 94], leafPose(j, root), () => {
                  path('M0 0Q16 -79 121 -63Q100 9 0 0Z', gold);
                  path('M0 0Q61 -40 107 -57M52 -29L63 -49M57 -30L86 -28', dark, 3);
                });
                c.restore();
              }
            }
            c.restore();
          }
        }
      } else if (theme === 1 || theme === 4) {
        for (let y = -14; y < 126; y += 9) {
          for (let x = -310; x < 310; ) {
            let w = rand() * 75 + 14;
            line(x, y, x + w, y, abs(x - 53) < 47 ? gold : mist, 2 + rand() * 2);
            x += w + 5 + rand() * 12;
          }
        }
        if (theme === 1) {
          part([-136, -164, 264, 228], bob, () => {
            path('M-129 17Q0 30 118 13L78 56L-75 56Z', gold);
            path('M-113 27Q0 38 98 22L78 43L-87 45Z', deep);
            line(-15, -156, -15, 20, glint, 6);
            path(
              'M-26 -141 Q-101 -33 -124 3 L-24 -4 Q-62 -55 -26 -141Z M-6 -134 Q47 -75 98 -7 Q47 -21 -7 4Q19 -65 -6 -134',
              gold
            );
            path('M-16 -155L47 -143L-16 -127Z', gold);
            path('M-26 -141 Q-89 -50 -98 -10 M-6 -134 Q35 -63 68 -22', dark, 3);
          });
        } else {
          part([-48, -185, 274, 92], hinge(-44, -120, 0.41, 1.6), () =>
            path('M-42 -115L212 -180L220 -123Z', mist)
          );
          path('M-42 -100L-57 -100L-74 36L-7 36L-27 -100Z', gold);
          path('M-59 -82L-22 -65L-20 -43L-62 -60ZM-66 -32L-17 -12L-14 12L-69 -8Z', deep);
          path('M-78 -97H-6M-65 -106V-137H-23V-106Z', glint, 6);
          path('M-80 -137L-44 -165L-6 -137Z', gold);
          star(-44, -120, 13);
          path('M-220 57L-117 32L-75 19L-10 26L70 79L-220 88Z', deep);
          path('M-220 57L-117 32L-75 19L-10 26L70 79', gold, 4);
        }
        for (let [x, y] of [
          [-127, -87],
          [125, -59],
          [160, -30],
        ])
          path('M' + x + ' ' + y + 'q10 -6 18 6q8 -12 19 -10', glint, 3);
      } else {
        const heights = [];
        for (let x = -281; x < 284; x += 19) heights.push([x, 22 + rand() * 42 + abs(x) * 0.26]);
        const mountains = () => {
          path('M-330 12L-125 -68L-53 -23L-19 -53L36 -14L105 -78L330 47V122H-330Z', mist);
          path('M-220 7L-125 -68L-53 -23L-19 -53L36 -14L105 -78L225 5', glint, 3);
          path(
            'M-125 -68L-144 -30L-126 -38L-107 -27L-113 -46L-53 -23ZM105 -78L50 -14L94 -42L87 -21L113 -40L154 -25Z',
            snow
          );
          path('M-330 -65Q-142 -9 -32 20T330 -39V135H-330Z', deep);
          for (const [x, h] of heights) tree(x, 48, h);
          path('M-330 60Q-136 19 -54 40T330 34V128Q0 163 -330 128Z', snow);
        };
        if (theme === 0) mountains();
        else cover(mountains);
        if (theme === 0) {
          path('M-69 0L-26 -45L67 -33L98 14V53L-67 50Z', enamel);
          path('M-69 0V47H96V8M15 5V51', gold, 4);
          path('M-85 9L-26 -50L21 4L106 13L68 -37L-26 -50', snow, 9);
          path('M-26 -36L-56 -4H0ZM-42 12H-10V39H-42ZM32 18H77V42H32Z', glint);
          line(-26, 12, -26, 39, dark, 3);
          line(-42, 25, -10, 25, dark, 3);
          line(54, 18, 54, 42, dark, 3);
          line(32, 30, 77, 30, dark, 3);
          path('M40 -43V-69H54V-41', gold, 6);
          for (let i = 0; i < 7; i++) {
            part(
              [35, -87, 24, 22],
              (t, s) => {
                const u = (t * 0.47 + i / 7) % 1;
                const size2 = 0.45 + u * 1.38;
                return {
                  px: 47,
                  py: -76,
                  dx: u * (29 + 12 * sin2(t * 2 + u * 5)),
                  dy: -u * 88,
                  sx: size2,
                  sy: size2,
                  alpha: s * 0.57 * sin2(PI2 * u),
                };
              },
              () => {
                disk(47, -76, 8, snow);
                disk(41, -74, 4, snow);
              },
              true
            );
          }
        }
        cover(() => {
          for (let s of [-1, 1]) {
            tree(171 * s, 87, 133);
            tree(124 * s, 84, s === -1 ? 175 : 117);
            tree(94 * s, 93, 59);
          }
        });
      }
    }
    cover(() => {
      if (weekly) path('M-186 124Q-76 111 0 145Q76 111 186 124V230H-186Z', sky);
      openBook();
      if (weekly) weekStamp();
      else star(0, 192, 10);
    });
  } else {
    if (!shaped) {
      disk(0, 0, 218, ink(129));
      if (!m.thinFrame) {
        disk(0, 0, 206, dark, 2);
        disk(0, 0, 202, gold, 2);
        for (let j = 0; j < 96; j++) {
          const a = (tau2 * j) / 96;
          line(sin2(a) * 183, cos2(a) * 183, sin2(a) * 198, cos2(a) * 198, ink(83), 2);
        }
        disk(0, 0, 178, ink(77), 2);
        disk(0, 0, 173, glint, 2);
      }
    }
    const fit = shaped ? (m.shape === 'star' ? 0.88 : 1) : m.thinFrame ? 0.92 : 0.79;
    if (m.shape === 'shield') c.translate(0, -12);
    c.scale(fit, fit);
    star(0, -165, 20, 8);
    star(-42, -159, 7);
    star(42, -159, 7);
    const font = fonts[m.backFont];
    const engraved = (str, y, sz) => {
      label(str, y + 1.5, sz, ink(201), font, 700, 286);
      label(str, y, sz, ink(78, 0, 255), font, 700, 286);
    };
    const signed = m.nickname.trim();
    engraved(name, signed ? -89 : -73, 43);
    const divider = signed ? -39 : -12;
    line(-94, divider, 94, divider, ink(102, 0, 154), 2);
    if (signed) engraved(signed, 14, 35);
    engraved(stamp, signed ? 79 : 49, 26);
    path('M0 147Q-19 130 -47 132V163Q-15 162 0 176Q15 162 47 163V132Q19 130 0 147V176', ink(98, 0, 174), 4);
  }
  if (!reverse && hourStep?.slots && m.pattern !== 'laurel') {
    cover(() => paintGems(m, { ctx: () => c, path, ink, gold, glint }));
  } else if (!reverse && m.period === 'month') {
    cover(() => {
      for (let j = 0; j < m.ornament; j++) star((j - (m.ornament - 1) / 2) * 29, -174, 12, 5);
    });
  }
  c.restore();
  if (shaped && !reverse) {
    c.save();
    c.clip(inset(windowRadius));
    cover(() => {
      if (drawDecor) {
        const tips = { hex: [230, 0], oct: [220, 0], shield: [0, 223], star: [0, -217] };
        const [x, y] = tips[m.shape];
        for (const sign of x ? [-1, 1] : [1]) {
          star(sign * x, y, 16, 8);
          if (m.decor === 'laurel') {
            for (const d of [-1, 1]) {
              c.save();
              c.translate(sign * x, y);
              if (!x) c.rotate(PI2 / 2);
              c.scale(1, d);
              path('M0 19Q-12 30 0 46Q12 30 0 19', gold);
              line(0, 22, 0, 39, dark, 2);
              c.restore();
            }
          }
        }
      }
    });
    legend(m.top, false);
    if (!hourStep) legend(m.bottom, true);
    c.restore();
  }
  return cv;
}
function die(m, reverse, size, date, stamp, contour) {
  const n = size,
    R = n / 2,
    shaped = !!m.thinFrame || m.shape !== 'circle';
  const cv = paintDie(m, reverse, size, date, stamp, contour);
  const pixels = cv.getContext('2d').getImageData(0, 0, n, n).data,
    L = n * n,
    h = new Float32Array(L),
    mix2 = new Float32Array(L),
    value = new Float32Array(L),
    lettering = reverse || m.previewDie ? new Uint8Array(L) : null;
  for (let y = 0, k = 0; y < n; y++)
    for (let x = 0; x < n; x++, k++) {
      let r = (sqrt((x - R) ** 2 + (y - R) ** 2) * 300) / R;
      let v2 = pixels[k * 4] / 23;
      if (!shaped && r > 277) v2 = 5 + 3.5 * sin2((r - 277) * 0.14) + 1.9 * cos2((r - 277) * 0.63);
      if (!shaped && r > 300 - m.bevel) v2 -= 5 * ((r - 300 + m.bevel) / m.bevel) ** 2;
      h[k] = (shaped || r < 265) && m.relief === 'incised' ? 12 - v2 : v2;
      mix2[k] = pixels[4 * k + 1] / 255;
      value[k] = pixels[4 * k + 2] / 114;
      if (lettering && pixels[4 * k] < 125 && pixels[4 * k + 1] === 0) lettering[k] = pixels[4 * k + 2];
    }
  function smooth(src, w) {
    let a = new Float32Array(L),
      out = new Float32Array(L);
    for (let i = 0; i < L; i++) {
      let s = 0;
      for (let j = -w; j <= w; j++) s += src[min(L - 1, max(i + j, 0))];
      a[i] = s / (2 * w + 1);
    }
    for (let i = 0; i < L; i++) {
      let s = 0;
      for (let j = -w; j <= w; j++) s += a[min(L - 1, max(i + j * n, 0))];
      out[i] = s / (2 * w + 1);
    }
    return out;
  }
  const blur = smooth(h, max(1, round(n / 500))),
    wide = smooth(blur, max(1, round(n / 92))),
    u = new Float32Array(L),
    v = new Float32Array(L),
    light = new Float32Array(L);
  for (let i = n; i < L - n; i++) {
    const sc = n / 2350;
    u[i] = (blur[i - 1] - blur[i + 1]) * sc + (wide[i - 1] - wide[i + 1]) * sc * 0.7;
    v[i] = (blur[i - n] - blur[i + n]) * sc + (wide[i - n] - wide[i + n]) * sc * 0.7;
    light[i] = max(0.3, 1 + min(0, blur[i] - wide[i]) * 0.22) * (1 + (rand() - 0.5) * 0.07);
  }
  return { u, v, light, n, mix: mix2, value, lettering };
}

// render.js
const { PI: PI3, sin: sin3, cos: cos3, max: max2, min: min2, hypot, abs: abs2 } = Math;
const rgb = (hex) =>
  hex
    .slice(1)
    .match(/../g)
    .map((x) => parseInt(x, 16));
const mix = (p, q, t) => p.map((v, j) => v + (q[j] - v) * t);
function faceMetals(m, reverse) {
  const body = rgb(metals[m.metal][1]);
  const dark = m.metal === 'black' || m.metal === 'violet';
  const raised = !reverse && !m.previewDie && m.shape !== 'circle' && dark;
  return {
    metal: raised ? mix(body, rgb(metals.champagne[1]), 0.72) : body,
    reflectionScale: reverse && dark && !m.previewDie ? 0.42 : 1,
    engraving: rgb(dark ? '#ffe4a9' : '#92501f'),
  };
}
function outline(m) {
  const n = { circle: 144, hex: 6, oct: 8, star: 10 }[m.shape];
  let corners;
  if (m.shape === 'shield') {
    corners = [
      [0, -0.96],
      [0.4, -0.85],
      [0.89, -0.79],
      [0.86, 0],
      [0.79, 0.32],
      [0.62, 0.58],
      [0.34, 0.81],
      [0, 1],
      [-0.34, 0.81],
      [-0.62, 0.58],
      [-0.79, 0.32],
      [-0.86, 0],
      [-0.89, -0.79],
      [-0.4, -0.85],
    ];
  } else {
    corners = Array.from({ length: n }, (_, i) => {
      const a = (2 * PI3 * i) / n + (n === 6 || n === 8 ? PI3 / n : 0);
      let r = 1;
      if (m.shape === 'star' && i % 2) r = 0.69;
      return [sin3(a) * r, -cos3(a) * r];
    });
  }
  const points = [];
  const fraction = 3e-3 + m.rounding * 42e-4;
  corners.forEach((p, i) => {
    const length = corners.length;
    const a = mix(p, corners[(i + length - 1) % length], fraction),
      b = mix(p, corners[(i + 1) % length], fraction);
    const steps = length > 100 ? 1 : 12;
    for (let k = 0; k <= steps; k++) {
      const t = k / steps;
      points.push(mix(mix(a, p, t), mix(p, b, t), t));
    }
  });
  const path = new Path2D();
  for (const [x, y] of points) path.lineTo(x, y);
  path.closePath();
  return { path, points };
}
function basis(yaw, pitch) {
  const cy = cos3(yaw),
    sy = sin3(yaw),
    cp = cos3(pitch),
    sp = sin3(pitch);
  const u = [cy, sp * sy, -cp * sy],
    v = [0, cp, sp];
  const normal = [sy, -sp * cy, cp * cy];
  return { u, v, normal, sign: normal[2] < 0 ? -1 : 1 };
}
function sides(c, points, { u, v, normal }, m, alloy) {
  const half = m.thickness / 46,
    tx = normal[0] * half,
    ty = normal[1] * half;
  if (hypot(tx, ty) < 1e-4) return;
  const sunlight = (m.direction * PI3) / 180;
  const faces = [];
  let length = 0;
  for (let i = 0; i < points.length; i++) {
    const a = points[i],
      b = points[(i + 1) % points.length];
    const dx = b[0] - a[0],
      dy = b[1] - a[1],
      ds = hypot(dx, dy);
    const parts = Math.ceil(ds * 80);
    if (dy * u[2] - dx * v[2] > 0) {
      const light = ((dy * u[0] - dx * v[0]) * cos3(sunlight) + (dy * u[1] - dx * v[1]) * sin3(sunlight)) / ds;
      for (let j = 0; j < parts; j++) {
        const x = a[0] + (dx * j) / parts,
          y = a[1] + (dy * j) / parts;
        const period = (length + (ds * j) / parts) * 146;
        const ridge =
          m.edge === 'reed' ? cos3(period) * 0.26 : m.edge === 'diamond' ? sin3(period * 0.34) * 0.31 : 0;
        faces.push({
          z: x * u[2] + y * v[2],
          X: x * u[0] + y * v[0],
          Y: x * u[1] + y * v[1],
          dx: (dx * u[0] + dy * v[0]) / parts,
          dy: (dx * u[1] + dy * v[1]) / parts,
          f: 0.62 + 0.36 * light + ridge,
        });
      }
    }
    length += ds;
  }
  faces.sort((a, b) => a.z - b.z);
  c.lineWidth = 3e-3;
  for (const { X, Y, dx, dy, f } of faces) {
    c.beginPath();
    c.moveTo(X - tx, Y - ty);
    c.lineTo(X + dx - tx, Y + dy - ty);
    c.lineTo(X + dx + tx, Y + dy + ty);
    c.lineTo(X + tx, Y + ty);
    c.closePath();
    c.strokeStyle = c.fillStyle = 'rgb(' + alloy.map((x) => x * f * m.brightness * 0.01).join(',') + ')';
    c.fill();
    c.stroke();
  }
}
function glazeColors(m) {
  const fire = weeklyFace(m) && (m.pattern === 'hearth' || m.pattern === 'lantern');
  const accentColor = fire ? '#e76b29' : accents[m.pattern];
  const hex = m.previewDie || accentColor ? m.accent || accentColor : null;
  if (!hex) return { accent: [-1, -1, -1], low: [0, 0, 0], high: [0, 0, 0] };
  const accent = rgb(hex).map((x) => x / 255);
  const shade2 = hourArt[m.pattern]?.shade;
  if (shade2 && !m.accent) return { accent, low: rgb(shade2).map((x) => x / 255), high: accent };
  const petal = m.pattern === 'lotus';
  const low = accent.map((x) => x * (petal ? 0.2 + 0.75 * x : 0.54 + 0.18 * x));
  const high = petal ? mix(accent, [1, 0.965, 0.925], 0.75) : accent.map((x) => 1.07 * x);
  return { accent, low, high };
}
function shade(texture2, map, m, axes, size) {
  const { u, v, normal, sign } = axes,
    { n, mix: mask, value, light } = map;
  const ctx = texture2.getContext('2d');
  texture2.width = texture2.height = size;
  const im = ctx.createImageData(size, size),
    p = im.data;
  const { accent, low, high } = glazeColors(m);
  const { metal: alloy, engraving, reflectionScale } = faceMetals(m, sign < 0);
  const secondary = sign > 0 && accent[0] >= 0,
    enamel = rgb(m.enamel),
    alpha = m.opacity * 0.01,
    gloss = m.gloss * 0.01;
  const a = (m.direction * PI3) / 180,
    lx = cos3(a),
    ly = sin3(a);
  const rough = m.roughness * 0.01,
    ref = m.reflection * 0.01 * reflectionScale * (m.finish === 'matte' ? 0.42 : 1);
  const brushed = m.finish === 'brush',
    aged = m.finish === 'antique',
    brightness = m.brightness * 0.01;
  const shaped = m.shape !== 'circle';
  const lightFront = sign > 0 && !m.previewDie && (shaped || weeklyFace(m));
  const sceneBottom = shaped ? 1 : (150 / 300) * artworkScale(m);
  const pageHighlight = [0.12, 0.13, 0.16];
  const shadowTint = [0.04, 0.15, 0.22];
  const spec = 1 + rough * 5,
    spread = 2.1 / spec;
  for (let j = 0, i = 0; j < size; j++) {
    const y = ((j + 0.5) * 2) / size - 1,
      scan = brushed ? 0.06 * sin3((j * 900) / size) : 0;
    const scene = lightFront && y < sceneBottom;
    const row = Math.floor(((j + 0.5) * n) / size) * n;
    for (let x = 0; x < size; x++, i += 4) {
      const fx = ((x + 0.5) * 2) / size - 1;
      if (m.shape === 'circle' && fx * fx + y * y > 1.005) continue;
      const k = row + Math.floor(((x + 0.5) * n) / size);
      const sx = map.u[k] * m.depth,
        sy = map.v[k] * m.depth,
        len = 1 / Math.sqrt(1 + sx * sx + sy * sy);
      const X = (sign * (normal[0] + u[0] * sx) + v[0] * sy) * len,
        Y = (sign * (normal[1] + u[1] * sx) + v[1] * sy) * len,
        Z = (sign * (normal[2] + u[2] * sx) + v[2] * sy) * len;
      const d = X * lx + Y * ly,
        diffuse = max2(0, 0.84 * d + Z * 0.55);
      const s = -d + fx * 0.24 + y * 0.16,
        h = X * ly - Y * lx + fx * 0.12;
      const a2 = (s + 0.29) ** 2,
        b2 = (s - 0.45) ** 2,
        c2 = (h + 0.63) ** 2;
      const shine =
        ref * (1 / (1 + (84 * a2) / spec) + 0.58 / (1 + (200 * b2) / spec) + 0.43 / (1 + (115 * c2) / spec));
      const luster =
        ref * (0.61 / (1 + 10 * spread * a2) + 0.38 / (1 + 16 * spread * b2) + 0.18 / (1 + 15 * spread * c2));
      const satin = 0.52 + 0.4 * diffuse + 0.13 * cos3(3.8 * s - 1) + scan;
      const recess = map.lettering ? map.lettering[k] / 255 : 0;
      const metalLight = max2(0.56, 1 + (light[k] - 1) * (1 + rough * 0.46)) * (aged ? 0.81 * light[k] : 1);
      const M = mask[k] * alpha;
      const book = sign > 0 && !m.previewDie && value[k] * 114 - mask[k] * 255 > 204;
      const ridge = book ? min2(1, max2(0, (value[k] * 114 - 220) / 35)) : 0;
      const level = min2(1, value[k] / (2.237 * max2(mask[k], 0.01)));
      const t = secondary ? min2(1, max2(0, (level - 0.49) * 10)) : 0;
      const tint = t * t * (3 - 2 * t);
      const amount = min2(1, max2(0, (level - 0.615) * 3.4));
      const shade2 = min2(0.45, max2(0, 1 - light[k]) * 0.87);
      const highlight = gloss * ((1 - tint) * (45 * shine ** 2 + 17 * shine) + tint * 19 * shine);
      for (let channel = 0; channel < 3; channel++) {
        let gold = (alloy[channel] * satin + (255 - alloy[channel] * 0.47) * luster * 0.74) * metalLight;
        if (sign < 0 && !m.previewDie) {
          gold += (alloy[channel] * (0.93 + 0.12 * diffuse) + 40 * luster - gold) * 0.4;
          gold += (engraving[channel] * (0.86 + 0.25 * diffuse) - gold) * recess;
        } else if (m.previewDie) {
          gold *= 1 - 0.77 * recess;
        } else if (book) {
          const fill =
            alloy[channel] * (0.91 + 0.1 * diffuse) + 255 * (0.19 * luster + pageHighlight[channel] * ridge);
          gold += (fill - gold) * 0.66;
        } else if (scene) {
          const fill = alloy[channel] * (0.9 + 0.13 * diffuse) + 255 * 0.22 * luster;
          gold += (fill - gold) * 0.56 - alloy[channel] * shadowTint[channel] * max2(0, 1 - light[k]);
        }
        const primary = enamel[channel] * level * 2.237 * (0.84 + diffuse * 0.44);
        const glaze = 255 * (low[channel] + (high[channel] - low[channel]) * amount) * (0.902 + 0.17 * diffuse);
        const color2 = primary + (glaze - primary) * tint;
        const pigment = color2 * (1 - shade2 * (0.1 + 0.5 * (1 - min2(1, color2 / 255)))) + highlight;
        p[i + channel] = brightness * (gold * (1 - M) + pigment * M);
      }
      p[i + 3] = 255;
    }
  }
  ctx.putImageData(im, 0, 0);
}
function rim(c, geometry, m, alloy, angle) {
  const dx = cos3(angle),
    dy = sin3(angle);
  const gradient = c.createLinearGradient(-dx, -dy, dx, dy);
  for (const [pos, f] of [
    [0, 0.42],
    [0.12, 1.32],
    [0.26, 0.78],
    [0.37, 1.5],
    [0.51, 0.52],
    [0.64, 1.08],
    [0.83, 0.65],
    [0.93, 1.31],
    [1, 0.8],
  ]) {
    gradient.addColorStop(pos, 'rgb(' + alloy.map((x) => (x * f * m.brightness) / 100).join(',') + ')');
  }
  const inset = m.bevel * 3e-3;
  for (const [s, col] of [
    [1, gradient],
    [1 - inset, '#422712'],
    [0.993 - inset, gradient],
    [0.954 - inset, '#301d13'],
    [0.944 - inset, gradient],
  ]) {
    c.save();
    c.scale(s, s);
    c.fillStyle = col;
    c.fill(geometry.path);
    c.restore();
    if (m.thinFrame) break;
  }
}
function dieKey(m, reverse, res, date, stamp) {
  return JSON.stringify([
    reverse,
    m.previewDie ? m.id : null,
    !!m.thinFrame,
    res,
    m.shape,
    m.rounding,
    allowsFrameDecor(m) ? m.decor : 'plain',
    m.bevel,
    m.relief,
    m.period,
    m.period === 'week' && m.issue,
    m.number,
    m.ornament,
    m.gems || 0,
    m.ornament ? m.period : null,
    date,
    ...(reverse
      ? [stamp, m.backFont, m.name, m.nickname]
      : [m.top, m.bottom, m.font, m.size, m.spacing, m.arc, m.offset, m.pattern]),
  ]);
}
const MedalRenderer = class {
  constructor() {
    this.cache = new Map();
    this.texture = document.createElement('canvas');
  }
  clear() {
    this.cache.clear();
  }
  draw(canvas, m, { yaw = 0, pitch = 0, zoom = 1, size = 840, date, stamp, locked = false }) {
    const axes = basis(yaw, pitch),
      { u, v, normal, sign } = axes;
    const reverse = sign < 0;
    const res = size <= 160 ? 384 : min2(size, 1536);
    const key = dieKey(m, reverse, res, date, stamp);
    const geometry = outline(m);
    if (!this.cache.has(key)) {
      if (this.cache.size >= 4) this.cache.delete(this.cache.keys().next().value);
      this.cache.set(key, die(m, reverse, res, date, stamp, geometry.path));
    }
    const c = canvas.getContext('2d');
    if (canvas.width !== size) canvas.width = canvas.height = size;
    c.resetTransform();
    c.clearRect(0, 0, size, size);
    const r = size * 0.473 * zoom;
    c.setTransform(r, 0, 0, r, size / 2, size / 2);
    const alloy = rgb(metals[m.metal][1]);
    const frame = m.thinFrame ? rgb(metals.champagne[1]) : alloy;
    sides(c, geometry.points, axes, m, frame);
    if (abs2(normal[2]) < 1e-3) return;
    const half = (m.thickness / 46) * sign;
    c.transform(u[0] * sign, u[1] * sign, v[0], v[1], normal[0] * half, normal[1] * half);
    rim(c, geometry, m, frame, (m.direction * PI3) / 180 + yaw);
    const radius = 1 - m.border * 5e-3 - m.bevel * 2e-3;
    c.save();
    c.scale(radius, radius);
    c.clip(geometry.path);
    shade(this.texture, this.cache.get(key), m, axes, res);
    if (size < res) c.imageSmoothingQuality = 'high';
    c.drawImage(this.texture, -1, -1, 2, 2);
    c.restore();
    // Only the still, locked front needs this pass in the Canvas fallback.
    if (locked) {
      const image = c.getImageData(0, 0, size, size);
      const pixels = image.data;
      for (let i = 0; i < pixels.length; i += 4) {
        const gray = .88 * (.2126 * pixels[i] + .7152 * pixels[i + 1] + .0722 * pixels[i + 2]);
        pixels[i] = pixels[i + 1] = pixels[i + 2] = gray;
      }
      c.putImageData(image, 0, 0);
    }
  }
};

// webgl.js
const RESOLUTION = 2048;
const color = (hex) =>
  hex
    .slice(1)
    .match(/../g)
    .map((v) => parseInt(v, 16) / 255);
const bakeVertex = `#version 300 es
out vec2 uv;
void main(){
  uv=vec2((gl_VertexID<<1)&2,gl_VertexID&2);
  gl_Position=vec4(uv*2.-1.,0.,1.);
}`;
const bakeFragment = `#version 300 es
precision highp float;
in vec2 uv;
out vec4 relief;
uniform sampler2D die;
uniform bool roundDie, incised, reverseFace, sprites;
uniform float bevel;
float heightAt(vec2 pos, float lod){
  vec4 sampleDie=textureLod(die,pos,lod);
  float h=(sprites?mix(.225,sampleDie.r,sampleDie.a):sampleDie.r)*11.087;
  float r=length(pos-.5)*600.;
  if(roundDie && r>277.){
    h=5.+3.5*sin((r-277.)*.14)+1.9*cos((r-277.)*.63);
    float t=max(0.,(r-300.+bevel)/bevel);
    h-=5.*t*t;
  }
  return incised && (!roundDie || r<265.) ? 12.-h : h;
}
vec2 slope(float lod,float stepSize){
  vec2 d=vec2(stepSize/float(textureSize(die,0).x),0.);
  return vec2(heightAt(uv-d,lod)-heightAt(uv+d,lod),
              heightAt(uv-d.yx,lod)-heightAt(uv+d.yx,lod))/stepSize;
}
void main(){
  vec3 raw=textureLod(die,uv,0.).rgb;
  // Average across the engraved stroke before lighting its two shoulders.
  vec2 s=.83*slope(2.25,3.75)+.56*slope(4.85,13.);
  float cavity=max(.3,1.+min(0.,heightAt(uv,2.25)-heightAt(uv,4.85))*.22);
  float recess=reverseFace && raw.r<.49 && raw.g<.001 ? raw.b : 0.;
  relief=vec4(.5+.5*s/(1.+abs(s)),cavity,recess);
}`;
const vertex = `#version 300 es
layout(location=0) in vec3 position;
layout(location=1) in vec3 detail;
layout(location=2) in vec2 edgeNormal;
uniform mat3 pose;
uniform float halfDepth;
out vec2 xy;
out vec3 data;
out vec2 wall;
void main(){
  xy=position.xy;
  data=detail;
  wall=edgeNormal;
  vec3 p=pose*vec3(xy,position.z*halfDepth);
  gl_Position=vec4(.946*p.x,-.946*p.y,-.5*p.z-(detail.z<0.?0.00001:0.),1.);
}`;
const fragment = `#version 300 es
precision highp float;
in vec2 xy,wall;
in vec3 data;
out vec4 frag;
uniform sampler2D die, relief, atlas;
uniform float faceRadius;
float coverage=1.;
uniform mat3 pose;
uniform vec2 sun;
uniform vec3 metal, engraving, enamel, accent, accentLow, accentHigh;
uniform float depth, brightness, roughness, reflection, gloss, opacity, face;
uniform int finish, edge;
uniform bool simplified, thinFrame, weekly, shaped, locked;
uniform vec3 rimMetal;
uniform float artScale;
${motionGLSL}

vec3 plate(){
  bool actor=data.z<0.;
  vec2 local=actor ? xy/faceRadius : vec2(data.x*face,data.y);
  vec2 pixel=local*300.;
  float mask=textureLod(atlas,(pixel+vec2(300.,1748.))/2048.,0.).a;
  pixel/=artScale;
  float power=face>0.?amount*fadeEdge(pixel)*mask:0.;
  vec2 uv=actor ? data.xy : local*.5+.5;
  vec4 r=texture(relief,uv);
  vec4 texel=texture(die,uv);
  vec3 raw=texel.rgb;
  if(actor)coverage=mask*texel.a*(-data.z);
  vec2 t=r.rg*2.-1.;
  vec2 slope=t/max(vec2(.005),1.-abs(t));
  if(actor)slope=mat2(wall.x,wall.y,-wall.y,wall.x)*slope;
  vec3 N=pose*normalize(vec3(slope.x*depth*face,slope.y*depth,face));
  float d=dot(N.xy,sun);
  float diffuse=max(0.,.84*d+.55*N.z);
  float a=-d+dot(local,vec2(.24,.16));
  float b=dot(N.xy,vec2(sun.y,-sun.x))+local.x*.12;
  vec3 lobes=vec3(a+.29,a-.45,b+.63);
  float shine=reflection*dot(vec3(1.,.58,.43),1./(1.+vec3(84.,200.,115.)*lobes*lobes/(1.+roughness*5.)));
  float grain=fract(52.982*fract(dot(floor(uv*1250.),vec2(.06711056,.00583715))))-.5;
  if(simplified){
    // Satin finish. The inset colour fields and the raised figures share
    // a single light source, without the rippled highlights of the old rim.
    float grainScale=1.+grain*.041;
    float band=.5+.5*cos(4.1*a-1.3*b+.6);
    float contact=clamp(.42+.58*r.b,.55,1.);
    float light=.58+.35*diffuse+.16*band;
    vec3 gold=metal*light+vec3(1.,.94,.87)*(.18*shine+.035*band);
    float tint=clamp((raw.b-.52)*5.,0.,1.);
    vec3 field=mix(enamel,accent,tint)*raw.b*2.237*(1.-.5*tint);
    field=field*(.84+.35*diffuse-.085*local.y)+.085*shine;
    float lettering=smoothstep(.1,.95,raw.b)*(1.-raw.g);
    return mix(gold*(1.-.55*lettering),field,raw.g)*contact*grainScale;
  }
  // Broad reflections follow the actual relief. Avoid subpixel alternating
  // bands along fine gold wire, even as the light moves across the face.
  float satin=.52+.40*diffuse+.13*cos(3.8*a-1.);
  if(finish==1)satin+=.06*sin(local.y*450.);
  vec3 spread=vec3(10.,16.,15.)*(2.1/(1.+roughness*5.));
  float luster=reflection*dot(vec3(.61,.38,.18),1./(1.+spread*lobes*lobes));
  vec3 alloy=metal*satin+(1.-metal*.47)*luster*.74;
  float contact=1.-r.b;
  float patina=finish==2 ? .81*r.b : 1.;
  alloy*=max(.56,1.-contact*(1.+roughness*.46))*(1.+grain*.07)*patina;

  if(face<0.){
    alloy=mix(alloy,metal*(.93+.12*diffuse)+(40./255.)*luster,.4);
    alloy=mix(alloy,engraving*(.86+.25*diffuse),r.a);
  } else if(!actor && raw.b-raw.g>.80){
    // On the unglazed front, blue 220–255 marks the book and its raised lines.
    float ridge=clamp((raw.b*255.-220.)/35.,0.,1.);
    vec3 fill=metal*(.91+.10*diffuse)+.19*luster+vec3(.12,.13,.16)*ridge;
    alloy=mix(alloy,fill,.66);
  } else if(shaped || (weekly && pixel.y<150.)){
    // The same warm bounce reaches the die and the animated relief.
    vec3 fill=metal*(.90+.13*diffuse)+.22*luster;
    alloy=mix(alloy,fill,.56)-metal*vec3(.04,.15,.22)*contact;
  }

  // A filtered edge between enamel and gold has partial coverage. Recover
  // the glaze value before selecting a hue, then apply coverage only once.
  float value=clamp(raw.b/max(raw.g,.01),0.,1.);
  float tint=accent.r>=0. && face>0. ? smoothstep(.49,.59,value) : 0.;
  vec3 primary=enamel*(value*2.237)*(.84+.44*diffuse);
  vec3 secondary=mix(accentLow,accentHigh,clamp((value-.615)*3.4,0.,1.));
  secondary*=.902+.17*diffuse;
  vec3 pigment=mix(primary,secondary,tint);
  // Saturate recesses in the glaze's own hue instead of adding black.
  float shade=min(.45,contact*.87);
  pigment*=1.-shade*(.10+.5*(1.-clamp(pigment,0.,1.)));
  pigment+=gloss*mix(.176*shine*shine+.067*shine,.074*shine,tint);
  pigment*=1.+grain*.018;
  vec3 surface=mix(alloy,pigment,raw.g*opacity);
  return actor ? surface : animatePlate(surface,pixel,power);
}
vec3 edgeLight(){
  vec2 n=(pose*vec3(wall,0.)).xy;
  float d=dot(n,sun);
  float pitch=data.x*146.;
  float ridge=edge==1 ? cos(pitch) : edge==2 ? cos(pitch*.37+data.y*6.)*cos(pitch*.37-data.y*6.) : 0.;
  if(thinFrame){
    float sheen=.5+.5*cos(5.*d-.8);
    if(data.z<1.5)return rimMetal*(.9+.23*d+.21*sheen)*data.x;
    return rimMetal*(.64+.24*d+.14*sheen+.07*data.y+.26*ridge);
  }
  if(data.z<1.5){
    float f=dot((pose*vec3(xy,0.)).xy,sun);
    float glint=.98+.31*cos(11.*f)+.18*sin(21.*f)+.21*d;
    return metal*glint*data.x;
  }
  float lip=smoothstep(.76,1.,abs(data.y));
  return metal*(.62+.34*d+.26*ridge+.19*lip);
}
void main(){
  vec3 rgb;
  if(data.z<.5)rgb=plate();
  else rgb=edgeLight();
  rgb*=brightness;
  if(locked) rgb=vec3(.88*dot(clamp(rgb,0.,1.),vec3(.2126,.7152,.0722)));
  frag=vec4(rgb,coverage);
}`;
function mesh(points, m) {
  const vertices = [];
  const radius = 1 - m.border * 5e-3 - m.bevel * 2e-3;
  const inset = m.bevel * 3e-3;
  const lip = Math.min(1 - radius, 0.06 + inset);
  let distance = 0;
  const tri = (a, b, c) => vertices.push(...a, ...b, ...c);
  const quad = (a, b, c, d) => {
    tri(a, b, c);
    tri(a, c, d);
  };
  for (let i = 0; i < points.length; i++) {
    const a = points[i],
      b = points[(i + 1) % points.length];
    const dx = b[0] - a[0],
      dy = b[1] - a[1],
      ds = Math.hypot(dx, dy);
    if (!ds) continue;
    const normal = [dy / ds, -dx / ds];
    const wall = (p, z, u) => [...p, z, u, z, 2, ...normal];
    quad(
      wall(a, -0.89, distance),
      wall(b, -0.89, distance + ds),
      wall(b, 0.89, distance + ds),
      wall(a, 0.89, distance)
    );
    distance += ds;
    for (const sign of [1, -1]) {
      const cap = (p) => [p[0] * radius, p[1] * radius, sign, ...p, 0, 0, 0];
      tri(cap([0, 0]), cap(a), cap(b));
      const rim2 = (p, [r, h, f]) => [p[0] * r, p[1] * r, sign * h, f, 0, 1, ...normal];
      const strips = m.thinFrame
        ? [
            [1, 0.89, 0.72],
            [1 - inset, 1, 1.13],
            [radius, 1, 0.94],
          ]
        : [
            [1, 0.89, 0.5],
            [1 - Math.min(inset, lip * 0.44), 1, 1.43],
            [1 - lip * 0.57, 0.97, 0.63],
            [1 - lip * 0.67, 0.97, 0.32],
            [1 - lip * 0.78, 1, 1.35],
            [radius, 1, 0.8],
          ];
      for (let k = 1; k < strips.length; k++) {
        const prev = strips[k - 1],
          next = strips[k];
        quad(rim2(a, prev), rim2(b, prev), rim2(b, next), rim2(a, next));
      }
    }
  }
  return new Float32Array(vertices);
}
function program(gl, vs, fs) {
  const p = gl.createProgram();
  for (const [kind, source] of [
    [gl.VERTEX_SHADER, vs],
    [gl.FRAGMENT_SHADER, fs],
  ]) {
    const s = gl.createShader(kind);
    gl.shaderSource(s, source);
    gl.compileShader(s);
    if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw Error(gl.getShaderInfoLog(s));
    gl.attachShader(p, s);
    gl.deleteShader(s);
  }
  gl.linkProgram(p);
  if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw Error(gl.getProgramInfoLog(p));
  const uniforms = {};
  for (let i = 0; i < gl.getProgramParameter(p, gl.ACTIVE_UNIFORMS); i++) {
    const name = gl.getActiveUniform(p, i).name;
    uniforms[name] = gl.getUniformLocation(p, name);
  }
  return { p, uniforms };
}
function texture(gl, filter) {
  const tex = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, tex);
  gl.texStorage2D(gl.TEXTURE_2D, 1 + Math.log2(RESOLUTION), gl.RGBA8, RESOLUTION, RESOLUTION);
  for (const param of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T])
    gl.texParameteri(gl.TEXTURE_2D, param, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  if (filter) gl.texParameterf(gl.TEXTURE_2D, filter.parameter, filter.samples);
  return tex;
}
const GPU = class {
  constructor(gl) {
    this.gl = gl;
    this.bake = program(gl, bakeVertex, bakeFragment);
    this.main = program(gl, vertex, fragment);
    this.framebuffer = gl.createFramebuffer();
    this.buffer = gl.createBuffer();
    this.partBuffer = gl.createBuffer();
    this.partVAO = gl.createVertexArray();
    this.vao = gl.createVertexArray();
    for (const [vao, buffer] of [
      [this.vao, this.buffer],
      [this.partVAO, this.partBuffer],
    ]) {
      gl.bindVertexArray(vao);
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      for (const [slot, length, offset] of [
        [0, 3, 0],
        [1, 3, 12],
        [2, 2, 24],
      ]) {
        gl.enableVertexAttribArray(slot);
        gl.vertexAttribPointer(slot, length, gl.FLOAT, false, 32, offset);
      }
    }
    gl.bindVertexArray(null);
    const ext = gl.getExtension('EXT_texture_filter_anisotropic');
    const filter = ext && {
      parameter: ext.TEXTURE_MAX_ANISOTROPY_EXT,
      samples: Math.min(4, gl.getParameter(ext.MAX_TEXTURE_MAX_ANISOTROPY_EXT)),
    };
    this.atlas = { raw: texture(gl, filter), relief: texture(gl, filter) };
    this.faces = [0, 1].map(() => ({ raw: texture(gl, filter), relief: texture(gl, filter) }));
  }
  prepare(m, reverse, date, stamp) {
    const gl = this.gl,
      face = this.faces[Number(reverse)];
    const key = dieKey(m, reverse, RESOLUTION, date, stamp);
    if (face.key === key) return;
    const parts = reverse ? null : new Parts();
    const cv = paintDie(m, reverse, RESOLUTION, date, stamp, this.geometry.path, parts);
    this.bakeTexture(m, reverse, face, cv, false);
    if (parts) {
      const atlasKey = JSON.stringify([
        m.shape,
        m.previewDie ? m.id : null,
        !!m.thinFrame,
        m.rounding,
        m.pattern,
        weeklyFace(m),
        m.ornament,
        m.gems || 0,
        m.relief,
        m.decor,
        date,
        m.shape !== 'circle' && key,
      ]);
      if (this.atlas.key !== atlasKey) {
        this.bakeTexture(m, false, this.atlas, parts.canvas, true);
        this.atlas.key = atlasKey;
      }
      parts.canvas.width = parts.canvas.height = 1;
      this.parts = parts;
    }
    face.key = key;
  }
  bakeTexture(m, reverse, face, cv, sprites) {
    const gl = this.gl;
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, face.raw);
    gl.pixelStorei(gl.UNPACK_COLORSPACE_CONVERSION_WEBGL, gl.NONE);
    gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, gl.RGBA, gl.UNSIGNED_BYTE, cv);
    gl.generateMipmap(gl.TEXTURE_2D);
    cv.width = cv.height = 1;
    gl.bindFramebuffer(gl.FRAMEBUFFER, this.framebuffer);
    gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, face.relief, 0);
    if (gl.checkFramebufferStatus(gl.FRAMEBUFFER) !== gl.FRAMEBUFFER_COMPLETE) throw Error('无法创建浮雕纹理');
    gl.viewport(0, 0, RESOLUTION, RESOLUTION);
    gl.bindVertexArray(null);
    gl.disable(gl.DEPTH_TEST);
    const { p, uniforms: u } = this.bake;
    gl.useProgram(p);
    gl.uniform1i(u.die, 0);
    gl.uniform1i(u.sprites, sprites);
    gl.uniform1i(u.roundDie, !sprites && !m.thinFrame && m.shape === 'circle');
    gl.uniform1i(u.reverseFace, reverse);
    gl.uniform1i(u.incised, m.relief === 'incised');
    gl.uniform1f(u.bevel, m.bevel);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
    gl.bindFramebuffer(gl.FRAMEBUFFER, null);
    gl.bindTexture(gl.TEXTURE_2D, face.relief);
    gl.generateMipmap(gl.TEXTURE_2D);
  }
  draw(m, { size, yaw, pitch, date, stamp, animation, frontOnly, locked = false }) {
    const gl = this.gl;
    if (gl.canvas.width !== size) gl.canvas.width = gl.canvas.height = size;
    const shapeKey = [m.shape, m.rounding, m.border, m.bevel, !!m.thinFrame].join(':');
    if (shapeKey !== this.shapeKey) {
      this.geometry = outline(m);
      const data = mesh(this.geometry.points, m);
      gl.bindBuffer(gl.ARRAY_BUFFER, this.buffer);
      gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW);
      this.count = data.length / 8;
      this.shapeKey = shapeKey;
    }
    this.prepare(m, false, date, stamp);
    if (!frontOnly) this.prepare(m, true, date, stamp);
    gl.viewport(0, 0, size, size);
    gl.enable(gl.DEPTH_TEST);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
    const { p, uniforms: u } = this.main;
    gl.useProgram(p);
    const axes = basis(yaw, pitch);
    const face = this.faces[Number(axes.sign < 0)];
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, face.raw);
    gl.activeTexture(gl.TEXTURE1);
    gl.bindTexture(gl.TEXTURE_2D, face.relief);
    gl.uniform1i(u.die, 0);
    // Set both states on every draw. Never put a gray CSS filter on the shared canvas.
    gl.uniform1i(u.locked, locked);
    gl.uniform1i(u.simplified, !!m.previewDie);
    gl.uniform1i(u.weekly, axes.sign > 0 && weeklyFace(m));
    gl.uniform1i(u.thinFrame, !!m.thinFrame);
    gl.uniform3fv(u.rimMetal, color(metals.champagne[1]));
    gl.uniform1f(u.artScale, artworkScale(m));
    gl.uniform1i(u.relief, 1);
    gl.activeTexture(gl.TEXTURE2);
    gl.bindTexture(gl.TEXTURE_2D, this.atlas.raw);
    gl.uniform1i(u.atlas, 2);
    const radius = 1 - m.border * 5e-3 - m.bevel * 2e-3;
    gl.uniform1f(u.faceRadius, radius);
    gl.uniformMatrix3fv(u.pose, false, [...axes.u, ...axes.v, ...axes.normal]);
    gl.uniform1f(u.face, axes.sign);
    const [effect, subject, extent, time, amount] = effectUniforms(m, animation);
    gl.uniform1i(u.fx, effect);
    gl.uniform1i(u.subject, subject);
    gl.uniform1f(u.extent, extent);
    gl.uniform1f(u.clockSec, time);
    gl.uniform1f(u.amount, amount);
    gl.uniform1f(u.halfDepth, m.thickness / 46);
    const angle = (m.direction * Math.PI) / 180;
    gl.uniform2f(u.sun, Math.cos(angle), Math.sin(angle));
    const { metal, engraving, reflectionScale } = faceMetals(m, axes.sign < 0);
    gl.uniform1i(u.shaped, m.shape !== 'circle');
    gl.uniform3fv(
      u.metal,
      metal.map((v) => v / 255)
    );
    gl.uniform3fv(
      u.engraving,
      engraving.map((v) => v / 255)
    );
    gl.uniform3fv(u.enamel, color(m.enamel));
    const { accent, low, high } = glazeColors(m);
    gl.uniform3fv(u.accent, accent);
    gl.uniform3fv(u.accentLow, low);
    gl.uniform3fv(u.accentHigh, high);
    gl.uniform1f(u.depth, m.depth);
    for (const prop of ['gloss', 'roughness', 'brightness', 'opacity']) gl.uniform1f(u[prop], m[prop] / 100);
    gl.uniform1f(u.reflection, (m.reflection / 100) * reflectionScale * (m.finish === 'matte' ? 0.42 : 1));
    gl.uniform1i(u.finish, m.finish === 'brush' ? 1 : m.finish === 'antique' ? 2 : 0);
    gl.uniform1i(u.edge, m.edge === 'reed' ? 1 : m.edge === 'diamond' ? 2 : 0);
    gl.bindVertexArray(this.vao);
    gl.drawArrays(gl.TRIANGLES, 0, this.count);
    if (axes.sign > 0 && this.parts.parts.length) {
      const vertices = this.parts.vertices(animation, amount, radius, m.intensity / 100);
      gl.bindVertexArray(this.partVAO);
      gl.bindBuffer(gl.ARRAY_BUFFER, this.partBuffer);
      gl.bufferData(gl.ARRAY_BUFFER, vertices, gl.DYNAMIC_DRAW);
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, this.atlas.raw);
      gl.activeTexture(gl.TEXTURE1);
      gl.bindTexture(gl.TEXTURE_2D, this.atlas.relief);
      gl.depthMask(false);
      gl.enable(gl.BLEND);
      gl.blendFuncSeparate(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
      gl.drawArrays(gl.TRIANGLES, 0, vertices.length / 8);
      gl.disable(gl.BLEND);
      gl.depthMask(true);
    }
  }
};
const StudioRenderer = class {
  constructor(host, invalidate) {
    this.host = host;
    this.canvas = host.querySelector('#glPreview, .glPreview');
    this.backup = host.querySelector('#cpuPreview, .cpuPreview');
    this.cpu = new MedalRenderer();
    this.canvas.addEventListener('webglcontextlost', (e) => {
      e.preventDefault();
      this.gpu = null;
      invalidate();
    });
    this.canvas.addEventListener('webglcontextrestored', () => {
      this.init();
      invalidate();
    });
    this.init();
  }
  init() {
    try {
      const gl = this.canvas.getContext('webgl2', {
        alpha: true,
        antialias: true,
        depth: true,
        preserveDrawingBuffer: true,
      });
      if (gl) {
        this.gpu = new GPU(gl);
        this.cpu.clear();
      }
    } catch (error) {
      this.fail(error);
    }
  }
  fail(error) {
    console.warn('WebGL 不可用，切换到本机兼容渲染', error);
    this.gpu = null;
  }
  draw(m, options) {
    if (this.gpu) {
      try {
        this.gpu.draw(m, options);
      } catch (error) {
        this.fail(error);
      }
    }
    if (!this.gpu) this.cpu.draw(this.backup, m, options);
    const mode = this.gpu ? 'webgl2' : 'canvas2d';
    if (this.host.dataset.renderer !== mode) {
      this.canvas.hidden = !this.gpu;
      this.backup.hidden = !!this.gpu;
      this.host.dataset.renderer = mode;
    }
  }
};
export {
  MedalRenderer,
  StudioRenderer,
  calendar,
  criteria,
  edition,
  eggOf,
  evaluate,
  families,
  familyOf,
  graded,
  hourOf,
  levels,
  litGems,
  progress,
  readDays,
  shift,
  validDay,
};
// Replay the existing merged reading ledger. Do not persist another copy of the history.
// A year controls calendar editions only. Trees and non-festival secrets span all years.
const civilDay = (raw) => String(raw).replace(/^(\d{4})(\d{2})(\d{2})$/, '$1-$2-$3');
function readingLedger(stats) {
  const today = civilDay(stats?.today);
  if (!validDay(today)) throw Error('无法确定阅读日期');
  const current = calendar(today);
  const all = readDays({ daily: stats.daily || [] });
  const rows = all.filter(([date]) => date <= today);
  const years = new Set([current.year, Number(today.slice(0, 4))]);
  const periods = new Map();
  let sum = 0;
  const timeline = rows.map(([date, sec]) => {
    const day = calendar(date);
    years.add(day.year);
    years.add(Number(date.slice(0, 4)));
    for (const key of [day.weekKey, day.monthKey]) {
      if (!periods.has(key)) periods.set(key, []);
      periods.get(key).push([date, sec]);
    }
    sum += sec;
    return [date, sum];
  });
  const total = Math.max(
    sum,
    Number.isSafeInteger(stats.totalSec)
      ? stats.totalSec - all.slice(rows.length).reduce((n, [, sec]) => n + sec, 0)
      : 0
  );
  return { today, current, rows, years, periods, sum, timeline, total };
}
export function collection(stats, year) {
  const { today, current, rows, years, periods, sum, timeline, total } = readingLedger(stats);
  const groups = { week: [], month: [], hours: [], secret: [] };
  const selected = years.has(year) ? year : current.year;
  for (const design of edition(selected)) {
    const family = familyOf(design);
    const key = design.id.slice(family.length + 1);
    const step = hourOf(design);
    let date = '',
      won = false,
      state;
    if (step || (family === 'secret' && design.minutes)) {
      const required = design.minutes * 60;
      won = total >= required;
      // v1 and some imports contain only an aggregate. Never invent an award date.
      if (won && total === sum) date = timeline.find(([, sec]) => sec >= required)?.[0] || '';
      const minutes = Math.floor(total / 60);
      state = { minutes, gems: step?.slots ? litGems(step, minutes) : 0 };
    } else {
      const events = design.period === 'life' ? rows : periods.get(key) || [];
      state = evaluate(design, events, today).current;
      date = state.earned;
      won = !!date;
    }
    const medal = { ...graded(design, state.level), gems: state.gems || 0, nickname: '' };
    groups[family].push({
      medal,
      state,
      date,
      won,
      family,
      step,
      active:
        key === current.weekKey || key === current.monthKey || (family === 'secret' && medal.issue === today),
    });
  }
  const hours = groups.hours;
  const last = hours.filter((h) => h.won).length;
  hours[Math.max(0, last - 1)].active = true;
  return { groups, total, today, current, year: selected, years: [...years].sort((a, b) => b - a) };
}

// One shared 3D surface per open gallery. Keep the texture resolution fixed while
// moving, and use the same continuous angles and damping as the bookcase.
function turntable(surface) {
  const deg = Math.PI / 180,
    tilt = (x) => Math.min(55 * deg, Math.max(-55 * deg, x));
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let yaw, pitch, tx, ty, sign, drag, lastTime, model, start, stamp, date;
  let renderer,
    locked = false,
    frame = 0,
    vx = 0,
    vy = 0,
    disposed = false;
  const facingBack = () => Math.cos(yaw) < 0;
  function queue() {
    if (!frame && model && !document.hidden && !disposed) {
      lastTime = performance.now() - 16;
      // Give openModal a paint before compiling shaders. Keep all pending
      // work under the same cancellable frame handle as normal animation.
      frame = renderer ? requestAnimationFrame(tick) : requestAnimationFrame(() => {
        frame = requestAnimationFrame(tick);
      });
    }
  }
  function tick(now) {
    frame = 0;
    if (!model || disposed || document.hidden) return;
    if (!renderer) {
      renderer = new StudioRenderer(surface, queue);
      queue();
      return;
    }
    // Cap idle relief playback at about 30 fps. Dragging and flipping
    // still use the display cadence, without lowering the texture resolution.
    if (start != null && !vx && !vy && yaw === tx && pitch === ty && now - lastTime < 32) {
      frame = requestAnimationFrame(tick);
      return;
    }
    const dt = Math.min(0.05, Math.max(0.001, (now - lastTime) / 1000));
    lastTime = now;
    if (vx || vy) {
      const decay = Math.exp(-4.2 * dt),
        travel = (1 - decay) / 4.2;
      tx += vx * travel;
      ty = tilt(ty + vy * travel);
      vx *= decay;
      vy *= decay;
      if (Math.hypot(vx, vy) < 4 * deg) vx = vy = 0;
    }
    const follow = reduced.matches ? 1 : 1 - Math.exp(-9.5 * dt);
    yaw += (tx - yaw) * follow;
    pitch += (ty - pitch) * follow;
    const moving = vx || vy || Math.abs(tx - yaw) > 0.08 * deg || Math.abs(ty - pitch) > 0.08 * deg;
    if (!moving) {
      yaw = tx;
      pitch = ty;
    }
    // At both ends of the cycle the relief returns to its resting pose.
    // A still reverse, a hidden page and the CPU fallback need no render loop.
    let animation = null;
    if (!locked && renderer.gpu && !reduced.matches && !facingBack()) {
      start ??= now;
      const t = ((now - start) / 1000) % model.duration;
      const f = Math.max(0, Math.min(1, t / 0.25, (model.duration - t) / 0.42));
      animation = {
        time: (t * model.speed) / 100,
        span: (model.duration * model.speed) / 100,
        amount: f * f * (3 - 2 * f),
      };
    } else start = null;
    const size = Math.max(840, Math.min(1600, Math.round(surface.clientWidth * Math.max(2, devicePixelRatio))));
    // Prepare the reverse on the first turn, not on every direct banner open.
    const frontOnly = locked || (!moving && !facingBack());
    renderer.draw(model, { date, stamp, size, yaw, pitch, moving, animation, frontOnly, locked });
    const face = facingBack() ? '背面' : '正面';
    if (surface.dataset.face !== face) {
      surface.dataset.face = face;
      if (!locked) surface.setAttribute('aria-label', face + '，轻点翻面，拖动旋转');
    }
    if (moving || animation) frame = requestAnimationFrame(tick);
  }
  function turn() {
    drag = null;
    vx = vy = 0;
    const center = Math.round(yaw / Math.PI) * Math.PI;
    if (Math.abs(yaw - center) > 3 * deg) sign = Math.sign(yaw - center);
    tx = center + Math.PI * sign;
    ty = 0;
    queue();
  }
  surface.onpointerdown = (e) => {
    if (!model || locked || !e.isPrimary || e.button !== 0) return;
    vx = vy = 0;
    tx = yaw;
    ty = pitch;
    const sample = { x: e.clientX, y: e.clientY, t: e.timeStamp };
    drag = { id: e.pointerId, down: sample, last: sample, moved: false, samples: [sample] };
    surface.setPointerCapture(e.pointerId);
  };
  surface.onpointermove = (e) => {
    if (drag?.id !== e.pointerId) return;
    const { down, last, samples } = drag;
    const point = { x: e.clientX, y: e.clientY, t: e.timeStamp };
    if (!drag.moved && Math.hypot(point.x - down.x, point.y - down.y) < 8) return;
    drag.moved = true;
    const dx = point.x - last.x,
      dy = point.y - last.y;
    if (Math.abs(dx) >= 2 && dx * (tx - yaw) < 0) {
      tx = yaw;
      samples.splice(0, samples.length - 1);
    }
    if (Math.abs(dy) >= 2 && dy * (ty - pitch) > 0) {
      ty = pitch;
      samples.splice(0, samples.length - 1);
    }
    if (Math.abs(dx) >= 1) sign = Math.sign(dx);
    tx += dx * 0.48 * deg;
    ty = tilt(ty - dy * 0.48 * deg);
    drag.last = point;
    samples.push(point);
    while (samples.length > 2 && samples[0].t < point.t - 80) samples.shift();
    queue();
  };
  surface.onpointerup =
    surface.onpointercancel =
    surface.onlostpointercapture =
      (e) => {
        if (drag?.id !== e.pointerId) return;
        const { samples, last, moved } = drag;
        drag = null;
        if (e.type !== 'pointerup') return;
        if (!moved) {
          turn();
          return;
        }
        if (!reduced.matches && e.timeStamp - last.t < 80) {
          const first = samples[0],
            dt = Math.max(0.016, (last.t - first.t) / 1000);
          const fling = (d) => deg * Math.max(-220, Math.min(220, (d / dt) * 0.2));
          vx = fling(last.x - first.x);
          vy = fling(first.y - last.y);
          if (Math.hypot(vx, vy) <= 18 * deg) vx = vy = 0;
        }
        queue();
      };
  surface.onkeydown = (e) => {
    if (model && !locked && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault();
      turn();
    }
  };
  const pause = () => {
    start = null;
    drag = null;
    vx = vy = 0;
    cancelAnimationFrame(frame);
    frame = 0;
    queue();
  };
  document.addEventListener('visibilitychange', pause);
  reduced.addEventListener?.('change', pause);
  const resize = new ResizeObserver(queue);
  resize.observe(surface);
  return {
    show(item, name, through, back = false) {
      locked = !item.won;
      surface.tabIndex = locked ? -1 : 0;
      surface.setAttribute('role', locked ? 'img' : 'button');
      surface.setAttribute('aria-label', locked ? '尚未获得' : '轻点翻面，拖动旋转');
      delete surface.dataset.face;
      model = { ...item.medal, nickname: name };
      date = model.issue || item.date || through;
      stamp = item.date || (item.won ? '已获得' : '待达成');
      yaw = tx = locked ? 0 : back ? Math.PI : -0.2;
      pitch = ty = locked || back ? 0 : 0.07;
      sign = -1;
      drag = null;
      vx = vy = 0;
      start = null;
      queue();
    },
    stop() {
      model = null;
      pause();
    },
    dispose() {
      disposed = true;
      pause();
      resize.disconnect();
      document.removeEventListener('visibilitychange', pause);
      reduced.removeEventListener?.('change', pause);
      renderer?.cpu.clear();
      renderer?.gpu?.gl.getExtension('WEBGL_lose_context')?.loseContext();
      renderer = null;
    },
  };
}

const medalIcon = (path) =>
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="' +
  path +
  '"/></svg>';
const arrowIcon = medalIcon('M15 5l-7 7 7 7');
const lockIcon = medalIcon('M6 10h12v10H6z M8 10V7a4 4 0 0 1 8 0v3 M12 14v2');
function medalPeriod(item) {
  const m = item.medal;
  switch (item.family) {
    case 'week':
      return '第 ' + Number(m.number) + ' 周';
    case 'month':
      return Number(m.number) + ' 月';
    case 'hours':
      return m.number + ' 小时';
    default:
      return eggOf(m).group + '彩蛋';
  }
}
function medalTitle(item) {
  if (item.won) return item.medal.name;
  return item.family === 'secret' ? '隐藏彩蛋' : medalPeriod(item);
}
function medalStatus(item) {
  if (item.won) return item.family === 'month' ? levels[item.state.level - 1].name : '已获得';
  return item.active ? '进行中' : '未获得';
}
function medalProgress(item, total) {
  const { family, medal: m, state: s, step, won } = item;
  if (family === 'week') {
    const p = progress(m, s);
    return {
      heading: '完成 ' + p.passed + ' / 5 项 · 达成 3 项获章',
      fraction: p.passed / 5,
      rows: p.goals.map((key) => {
        const unit = ['days', 'streak'].includes(key) ? ' 天' : ' 分钟';
        const label = {
          minutes: '本周阅读',
          days: '阅读天数',
          peak: '单日最长',
          weekend: '周末阅读',
          streak: '连续阅读',
        }[key];
        return [label, s[key] + ' / ' + m[key] + unit, s[key] >= m[key]];
      }),
    };
  }
  if (family === 'month') {
    const l = levels[Math.min(s.level, levels.length - 1)];
    return {
      heading: s.level === 4 ? '已达四星典藏' : '下一星 · 满足任一项',
      fraction: Math.min(1, Math.max(s.days / l.days, s.minutes / l.minutes)),
      rows: [
        ['阅读天数', s.days + ' / ' + l.days + ' 天', s.days >= l.days],
        ['阅读时长', s.minutes + ' / ' + l.minutes + ' 分钟', s.minutes >= l.minutes],
      ],
    };
  }
  if (family === 'hours') {
    const target = won ? hourSteps.find((h) => h * 3600 > total) : step.hours;
    const heading = (won ? '已达成 ' : '目标 ') + step.hours + ' 小时';
    const rows = [
      ['累计阅读', Math.floor(total / 3600) + ' 小时 ' + Math.floor((total / 60) % 60) + ' 分钟', false],
    ];
    if (won && step.slots)
      rows.push(['每 100 小时点亮一颗宝石', s.gems + ' / ' + step.slots, s.gems === step.slots]);
    if (!target) return { heading, fraction: null, rows };
    const minutes = Math.ceil((target * 3600 - total) / 60);
    const remaining = [
      minutes >= 60 && Math.floor(minutes / 60) + ' 小时',
      minutes % 60 && (minutes % 60) + ' 分钟',
    ].filter(Boolean).join(' ');
    const gap = '还差 ' + remaining;
    rows.push([won ? '下一枚 · ' + target + ' 小时' : '距离达成', gap, false, 'target']);
    return { heading, summary: '距 ' + target + ' 小时' + gap, fraction: total / (target * 3600), rows };
  }
  return { heading: m.description, fraction: null, rows: [] };
}
function medalGridTitle(item) {
  if (item.family === 'week')
    return (
      item.medal.issue.slice(5).replace('-', '.') +
      ' – ' +
      shift(item.medal.issue, 6).slice(5).replace('-', '.')
    );
  if (item.family === 'month') return item.medal.issue.slice(0, 4) + ' 年' + (item.won ? ' ' + medalPeriod(item) : '');
  if (item.step) return item.step.name + (item.won ? ' · ' + medalPeriod(item) : '');
  return item.medal.issue || medalPeriod(item);
}
function medalSection(item) {
  if (item.step) return item.step.name;
  if (item.family === 'week') return Number(shift(item.medal.issue, 3).slice(5, 7)) + ' 月';
  if (item.family === 'secret') return eggOf(item.medal).group;
  return '';
}
function medalTemplate() {
  return `<section class="modal-card md-card" role="dialog" aria-modal="true" aria-labelledby="mdTitle">
 <header class="md-head">
   <button type="button" data-action="back" aria-label="返回勋章馆" hidden>${arrowIcon}</button>
   <strong id="mdTitle">阅读勋章</strong>
   <div class="md-year" id="mdYear" hidden>
     <button type="button" id="mdYearButton" aria-haspopup="listbox" aria-controls="mdYears" aria-expanded="false">
       <span id="mdYearLabel"></span>${medalIcon('m6 9 6 6 6-6')}
     </button>
     <div id="mdYears" role="listbox" aria-label="勋章年份" hidden></div>
   </div>
   <button type="button" data-action="name" aria-label="设置背面署名" title="设置背面署名">${medalIcon('M4 16l12-12q2-2 4 0t0 4L8 20l-5 1zM14 6l4 4')}</button>
   <div class="md-more">
     <button type="button" data-action="more" aria-label="更多选项" aria-expanded="false" aria-controls="mdBannerToggle">
       <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19" cy="12" r="1.8"/></svg>
     </button>
     <button type="button" id="mdBannerToggle" data-action="banner" hidden></button>
   </div>
   <button type="button" data-action="close" aria-label="关闭勋章馆">${medalIcon('M6 6l12 12M18 6L6 18')}</button>
 </header>
 <form id="mdSignature" hidden>
   <label for="mdName">背面署名</label>
   <input id="mdName" maxlength="12" autocomplete="off" placeholder="留空不署名">
   <button type="submit">保存</button>
 </form>
 <div class="md-pages">
 <div id="mdLibrary">
   <div class="md-tabs">${Object.entries(families)
     .map(([key, [label]]) => `<button data-family="${key}">${label}</button>`)
     .join('')}</div>
   <div class="md-scroll" id="mdShelf">
     <div id="mdFeature"></div>
     <div class="md-tools"><strong id="mdCount"></strong><label><input type="checkbox" id="mdOnly">只看已获得</label></div>
     <div id="mdGrid"></div>
   </div>
 </div>
 <div id="mdDetail" class="md-scroll" hidden>
   <div id="mdStage">
     <button data-action="prev" aria-label="上一枚">${arrowIcon}</button>
     <div id="mdSurface" tabindex="0" role="button" aria-label="轻点翻面，拖动旋转">
       <canvas class="glPreview"></canvas><canvas class="cpuPreview" hidden></canvas>
     </div>
     <button data-action="next" aria-label="下一枚">${arrowIcon}</button>
     <button type="button" data-action="fullscreen" aria-label="全屏 3D 鉴赏" title="全屏 3D 鉴赏">${medalIcon('M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5')}</button>
   </div>
   <div id="mdInfo">
     <h2 id="mdMedalName" aria-live="polite"></h2>
     <small id="mdStatus"></small>
     <p id="mdMessage"></p>
     <section class="md-goals">
       <strong id="mdGoal"></strong>
       <div class="md-progress" id="mdProgress"><i></i></div>
       <div id="mdConditions"></div>
     </section>
   </div>
 </div></div></section>`;
}
let closingMedals;
let spotlightOpen = false;
let spotlightIgnorePop = false;
const spotlightClamp = (v, lo = 0, hi = 1) => Math.min(hi, Math.max(lo, v));
const spotlightLerp = (a, b, t) => a + (b - a) * t;
const spotlightEaseOutCubic = (t) => 1 - Math.pow(1 - spotlightClamp(t), 3);
const spotlightEaseInOutCubic = (t) =>
  t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
const spotlightEaseOutBack = (t) => {
  const c1 = 1.70158,
    c3 = c1 + 1;
  return 1 + c3 * Math.pow(spotlightClamp(t) - 1, 3) + c1 * Math.pow(spotlightClamp(t) - 1, 2);
};

function persistMedalNickname(nick) {
  if (S.status && typeof S.status === 'object') {
    const cur = (S.status.medals && typeof S.status.medals === 'object') ? S.status.medals : {};
    S.status.medals = { ...cur, v: 1, nickname: nick };
  }
  if (!S.authenticated || !S.online || document.documentElement.classList.contains('is-offline')) return;
  fetch('/api/medals/state', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ nickname: nick }),
    keepalive: true,
  }).catch(() => {});
}

function readMedalNickname() {
  if (typeof S.status?.medals?.nickname === 'string') {
    return S.status.medals.nickname.trim().slice(0, 12);
  }
  const scopeId = S.status?.deviceId || (typeof _pageDeviceId === 'string' && _pageDeviceId) || location.host;
  try {
    return localStorage.getItem('box.medals.name.v1:' + scopeId)?.trim().slice(0, 12) || '';
  } catch {
    return '';
  }
}

function spotlightTheme(item) {
  const enamel = item.medal?.enamel || '#1b6558';
  const presets = {
    week: {
      glow: '#1f5e93',
      accent: '#9fdcff',
      ribbons: ['#f7d991', '#fff2cc', '#7ed0ff', '#3a86c8', '#5fa9e6', '#d9efff', enamel],
    },
    month: {
      glow: '#6949a0',
      accent: '#e2c5ff',
      ribbons: ['#f7d88f', '#fff3cf', '#d5b0ff', '#8f6bc8', '#b593eb', '#e9dcfb', enamel],
    },
    hours: {
      glow: '#166e53',
      accent: '#a9e6b8',
      ribbons: ['#f7d991', '#fff2cb', '#82d6a6', '#2b9468', '#52b88b', '#c9f3da', enamel],
    },
    secret: {
      glow: '#7a4526',
      accent: '#f8d27d',
      ribbons: ['#f8d88e', '#ffecc0', '#d9a441', '#e07a5f', '#2ab194', '#fff5dc', enamel],
    },
  };
  return presets[item.family] || presets.week;
}

function spotlightCopy(item, mode, nickname) {
  const period = medalPeriod(item);
  const isStarUp = item.family === 'month' && item.prevLevel > 0 && item.state?.level > item.prevLevel;
  const starLevel = item.family === 'month' ? item.state?.level || 0 : 0;
  const rating = starLevel ? '★'.repeat(starLevel) + '☆'.repeat(4 - starLevel) + '  ' + levels[starLevel - 1].name : '';
  const dateText = item.date ? item.date.replaceAll('-', '.') : '';
  let eyebrow = item.medal.series;
  let mysteryTitle = period + '纪念章';
  let mysteryMeta = nickname ? '已镌刻专属日期与署名' : '已镌刻专属日期';
  if (mode === 'claim') {
    if (item.family === 'secret') {
      eyebrow = '✦ 发现隐藏彩蛋';
      mysteryTitle = '一封隐藏来信';
      mysteryMeta = (dateText ? dateText + ' · ' : '') + (nickname ? '已镌刻日期与署名' : '特别解锁');
    } else if (isStarUp) {
      eyebrow = '月章升星 · ' + levels[starLevel - 1].name;
      mysteryTitle = period + '升星';
      mysteryMeta = levels[item.prevLevel - 1].name + ' → ' + levels[starLevel - 1].name;
    } else if (item.family === 'month') {
      eyebrow = period + ' · 月纪念章';
      mysteryTitle = period + '纪念章';
      mysteryMeta = '达成 ' + levels[Math.max(0, starLevel - 1)].name + ' · 轻点揭晓';
    } else if (item.family === 'hours') {
      eyebrow = '累计里程碑 · ' + period;
      mysteryTitle = '累计阅读里程碑';
      mysteryMeta = '总时长突破 ' + period;
    } else {
      eyebrow = period + ' · 周纪念章';
      mysteryTitle = period + '纪念章';
      mysteryMeta = (dateText ? dateText + ' · ' : '') + '达成周阅读目标';
    }
  } else if (isStarUp || starLevel) {
    eyebrow = item.medal.series + ' · ' + levels[starLevel - 1].name;
  }
  const meta =
    item.family === 'secret'
      ? '隐藏成就' + (dateText ? ' · ' + dateText + ' 发现' : '')
      : item.family === 'month' && isStarUp
        ? medalGridTitle(item) + ' · 升星达成'
        : medalGridTitle(item) + (dateText ? ' · ' + dateText + ' 获得' : '');
  return { eyebrow, mysteryTitle, mysteryMeta, title: item.medal.name, rating, meta, message: item.medal.message };
}

class RibbonShower {
  constructor(canvas) {
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d');
    this.particles = [];
    this.active = false;
    this.elapsed = 0;
    this.duration = 4.2;
    this.w = 390;
    this.h = 844;
    this.dpr = 1;
  }
  resize() {
    const rect = this.canvas.parentElement?.getBoundingClientRect();
    this.w = Math.max(1, rect?.width || innerWidth);
    this.h = Math.max(1, rect?.height || innerHeight);
    this.dpr = Math.min(2, devicePixelRatio || 1);
    this.canvas.width = Math.round(this.w * this.dpr);
    this.canvas.height = Math.round(this.h * this.dpr);
  }
  spawn(colors) {
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) {
      this.clear();
      return;
    }
    this.resize();
    this.particles = [];
    this.elapsed = 0;
    this.active = true;
    const addWave = (count, delayBase, speedScale) => {
      for (let i = 0; i < count; i++) {
        const roll = Math.random();
        const kind = roll < 0.6 ? 'ribbon' : roll < 0.85 ? 'foil' : 'spark';
        const color = colors[Math.floor(Math.random() * colors.length)];
        const u = Math.random() * 0.88 + 0.06 + (Math.random() - 0.5) * 0.12;
        this.particles.push({
          kind,
          color,
          x: spotlightClamp(u, 0.02, 0.98) * this.w,
          y: -18 - Math.random() * 90,
          vx: (Math.random() - 0.5) * 165 * speedScale + (u - 0.5) * 75,
          vy: (165 + Math.random() * 210) * speedScale,
          delay: delayBase + Math.random() * 0.34,
          w: kind === 'ribbon' ? 4.5 + Math.random() * 4.5 : kind === 'foil' ? 6 + Math.random() * 5 : 2.5 + Math.random() * 2.5,
          h: kind === 'ribbon' ? 18 + Math.random() * 16 : kind === 'foil' ? 6 + Math.random() * 5 : 2.5 + Math.random() * 2.5,
          rot: Math.random() * Math.PI * 2,
          vrot: (Math.random() - 0.5) * 7.5,
          tilt: Math.random() * Math.PI * 2,
          vtilt: 3.2 + Math.random() * 5.2,
          swayAmp: 18 + Math.random() * 28,
          swayFreq: 2.2 + Math.random() * 2.6,
          phase: Math.random() * Math.PI * 2,
          drag: kind === 'ribbon' ? 0.985 : kind === 'foil' ? 0.982 : 0.99,
          gravity: kind === 'ribbon' ? 210 + Math.random() * 65 : kind === 'foil' ? 190 + Math.random() * 60 : 120 + Math.random() * 50,
          life: 2.6 + Math.random() * 1.4,
        });
      }
    };
    addWave(68, 0, 1.0);
    addWave(40, 0.28, 0.88);
  }
  clear() {
    this.active = false;
    this.particles = [];
    this.elapsed = 0;
    const ctx = this.ctx;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
  }
  step(dt) {
    if (!this.active) return false;
    this.elapsed += dt;
    const ctx = this.ctx;
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    ctx.clearRect(0, 0, this.w, this.h);
    let alive = 0;
    for (const p of this.particles) {
      const age = this.elapsed - p.delay;
      if (age < 0) {
        alive++;
        continue;
      }
      if (age > p.life || p.y > this.h + 50) continue;
      alive++;
      const damp = Math.pow(p.drag, dt * 60);
      p.vx *= damp;
      p.vy = (p.vy + p.gravity * dt) * damp;
      if (p.vy > 280 && p.kind === 'ribbon') p.vy = spotlightLerp(p.vy, 280, dt * 3);
      p.x += (p.vx + Math.sin(age * p.swayFreq + p.phase) * p.swayAmp) * dt;
      p.y += p.vy * dt;
      p.rot += p.vrot * dt;
      p.tilt += p.vtilt * dt;
      const fade = age < 0.14 ? age / 0.14 : age > p.life - 0.85 ? spotlightClamp((p.life - age) / 0.85) : 1;
      const flip = Math.cos(p.tilt);
      ctx.save();
      ctx.translate(p.x, p.y);
      ctx.rotate(p.rot);
      ctx.globalAlpha =
        fade * (p.kind === 'spark' ? 0.55 + 0.45 * Math.abs(Math.sin(age * 9 + p.phase)) : 0.94);
      if (p.kind === 'ribbon') {
        ctx.scale(Math.max(0.18, Math.abs(flip)), 1);
        ctx.fillStyle = p.color;
        const hw = p.w * 0.5,
          hh = p.h * 0.5;
        const bend = Math.sin(age * 5.2 + p.phase) * 3.4;
        ctx.beginPath();
        ctx.moveTo(-hw, -hh);
        ctx.quadraticCurveTo(hw + bend, 0, -hw, hh);
        ctx.lineTo(hw, hh);
        ctx.quadraticCurveTo(hw * 2.2 + bend, 0, hw, -hh);
        ctx.closePath();
        ctx.fill();
        if (0.72 + 0.28 * Math.abs(flip) > 0.88) {
          ctx.fillStyle = 'rgba(255,252,240,0.52)';
          ctx.fillRect(-hw * 0.35, -hh, p.w * 0.3, p.h);
        }
      } else if (p.kind === 'foil') {
        ctx.scale(Math.max(0.22, Math.abs(flip)), 1);
        ctx.fillStyle = p.color;
        const s = p.w * 0.55;
        ctx.beginPath();
        ctx.moveTo(0, -s * 1.25);
        ctx.lineTo(s, 0);
        ctx.lineTo(0, s * 1.25);
        ctx.lineTo(-s, 0);
        ctx.closePath();
        ctx.fill();
      } else {
        const r = p.w * (0.7 + 0.45 * Math.abs(Math.sin(age * 8 + p.phase)));
        ctx.fillStyle = '#fff6dc';
        ctx.beginPath();
        ctx.moveTo(0, -r * 1.5);
        ctx.lineTo(r * 0.4, -r * 0.4);
        ctx.lineTo(r * 1.5, 0);
        ctx.lineTo(r * 0.4, r * 0.4);
        ctx.lineTo(0, r * 1.5);
        ctx.lineTo(-r * 0.4, r * 0.4);
        ctx.lineTo(-r * 1.5, 0);
        ctx.lineTo(-r * 0.4, -r * 0.4);
        ctx.closePath();
        ctx.fill();
      }
      ctx.restore();
    }
    if (alive === 0 || this.elapsed > this.duration) {
      this.clear();
      return false;
    }
    return true;
  }
}

function spotlightTemplate() {
  return `<div class="mc-backdrop" aria-hidden="true"></div>
<div class="mc-aura" aria-hidden="true"></div>
<div class="mc-ring" aria-hidden="true"></div>
<canvas id="mcRibbonCanvas" class="mc-ribbon-canvas" aria-hidden="true"></canvas>
<button type="button" class="mc-close" data-mc="close" aria-label="关闭">${medalIcon('M6 6l12 12M18 6L6 18')}</button>
<div class="mc-top">
  <div id="mcEyebrow" class="mc-eyebrow"></div>
  <div id="mcDots" class="mc-dots" hidden></div>
</div>
<div class="mc-stage">
  <div id="mcSurface" class="mc-surface" tabindex="0" role="button" aria-label="轻点勋章翻面揭晓">
    <canvas class="glPreview"></canvas><canvas class="cpuPreview" hidden></canvas>
  </div>
  <div id="mcShadow" class="mc-shadow" aria-hidden="true"></div>
  <div id="mcCopy" class="mc-copy">
    <h2 id="mcName" class="mc-name" aria-live="polite"></h2>
    <div id="mcRating" class="mc-rating"></div>
    <div id="mcMeta" class="mc-meta"></div>
    <p id="mcMessage" class="mc-message"></p>
    <div id="mcHint" class="mc-hint"></div>
  </div>
</div>
<div class="mc-actions">
  <button type="button" id="mcPrimaryBtn" class="mc-btn"></button>
  <button type="button" id="mcSubBtn" class="mc-sub-btn" hidden></button>
</div>`;
}

function resolvePendingItems(stats, pendingAwards) {
  if (!stats?.ok || !validDay(civilDay(stats.today)) || !Array.isArray(pendingAwards)) return [];
  const fallbackYear = Number(civilDay(stats.today).slice(0, 4));
  const cache = new Map();
  const getCol = (y) => {
    const key = Number(y) || fallbackYear;
    if (!cache.has(key)) cache.set(key, collection(stats, key));
    return cache.get(key);
  };
  const resolved = [];
  for (const raw of pendingAwards) {
    if (!raw?.id || !raw?.family) continue;
    const col = getCol(raw.year);
    const list = col.groups[raw.family] || [];
    const hit = list.find((x) => x.medal.id === raw.id);
    if (!hit || !hit.won) continue;
    resolved.push({
      ...hit,
      claimMeta: raw,
      prevLevel: Number(raw.prevLevel || 0),
    });
  }
  return resolved;
}

function openSpotlightStage({ mode, items, launcher, returnFocus, onClaim, onOpenGallery, onClose }) {
  if (!items?.length || document.getElementById('medalClaimOverlay')) return;
  const isClaim = mode === 'claim';
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const deg = Math.PI / 180;
  const hadModalOpen = document.documentElement.classList.contains('is-modal-open');
  spotlightOpen = true;
  document.documentElement.classList.add('is-modal-open');

  const host = document.createElement('div');
  host.id = 'medalClaimOverlay';
  host.className = 'mc-overlay';
  host.dataset.mode = mode;
  host.setAttribute('role', 'dialog');
  host.setAttribute('aria-modal', 'true');
  host.setAttribute('aria-labelledby', 'mcName');
  host.innerHTML = spotlightTemplate();
  document.body.append(host);

  const $ = (id) => host.querySelector('#mc' + id);
  const auraEl = host.querySelector('.mc-aura');
  const ringEl = host.querySelector('.mc-ring');
  const surfaceEl = $('Surface');
  const shadowEl = $('Shadow');
  const copyEl = $('Copy');
  const primaryBtn = $('PrimaryBtn');
  const subBtn = $('SubBtn');
  const closeBtn = host.querySelector('[data-mc="close"]');
  const shower = new RibbonShower($('RibbonCanvas'));
  const nickname = readMedalNickname();
  const today = civilDay(S.readingStats?.today || '20260101');

  let qIndex = 0;
  let revealed = !isClaim;
  let phase = 'opening';
  let openProgress = reduced.matches ? 1 : 0;
  let phaseT = 0;
  let flipActive = false;
  let flipT = 0;
  let flipTriggeredBurst = false;
  let burstAge = -1;
  let medalAnimStart = 0;
  let yaw = isClaim ? Math.PI - 0.22 : -0.18;
  let pitch = isClaim ? 0.08 : 0.06;
  let tx = yaw,
    ty = pitch;
  let vx = 0,
    vy = 0,
    sign = isClaim ? -1 : -1;
  let drag = null;
  let rafId = 0;
  let lastNow = 0;
  let virtualNow = 0;
  let closed = false;
  let renderer = null;
  let flyTarget = { dx: 0, dy: 80 };
  let claimedIds = new Set();
  let lastClaimedItem = null;
  let popped = false;
  let openGalleryAfter = null;

  const currentItem = () => items[qIndex] || items[0];

  function pushHistory() {
    try {
      window.history.pushState({ medalSpotlight: true }, '');
    } catch {}
  }

  function measureFlyTarget() {
    const targetEl = launcher?.entry?.isConnected ? launcher.entry : document.getElementById('medalBanner');
    if (!targetEl) {
      flyTarget = { dx: 0, dy: 120 };
      return;
    }
    const prev = surfaceEl.style.transform;
    surfaceEl.style.transform = 'none';
    const tr = targetEl.getBoundingClientRect();
    const sr = surfaceEl.getBoundingClientRect();
    surfaceEl.style.transform = prev;
    if (!tr.width && !tr.height) {
      flyTarget = { dx: 0, dy: 120 };
      return;
    }
    flyTarget = {
      dx: tr.left + Math.min(40, tr.width * 0.5) - (sr.left + sr.width * 0.5),
      dy: tr.top + tr.height * 0.5 - (sr.top + sr.height * 0.5),
    };
  }

  function syncCopy(showRevealed) {
    const item = currentItem();
    const theme = spotlightTheme(item);
    const info = spotlightCopy(item, mode, nickname);
    host.style.setProperty('--mc-glow', theme.glow);
    host.style.setProperty('--mc-accent', theme.accent);
    host.dataset.medalFamily = item.family;
    $('Eyebrow').textContent = items.length > 1 ? info.eyebrow + ' · ' + (qIndex + 1) + ' / ' + items.length : info.eyebrow;
    const dots = $('Dots');
    dots.hidden = items.length < 2;
    dots.innerHTML = items.length > 1 ? items.map((_, i) => `<i class="${i === qIndex ? 'is-active' : ''}"></i>`).join('') : '';

    if (!showRevealed) {
      $('Name').textContent = info.mysteryTitle;
      $('Rating').textContent = '';
      $('Meta').textContent = info.mysteryMeta;
      $('Message').textContent = '';
      $('Hint').textContent = '轻点勋章 · 翻面揭晓';
      primaryBtn.textContent = '翻面揭晓';
      primaryBtn.classList.add('is-unrevealed');
      subBtn.hidden = true;
      surfaceEl.setAttribute('aria-label', '轻点勋章翻面揭晓');
    } else {
      $('Name').textContent = info.title;
      $('Rating').textContent = info.rating;
      $('Meta').textContent = info.meta;
      $('Message').textContent = info.message;
      $('Hint').textContent = '可拖动旋转把玩 · 轻点翻看背面';
      if (isClaim) {
        const hasNext = qIndex < items.length - 1;
        primaryBtn.textContent = hasNext ? '收下 · 下一枚' : '收入勋章馆';
        primaryBtn.classList.remove('is-unrevealed');
        subBtn.hidden = false;
        subBtn.textContent = hasNext ? '全部收下' : '去勋章馆';
      } else {
        primaryBtn.textContent = '退出全屏';
        primaryBtn.classList.add('is-unrevealed');
        subBtn.hidden = true;
      }
      surfaceEl.setAttribute('aria-label', '拖动旋转，轻点翻面');
    }
  }

  function ensureRenderer() {
    if (!renderer) {
      renderer = new StudioRenderer(surfaceEl, () => requestTick());
    }
    return renderer;
  }

  function drawMedal(nowSec) {
    const item = currentItem();
    const r = ensureRenderer();
    const model = { ...item.medal, nickname };
    const facingBack = Math.cos(yaw) < 0;
    let drawYaw = yaw,
      drawPitch = pitch,
      hoverY = 0,
      scale = 1,
      opacity = 1;

    if (phase === 'opening') {
      const p = reduced.matches ? 1 : spotlightEaseOutBack(openProgress);
      scale = spotlightLerp(0.58, 1, p);
      hoverY = spotlightLerp(24, 0, spotlightEaseOutCubic(openProgress));
      if (!reduced.matches) drawYaw += spotlightLerp(-0.32, 0, spotlightEaseOutCubic(openProgress));
      opacity = spotlightClamp(openProgress * 1.8);
    } else if (phase === 'closing') {
      const p = spotlightEaseInOutCubic(phaseT);
      if (isClaim) {
        const txFly = flyTarget.dx * p;
        const tyFly = flyTarget.dy * p;
        scale = spotlightLerp(1, 0.17, p);
        opacity = spotlightClamp(1 - Math.max(0, (p - 0.65) / 0.35));
        surfaceEl.style.transform = `translate(${txFly.toFixed(1)}px, ${tyFly.toFixed(1)}px) scale(${scale.toFixed(3)})`;
      } else {
        scale = spotlightLerp(1, 0.86, p);
        opacity = spotlightClamp(1 - p);
        surfaceEl.style.transform = `translate(0px, ${(14 * p).toFixed(1)}px) scale(${scale.toFixed(3)})`;
      }
      surfaceEl.style.opacity = opacity.toFixed(3);
    } else if (phase === 'switching') {
      const p = phaseT;
      if (p < 0.45) {
        const k = spotlightEaseInOutCubic(p / 0.45);
        surfaceEl.style.transform = `translate(${(-68 * k).toFixed(1)}px, 0px) scale(${spotlightLerp(1, 0.84, k).toFixed(3)})`;
        surfaceEl.style.opacity = (1 - k).toFixed(3);
      } else {
        const k = spotlightEaseOutCubic((p - 0.45) / 0.55);
        surfaceEl.style.transform = `translate(${(68 * (1 - k)).toFixed(1)}px, 0px) scale(${spotlightLerp(0.84, 1, k).toFixed(3)})`;
        surfaceEl.style.opacity = k.toFixed(3);
      }
    }

    if (phase === 'open' || phase === 'opening') {
      if (isClaim && !revealed && !flipActive && !reduced.matches) {
        drawYaw += Math.sin(nowSec * 1.4) * 0.1;
        drawPitch += Math.sin(nowSec * 1.1) * 0.035;
        hoverY += Math.sin(nowSec * 1.8) * 5;
      } else if (revealed && !drag && !flipActive && !reduced.matches) {
        hoverY += Math.sin(nowSec * 1.5) * 3.5;
      }
      if (flipActive) {
        hoverY += -Math.sin(spotlightClamp(flipT) * Math.PI) * 18;
        scale *= 1 + Math.sin(spotlightClamp(flipT) * Math.PI) * 0.1;
      }
      surfaceEl.style.transform = `translate(0px, ${hoverY.toFixed(1)}px) scale(${scale.toFixed(3)})`;
      surfaceEl.style.opacity = opacity.toFixed(3);
    }

    shadowEl.style.opacity = phase === 'closing' ? (1 - phaseT).toFixed(2) : (0.72 * openProgress).toFixed(2);
    shadowEl.style.transform = `scale(${(0.92 + -hoverY * 0.008).toFixed(3)})`;

    let animation = null;
    if (revealed && r.gpu && !reduced.matches && !facingBack) {
      if (medalAnimStart === 0) medalAnimStart = nowSec;
      const dur = model.duration || 5;
      const spd = (model.speed || 100) / 100;
      const t = (((nowSec - medalAnimStart) % dur) + dur) % dur;
      const f = Math.max(0, Math.min(1, t / 0.25, (dur - t) / 0.42));
      animation = { time: t * spd, span: dur * spd, amount: f * f * (3 - 2 * f) };
    }

    const size = Math.max(600, Math.min(1200, Math.round((surfaceEl.clientWidth || 300) * Math.max(2, devicePixelRatio || 1))));
    r.draw(model, {
      date: model.issue || item.date || today,
      stamp: item.date || '已获得',
      size,
      yaw: drawYaw,
      pitch: drawPitch,
      moving: !!(drag || flipActive || Math.abs(vx) > 0.01 || Math.abs(vy) > 0.01),
      animation,
      frontOnly: false,
      locked: false,
    });
    const faceLabel = facingBack ? '背面' : '正面';
    if (surfaceEl.dataset.face !== faceLabel) surfaceEl.dataset.face = faceLabel;
  }

  function updateAuraAndRing(dt) {
    const targetAura = revealed ? 0.6 : 0.34;
    const baseScale = revealed ? 1.08 : 0.84;
    if (burstAge >= 0) {
      burstAge += dt;
      const p = spotlightClamp(burstAge / 0.85);
      ringEl.style.transform = `translate(-50%, -50%) scale(${spotlightLerp(0.66, 2.05, spotlightEaseOutCubic(p)).toFixed(3)})`;
      ringEl.style.opacity = ((1 - p) * 0.88).toFixed(3);
      const flare = Math.sin(spotlightClamp(burstAge / 0.55) * Math.PI) * 0.28;
      auraEl.style.setProperty('--aura-opacity', ((targetAura + flare) * openProgress).toFixed(3));
      auraEl.style.setProperty('--aura-scale', (baseScale + flare * 0.4).toFixed(3));
      if (burstAge > 1.0) burstAge = -1;
    } else {
      ringEl.style.opacity = '0';
      auraEl.style.setProperty('--aura-opacity', (targetAura * openProgress).toFixed(3));
      auraEl.style.setProperty('--aura-scale', baseScale.toFixed(3));
    }
  }

  function updateCopyFade() {
    const show =
      phase === 'closing'
        ? Math.max(0, 1 - phaseT * 2.6)
        : phase === 'switching'
          ? phaseT < 0.45
            ? 1 - phaseT / 0.45
            : (phaseT - 0.45) / 0.55
          : openProgress;
    copyEl.style.opacity = spotlightClamp(show).toFixed(3);
    copyEl.style.transform = `translateY(${spotlightLerp(10, 0, spotlightClamp(show)).toFixed(1)}px)`;
    $('Eyebrow').style.opacity = spotlightClamp(openProgress).toFixed(3);
    primaryBtn.style.opacity = spotlightClamp(phase === 'closing' ? 1 - phaseT * 2.8 : openProgress).toFixed(3);
    subBtn.style.opacity = spotlightClamp(phase === 'closing' ? 1 - phaseT * 2.8 : openProgress).toFixed(3);
  }

  function commitClaim(list, focusItem) {
    if (!isClaim || typeof onClaim !== 'function') return;
    const fresh = list.filter((it) => it?.claimMeta && !claimedIds.has(it.claimMeta.id));
    if (!fresh.length) return;
    fresh.forEach((it) => claimedIds.add(it.claimMeta.id));
    onClaim(
      fresh.map((it) => it.claimMeta),
      focusItem || fresh[fresh.length - 1]
    );
  }

  function finalizeClose() {
    if (closed) return;
    closed = true;
    spotlightOpen = false;
    shower.clear();
    document.removeEventListener('keydown', keys, true);
    window.removeEventListener('popstate', onPop);
    if (!popped && window.history.state?.medalSpotlight) {
      spotlightIgnorePop = true;
      const clearIgnore = () => {
        spotlightIgnorePop = false;
      };
      window.addEventListener('popstate', () => setTimeout(clearIgnore, 0), { once: true });
      setTimeout(clearIgnore, 300);
      try {
        window.history.back();
      } catch {
        clearIgnore();
      }
    }
    renderer?.cpu.clear();
    renderer?.gpu?.gl.getExtension('WEBGL_lose_context')?.loseContext();
    renderer = null;
    host.remove();
    if (!hadModalOpen && !document.getElementById('medalModal')) {
      document.documentElement.classList.remove('is-modal-open');
    }
    if (openGalleryAfter && typeof onOpenGallery === 'function') {
      const target = openGalleryAfter;
      openGalleryAfter = null;
      onOpenGallery(target);
      return;
    }
    if (isClaim && lastClaimedItem && !document.getElementById('medalModal')) {
      toast('已收入勋章馆 · ' + lastClaimedItem.medal.name, 'ok');
    }
    if (typeof onClose === 'function') onClose();
    else (returnFocus || launcher?.entry)?.focus?.({ preventScroll: true });
  }

  function beginClose({ claimCurrent = false, claimAll = false, galleryTarget = null } = {}) {
    if (closed || phase === 'closing') return;
    if (isClaim) {
      if (claimAll) {
        commitClaim(items, items[items.length - 1]);
        lastClaimedItem = items[items.length - 1];
      } else if (claimCurrent && revealed) {
        const cur = currentItem();
        commitClaim([cur], cur);
        lastClaimedItem = cur;
      }
      if (galleryTarget) openGalleryAfter = galleryTarget;
      measureFlyTarget();
    }
    if (reduced.matches) {
      finalizeClose();
      return;
    }
    phase = 'closing';
    phaseT = 0;
    shower.clear();
    requestTick();
  }

  function triggerRevealFlip() {
    const canFlipPhase =
      phase === 'open' || phase === 'opening' || (phase === 'switching' && phaseT >= 0.45);
    if (!isClaim || revealed || flipActive || !canFlipPhase) return;
    if (phase === 'opening' || phase === 'switching') {
      openProgress = 1;
      phase = 'open';
      host.style.setProperty('--blur-p', '1');
      host.style.opacity = '1';
      surfaceEl.style.transform = 'translate(0px, 0px) scale(1)';
      surfaceEl.style.opacity = '1';
    }
    if (reduced.matches) {
      revealed = true;
      yaw = tx = -0.18;
      pitch = ty = 0.06;
      syncCopy(true);
      requestTick();
      return;
    }
    flipActive = true;
    flipT = 0;
    flipTriggeredBurst = false;
    requestTick();
  }

  function handlePrimary() {
    if (!isClaim) {
      beginClose();
      return;
    }
    if (!revealed) {
      triggerRevealFlip();
      return;
    }
    const cur = currentItem();
    commitClaim([cur], cur);
    lastClaimedItem = cur;
    if (qIndex < items.length - 1) {
      phase = 'switching';
      phaseT = 0;
      shower.clear();
      requestTick();
    } else {
      beginClose();
    }
  }

  function step(dt, nowSec) {
    let needMore = false;
    if (phase === 'opening') {
      openProgress = reduced.matches ? 1 : spotlightClamp(openProgress + dt / 0.42);
      host.style.setProperty('--blur-p', spotlightEaseOutCubic(openProgress).toFixed(4));
      host.style.opacity = spotlightClamp(openProgress * 2.2).toFixed(3);
      if (openProgress >= 1) {
        phase = 'open';
        host.style.opacity = '1';
      }
      needMore = true;
    } else if (phase === 'closing') {
      phaseT = spotlightClamp(phaseT + dt / (isClaim ? 0.46 : 0.24));
      openProgress = 1 - phaseT;
      host.style.setProperty('--blur-p', (1 - spotlightEaseInOutCubic(phaseT)).toFixed(4));
      host.style.opacity = (1 - Math.pow(phaseT, 2)).toFixed(3);
      if (phaseT >= 1) {
        finalizeClose();
        return false;
      }
      needMore = true;
    } else if (phase === 'switching') {
      const prev = phaseT;
      phaseT = spotlightClamp(phaseT + dt / 0.42);
      if (prev < 0.45 && phaseT >= 0.45) {
        qIndex++;
        revealed = false;
        flipActive = false;
        flipT = 0;
        flipTriggeredBurst = false;
        medalAnimStart = 0;
        yaw = tx = Math.PI - 0.22;
        pitch = ty = 0.08;
        vx = vy = 0;
        syncCopy(false);
      }
      if (phaseT >= 1) {
        phase = 'open';
        surfaceEl.style.transform = 'translate(0px, 0px) scale(1)';
        surfaceEl.style.opacity = '1';
      }
      needMore = true;
    }

    if (flipActive) {
      flipT = spotlightClamp(flipT + dt / 0.7);
      const p = spotlightEaseOutBack(flipT);
      yaw = spotlightLerp(Math.PI - 0.22, -0.18, p);
      pitch = spotlightLerp(0.08, 0.06, spotlightEaseOutCubic(flipT));
      tx = yaw;
      ty = pitch;
      if (!flipTriggeredBurst && flipT >= 0.42) {
        flipTriggeredBurst = true;
        revealed = true;
        medalAnimStart = nowSec;
        burstAge = 0;
        syncCopy(true);
        shower.spawn(spotlightTheme(currentItem()).ribbons);
      }
      if (flipT >= 1) {
        flipActive = false;
        yaw = tx = -0.18;
        pitch = ty = 0.06;
      }
      needMore = true;
    } else if (revealed && !drag && (phase === 'open' || phase === 'opening')) {
      if (vx || vy) {
        const decay = Math.exp(-4.2 * dt);
        const travel = (1 - decay) / 4.2;
        tx += vx * travel;
        ty = spotlightClamp(ty + vy * travel, -52 * deg, 52 * deg);
        vx *= decay;
        vy *= decay;
        if (Math.hypot(vx, vy) < 4 * deg) vx = vy = 0;
        needMore = true;
      }
      const follow = reduced.matches ? 1 : 1 - Math.exp(-9.5 * dt);
      if (Math.abs(tx - yaw) > 0.05 * deg || Math.abs(ty - pitch) > 0.05 * deg) {
        yaw += (tx - yaw) * follow;
        pitch += (ty - pitch) * follow;
        needMore = true;
      } else {
        yaw = tx;
        pitch = ty;
      }
    }

    if (phase === 'open' && !reduced.matches) needMore = true;
    if (shower.step(dt)) needMore = true;
    updateAuraAndRing(dt);
    updateCopyFade();
    drawMedal(nowSec);
    return needMore;
  }

  function requestTick() {
    if (closed || rafId) return;
    lastNow = performance.now();
    rafId = requestAnimationFrame(loop);
  }
  function loop(now) {
    rafId = 0;
    if (closed) return;
    const dt = Math.min(0.05, Math.max(0.001, (now - lastNow) / 1000));
    lastNow = now;
    virtualNow += dt;
    if (step(dt, virtualNow) && !closed) rafId = requestAnimationFrame(loop);
  }

  function keys(e) {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      beginClose({ claimCurrent: revealed });
      return;
    }
    if (e.key === 'Tab') {
      const nodes = [...host.querySelectorAll('button:enabled,[tabindex="0"]')].filter((n) => n.getClientRects().length);
      if (!nodes.length) return;
      const [first, last] = [nodes[0], nodes[nodes.length - 1]];
      if (e.shiftKey ? document.activeElement === first : document.activeElement === last) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      }
    }
  }
  function onPop() {
    popped = true;
    beginClose({ claimCurrent: revealed });
  }

  surfaceEl.addEventListener('pointerdown', (e) => {
    const canFlipPhase =
      phase === 'open' || (isClaim && !revealed && (phase === 'opening' || (phase === 'switching' && phaseT >= 0.45)));
    if (closed || !canFlipPhase) return;
    if (isClaim && !revealed) {
      triggerRevealFlip();
      return;
    }
    if (!e.isPrimary || e.button !== 0) return;
    vx = vy = 0;
    tx = yaw;
    ty = pitch;
    const sample = { x: e.clientX, y: e.clientY, t: e.timeStamp };
    drag = { id: e.pointerId, down: sample, last: sample, moved: false, samples: [sample] };
    surfaceEl.setPointerCapture(e.pointerId);
  });
  surfaceEl.addEventListener('pointermove', (e) => {
    if (drag?.id !== e.pointerId) return;
    const { down, last, samples } = drag;
    const point = { x: e.clientX, y: e.clientY, t: e.timeStamp };
    if (!drag.moved && Math.hypot(point.x - down.x, point.y - down.y) < 7) return;
    drag.moved = true;
    const dx = point.x - last.x,
      dy = point.y - last.y;
    if (Math.abs(dx) >= 1) sign = Math.sign(dx);
    tx += dx * 0.55 * deg;
    ty = spotlightClamp(ty - dy * 0.45 * deg, -52 * deg, 52 * deg);
    yaw = tx;
    pitch = ty;
    drag.last = point;
    samples.push(point);
    while (samples.length > 2 && samples[0].t < point.t - 80) samples.shift();
    requestTick();
  });
  const endDrag = (e) => {
    if (drag?.id !== e.pointerId) return;
    const { samples, last, moved } = drag;
    drag = null;
    if (e.type !== 'pointerup') return;
    if (!moved) {
      const center = Math.round(yaw / Math.PI) * Math.PI;
      tx = center + Math.PI * sign;
      ty = 0;
      requestTick();
      return;
    }
    if (!reduced.matches && e.timeStamp - last.t < 80) {
      const first = samples[0];
      const dt = Math.max(0.016, (last.t - first.t) / 1000);
      const fling = (d) => deg * Math.max(-220, Math.min(220, (d / dt) * 0.22));
      vx = fling(last.x - first.x);
      vy = fling(first.y - last.y);
    }
    requestTick();
  };
  surfaceEl.addEventListener('pointerup', endDrag);
  surfaceEl.addEventListener('pointercancel', endDrag);
  surfaceEl.addEventListener('lostpointercapture', endDrag);
  surfaceEl.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      if (isClaim && !revealed) triggerRevealFlip();
      else {
        const center = Math.round(yaw / Math.PI) * Math.PI;
        tx = center + Math.PI * sign;
        ty = 0;
        requestTick();
      }
    }
  });

  primaryBtn.addEventListener('click', handlePrimary);
  subBtn.addEventListener('click', () => {
    if (qIndex < items.length - 1) {
      beginClose({ claimAll: true });
    } else {
      const cur = currentItem();
      beginClose({
        claimCurrent: true,
        galleryTarget: { family: cur.family, id: cur.medal.id, year: cur.claimMeta?.year },
      });
    }
  });
  closeBtn.addEventListener('click', () => beginClose({ claimCurrent: revealed }));
  host.addEventListener('click', (e) => {
    if (e.target === host || e.target.classList.contains('mc-stage')) {
      beginClose({ claimCurrent: revealed });
    }
  });

  document.addEventListener('keydown', keys, true);
  window.addEventListener('popstate', onPop);
  syncCopy(!isClaim);
  host.style.setProperty('--blur-p', reduced.matches ? '1' : '0');
  host.style.opacity = reduced.matches ? '1' : '0';
  pushHistory();
  if (reduced.matches) {
    phase = 'open';
    step(0.016, 0);
  } else {
    requestTick();
  }
  (isClaim ? primaryBtn : closeBtn).focus({ preventScroll: true });
}

export async function openMedalClaim(launcher, pendingAwards, hooks = {}) {
  if (closingMedals) await closingMedals;
  if (!S.authenticated || S.tab !== 0 || document.getElementById('medalClaimOverlay')) return;
  const items = resolvePendingItems(S.readingStats, pendingAwards);
  if (!items.length) {
    await openMedals(launcher);
    return;
  }
  openSpotlightStage({
    mode: 'claim',
    items,
    launcher,
    returnFocus: launcher?.entry,
    onClaim: hooks.onClaim,
    onOpenGallery: hooks.onOpenGallery,
  });
}

export async function openMedals(launcher, target) {
  // A tap can reach the banner while the previous, inert sheet is sliding out.
  if (closingMedals) await closingMedals;
  if (!S.authenticated || S.tab !== 0 || document.getElementById('medalModal')) return;
  const host = document.createElement('div');
  host.id = 'medalModal';
  host.className = 'modal-backdrop';
  host.innerHTML = medalTemplate();
  document.body.append(host);
  const $ = (id) => host.querySelector('#md' + id);
  const action = (a) => host.querySelector('[data-action="' + a + '"]');
  const viewer = turntable($('Surface'));
  const thumbnails = new MedalRenderer();
  const scopeId = S.status?.deviceId || _pageDeviceId || location.host;
  const storageKey = 'box.medals.name.v1:' + scopeId;
  let name = readMedalNickname();
  if (typeof S.status?.medals?.nickname !== 'string' && name) {
    persistMedalNickname(name);
  }
  $('Name').value = name;
  let data,
    stats,
    feature,
    selected,
    manualYear = target?.year,
    filter = target?.family || 'week',
    visible = [],
    thumbFrame,
    closed = false;
  let todo = [];
  const library = $('Library'),
    detail = $('Detail'),
    shelf = $('Shelf'),
    year = $('Year'),
    yearButton = $('YearButton'),
    years = $('Years');
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  // Both pages share one grid cell, so the old view can slide away without
  // cloning canvas contents or losing the shelf's scroll position.
  function slide(node, offset, leaving = false) {
    node.getAnimations?.().forEach((a) => a.cancel());
    if (document.hidden || reduced.matches || !node.animate) {
      if (leaving) node.hidden = true;
      return;
    }
    const frames = [
      { transform: 'translateX(' + offset + ')', opacity: 0 },
      { transform: 'translateX(0)', opacity: 1 },
    ];
    const animation = node.animate(leaving ? frames.reverse() : frames, {
      duration: leaving ? 170 : 265,
      easing: 'cubic-bezier(.22,.72,.26,1)',
    });
    if (leaving) {
      animation.onfinish = () => {
        if (node.inert) node.hidden = true;
      };
    }
  }
  function changePage(forward) {
    const from = forward ? library : detail;
    const to = forward ? detail : library;
    // A descendant animation can retain Chromium's inherited inert state
    // across a fast return. Cancel it before disabling the outgoing page.
    from.getAnimations?.({ subtree: true }).forEach((a) => a.cancel());
    from.inert = true;
    to.inert = false;
    to.hidden = false;
    slide(from, forward ? '-12%' : '22%', true);
    slide(to, forward ? '22%' : '-12%');
    slide($('Title'), forward ? '12px' : '-12px');
  }
  const observer = new IntersectionObserver(
    (entries) => {
      for (const e of entries)
        if (e.isIntersecting) {
          observer.unobserve(e.target);
          todo.push(e.target);
        }
      schedule();
    },
    { root: shelf, rootMargin: '100px' }
  );
  function schedule() {
    if (thumbFrame || !todo.length || selected || closed || document.hidden) return;
    thumbFrame = requestAnimationFrame(() => {
      thumbFrame = 0;
      // A direct entry can open details between scheduling and painting.
      // Leave the hero in the queue so it gets drawn on return.
      if (selected || closed || document.hidden) return;
      const canvas = todo.shift();
      if (canvas?.isConnected) {
        const item = canvas.item;
        thumbnails.draw(canvas, item.medal, {
          size: 160,
          date: item.medal.issue || item.date || data.today,
          stamp: '',
          yaw: -0.115,
          pitch: 0.055,
        });
      }
      schedule();
    });
  }
  function stopThumbs() {
    cancelAnimationFrame(thumbFrame);
    thumbFrame = 0;
    todo = [];
    observer.disconnect();
    thumbnails.clear();
  }
  function setThumb(canvas, item) {
    canvas.item = item;
    if (canvas.closest('#mdFeature')) todo.push(canvas);
    else observer.observe(canvas);
  }
  function updateStats() {
    if (closed) return;
    if (!S.authenticated) {
      close();
      return;
    }
    const next = S.readingStats;
    if (stats === next && data) return;
    if (!next?.ok || !validDay(civilDay(next.today))) {
      $('Grid').textContent = '暂时没有可用的阅读统计，请刷新阅读页。';
      return;
    }
    stats = next;
    const y =
      manualYear ??
      (filter === 'week' ? calendar(civilDay(next.today)).year : Number(String(next.today).slice(0, 4)));
    data = collection(next, y);
    const old = selected?.medal.id;
    renderShelf();
    if (old) {
      const updated = visible.find((x) => x.medal.id === old);
      if (updated) inspect(updated);
      else goBack();
    }
  }
  function renderShelf() {
    if (!data) return;
    stopThumbs();
    host.dataset.medalFamily = filter;
    $('YearLabel').textContent = data.year + ' 年';
    yearButton.setAttribute('aria-label', '勋章年份，' + data.year + ' 年');
    library.style.setProperty('--tab-x', Object.keys(families).indexOf(filter) * 100 + '%');
    year.hidden = filter === 'hours' || !!selected || data.years.length < 2;
    for (const b of host.querySelectorAll('[data-family]'))
      b.setAttribute('aria-pressed', String(filter === b.dataset.family));
    const group = data.groups[filter],
      earned = group.filter((item) => item.won);
    const recent = earned.slice().sort((a, b) => b.date.localeCompare(a.date))[0];
    const live = group.find((item) => item.active);
    feature =
      filter === 'secret'
        ? recent
        : $('Only').checked
          ? live?.won
            ? live
            : recent
          : live || recent || group[0];
    const hero = $('Feature');
    hero.replaceChildren();
    if (feature) {
      const indicator = (feature.won ? medalPeriod(feature) + ' · ' : '') + medalStatus(feature);
      const p = medalProgress(feature, data.total);
      const info = feature.family === 'secret' ? feature.medal.message : p.summary || p.heading;
      hero.innerHTML = `<button class="md-hero" data-action="feature"><span><small>${indicator}</small><strong>${medalTitle(feature)}</strong><span>${info}</span></span><canvas width="160" height="160"></canvas></button>`;
      setThumb(hero.querySelector('canvas'), feature);
    } else if (filter === 'secret' && !$('Only').checked) {
      hero.innerHTML = '<div class="md-hero md-empty-secret">每一次翻书，都可能遇见彩蛋</div>';
    }
    $('Count').textContent = '已获得 ' + earned.length + ' / ' + group.length;
    visible = $('Only').checked ? earned : group;
    if (filter === 'week') {
      const available = visible.filter((item) => item.medal.issue <= data.today);
      visible = available.reverse().concat(visible.filter((item) => item.medal.issue > data.today));
    }
    if (filter === 'secret') visible = visible.slice().sort((a, b) => Number(b.won) - Number(a.won));
    const grid = $('Grid');
    grid.replaceChildren();
    let lastSection;
    for (const item of visible) {
      const { medal: m, won } = item;
      const mystery = filter === 'secret' && !won;
      const section =
        filter === 'secret' && won
          ? '已发现'
          : (filter === 'week' && m.issue > data.today ? '即将到来 · ' : '') + medalSection(item);
      if (section && section !== lastSection) {
        const el = document.createElement('h3');
        el.textContent = section;
        grid.append(el);
        lastSection = section;
      }
      const btn = document.createElement('button');
      btn.className = 'md-item' + (won ? ' earned' : '') + (item.active ? ' current' : '');
      btn.dataset.id = m.id;
      const label =
        filter === 'secret'
          ? won
            ? item.date.replaceAll('-', '.') || '已获得'
            : '查看线索'
          : medalPeriod(item);
      btn.innerHTML = `<span class="md-face">${mystery ? '<i>?</i>' : '<canvas width="160" height="160"></canvas>'}${won ? '' : lockIcon}</span>
        <strong>${mystery ? '未发现' : medalTitle(item)}</strong><small>${won || mystery ? label : medalStatus(item)}</small>`;
      const prefix = mystery ? section + '彩蛋 ' : won ? m.name + ' ' : '';
      btn.setAttribute('aria-label', prefix + label + ' ' + medalStatus(item));
      grid.append(btn);
      if (!mystery) setThumb(btn.querySelector('canvas'), item);
    }
    if (!visible.length) grid.innerHTML = '<p class="md-empty">还没有获得这个系列的勋章</p>';
    shelf.scrollTop = 0;
    schedule();
  }
  function inspect(item, initial = false) {
    const entering = !selected;
    selected = item;
    if (entering) {
      if (initial) {
        library.hidden = true;
        detail.hidden = false;
      } else changePage(true);
      action('back').hidden = false;
      year.hidden = true;
      $('Title').textContent = item.medal.series;
      detail.scrollTop = 0;
      action('back').focus({ preventScroll: true });
    }
    $('Signature').hidden = true;
    const mystery = item.family === 'secret' && !item.won;
    $('Stage').classList.toggle('mystery', mystery);
    const index = visible.indexOf(item);
    action('prev').disabled = index <= 0;
    action('next').disabled = index < 0 || index === visible.length - 1;
    action('fullscreen').disabled = !item.won;
    if (mystery) viewer.stop();
    else viewer.show(item, name, data.today);
    const p = medalProgress(item, data.total);
    // Keep the stage, navigation, scroll position and progress layout in place.
    $('MedalName').textContent = medalTitle(item);
    const earned = item.date ? item.date.replaceAll('-', '.') + ' 获得' : '已获得';
    $('Status').textContent = medalGridTitle(item) + (item.won ? ' · ' + earned : '');
    $('Message').textContent = item.won ? item.medal.message : '尚未获得';
    $('Info').classList.toggle('md-hours', item.family === 'hours');
    $('Info').classList.toggle('earned', item.won);
    $('Goal').textContent = p.heading;
    const bar = $('Progress');
    bar.hidden = p.fraction === null;
    if (!bar.hidden) bar.firstElementChild.style.width = p.fraction * 100 + '%';
    const rows = $('Conditions');
    while (rows.childElementCount > p.rows.length) rows.lastElementChild.remove();
    p.rows.forEach(([goal, n, hit, kind], i) => {
      let row = rows.children[i];
      if (!row) {
        row = document.createElement('div');
        row.className = 'md-condition';
        row.append(document.createElement('span'), document.createElement('b'));
        rows.append(row);
      }
      row.classList.toggle('hit', hit);
      row.classList.toggle('md-target', kind === 'target');
      row.firstElementChild.textContent = goal;
      row.lastElementChild.textContent = n + (hit ? ' ✓' : '');
    });
  }
  const more = action('more');
  const bannerToggle = $('BannerToggle');
  function showOptions(open) {
    const restoreFocus = document.activeElement === bannerToggle;
    more.setAttribute('aria-expanded', String(open));
    bannerToggle.hidden = !open;
    if (open) {
      bannerToggle.textContent = launcher.hidden ? '显示勋章横幅' : '隐藏勋章横幅';
      bannerToggle.focus({ preventScroll: true });
    } else if (restoreFocus) {
      more.focus({ preventScroll: true });
    }
  }
  function showYears(open) {
    if (open) {
      showOptions(false);
      $('Signature').hidden = true;
      years.replaceChildren(...data.years.map((value) => {
        const option = document.createElement('button');
        option.type = 'button';
        option.dataset.year = value;
        option.setAttribute('role', 'option');
        option.setAttribute('aria-selected', String(value === data.year));
        option.tabIndex = value === data.year ? 0 : -1;
        option.textContent = value + ' 年';
        return option;
      }));
    }
    yearButton.setAttribute('aria-expanded', String(open));
    years.hidden = !open;
    if (open) {
      const current = years.querySelector('[aria-selected="true"]');
      current.focus({ preventScroll: true });
      current.scrollIntoView({ block: 'nearest' });
    } else if (years.contains(document.activeElement)) yearButton.focus({ preventScroll: true });
  }
  host.onfocusin = (e) => {
    if (!years.hidden && !year.contains(e.target)) showYears(false);
    if (!bannerToggle.hidden && !e.target.closest('.md-more')) showOptions(false);
  };
  function goBack() {
    if (!years.hidden) return showYears(false);
    if (!bannerToggle.hidden) return showOptions(false);
    if (!$('Signature').hidden) {
      $('Signature').hidden = true;
      return;
    }
    if (!selected) {
      close();
      return;
    }
    const last = selected;
    selected = null;
    viewer.stop();
    changePage(false);
    action('back').hidden = true;
    year.hidden = filter === 'hours' || data.years.length < 2;
    $('Title').textContent = '阅读勋章';
    schedule();
    (host.querySelector('[data-id="' + last.medal.id + '"]') || action('close')).focus({ preventScroll: true });
  }
  const statsChanges = new MutationObserver(updateStats);
  async function close() {
    if (closed) return;
    closed = true;
    host.inert = true;
    statsChanges.disconnect();
    stopThumbs();
    viewer.stop();
    document.removeEventListener('visibilitychange', schedule);
    window.removeEventListener('keydown', keys, true);
    window.removeEventListener('popstate', pop);
    if (window.history.state?.medals) window.history.back();
    closeModal(host.id);
    // Keep the canvas intact until the closing transition has finished.
    if (!document.hidden && !reduced.matches && S.authenticated) {
      const animations = host.querySelector('.md-card').getAnimations?.() || [];
      closingMedals = Promise.allSettled(animations.map((a) => a.finished));
      await closingMedals;
      closingMedals = null;
    }
    viewer.dispose();
    host.remove();
    launcher.entry.focus({ preventScroll: true });
  }
  function pop() {
    if (spotlightOpen || spotlightIgnorePop) return;
    if ((!years.hidden || !bannerToggle.hidden) && S.authenticated) {
      goBack();
      push();
    } else if (selected && S.authenticated) {
      $('Signature').hidden = true;
      goBack();
      push();
    } else close();
  }
  function push() {
    try {
      window.history.pushState({ medals: true }, '');
    } catch {}
  }
  function keys(e) {
    if (spotlightOpen) return;
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      goBack();
      return;
    }
    if (year.contains(e.target) && ['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) {
      e.preventDefault();
      if (years.hidden) return showYears(true);
      const list = [...years.children];
      const step = e.key === 'ArrowDown' ? 1 : -1;
      const i = e.key === 'Home' ? 0 : e.key === 'End' ? list.length - 1 : list.indexOf(e.target) + step;
      list[Math.max(0, Math.min(list.length - 1, i))].focus();
      return;
    }
    if (e.key === 'Tab') {
      const nodes = [...host.querySelectorAll('button:enabled,input,[tabindex="0"]')].filter(
        (n) => n.getClientRects().length
      );
      const [first, last] = [nodes[0], nodes[nodes.length - 1]];
      if (e.shiftKey ? document.activeElement === first : document.activeElement === last) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
      }
    }
  }
  host.onclick = (e) => {
    if (closed) return;
    if (e.target === host) {
      goBack();
      return;
    }
    const b = e.target.closest('button');
    if (b === yearButton) return showYears(years.hidden);
    if (!years.hidden) {
      showYears(false);
      if (!b?.dataset.year) return;
      manualYear = Number(b.dataset.year);
      if (manualYear === data.year) return;
      const offset = manualYear > data.year ? '32px' : '-32px';
      data = collection(stats, manualYear);
      renderShelf();
      slide(shelf, offset);
      return;
    }
    if (b === more) return showOptions(bannerToggle.hidden);
    if (b === bannerToggle) {
      launcher.toggle();
      return showOptions(false);
    }
    if (!bannerToggle.hidden) showOptions(false);
    if (!b) return;
    const { id, family, action: cmd } = b.dataset;
    if (cmd === 'close') return close();
    if (cmd === 'back') return goBack();
    if (cmd === 'name') {
      const form = $('Signature');
      form.hidden = !form.hidden;
      $('Name').value = name;
      if (!form.hidden) $('Name').focus();
      return;
    }
    if (!data) return;
    if (family) {
      if (family === filter) return;
      const order = Object.keys(families);
      const offset = order.indexOf(family) > order.indexOf(filter) ? '32px' : '-32px';
      filter = family;
      const targetYear = manualYear ?? (filter === 'week' ? data.current.year : Number(data.today.slice(0, 4)));
      if (targetYear !== data.year) data = collection(stats, targetYear);
      renderShelf();
      slide(shelf, offset);
    }
    if (id) inspect(visible.find((i) => i.medal.id === id));
    if (cmd === 'feature') inspect(feature);
    if (cmd === 'fullscreen' && selected?.won) {
      viewer.stop();
      const targetItem = selected;
      openSpotlightStage({
        mode: 'inspect',
        items: [targetItem],
        launcher,
        returnFocus: action('fullscreen'),
        onClose: () => {
          if (!closed && selected === targetItem) {
            viewer.show(selected, name, data.today);
          }
          action('fullscreen')?.focus?.({ preventScroll: true });
        },
      });
      return;
    }
    if (cmd === 'next' || cmd === 'prev')
      inspect(visible[visible.indexOf(selected) + (cmd === 'next' ? 1 : -1)]);
  };
  $('Signature').onsubmit = (e) => {
    e.preventDefault();
    name = $('Name').value.trim().slice(0, 12);
    try {
      localStorage.setItem(storageKey, name);
    } catch {
      toast('署名仅在本次打开时有效');
    }
    persistMedalNickname(name);
    $('Signature').hidden = true;
    if (selected?.won) viewer.show(selected, name, data.today, true);
    else toast(name ? '已保存背面署名' : '已清除背面署名');
  };
  $('Only').onchange = () => {
    renderShelf();
    slide($('Grid'), '0px');
  };
  try {
    updateStats();
    const direct = target?.id && visible.find((item) => item.medal.id === target.id);
    if (direct && (filter !== 'secret' || direct.won)) inspect(direct, true);
    // The week KPI is updated even when there are no streak badges.
    statsChanges.observe(document.getElementById('stWeek'), { childList: true });
    document.addEventListener('visibilitychange', schedule);
    window.addEventListener('keydown', keys, true);
    window.addEventListener('popstate', pop);
    openModal(host.id);
    // Commit the starting transform before openModal toggles is-open.
    host.getBoundingClientRect();
    push();
    action(selected ? 'back' : 'close').focus({ preventScroll: true });
  } catch (error) {
    close();
    throw error;
  }
}
