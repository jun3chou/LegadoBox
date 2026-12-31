(() => {
  // BEGIN generated medal rules (tests/web/medals/build-banner.mjs)
  const weeklyThemes = [["初雪来信 雾松晨光 冰湖星轨 寒灯照卷 雪夜书屋 月落松林 远山新霁 星海漫游 炉边小记 冬日长歌 微光守夜 松间望月 岁末回声 凛冬序曲","153960 335269 303368 205976 173557 343956 215273 413461 244265 265469 184466 293953 103457 414670"],["春芽初醒 樱落书间 燕子归来 晨光入林 雨后新叶 花信如约 春山过客 云开见日 青枝微风 樱雪满径 飞燕衔春 绿野晨读 夏前一页 春末拾光","18765a b95172 30786d 357655 27845f b85477 276556 5d854b 38835c b96478 22695e 27683f 288675 b95d70"],["风起扬帆 海角灯塔 潮汐之歌 盛夏追光 远帆归港 蓝湾守望 浪花手记 星河入梦 乘风破浪 暮色航标 海风翻页 晴空远行 夏夜星航 海上余晖","136090 126773 146e8f 177697 1a709d 114f71 207a87 294477 115685 175469 236994 146e88 295283 144f73"],["金风入卷 枫红山径 秋日山林 桂月初升 麦浪成诗 霜叶如笺 层林尽染 月满书窗 丰收笔记 落枫小径 林间破晓 秋夜微光 归仓时节 晚秋枫影","aa621d 982f21 904519 9c5423 b67521 9c3a20 984623 884221 aa6423 9e3224 8d391b 853228 a8621f 952514"]];
  const weeklyGoals = {"need":3,"minutes":180,"days":3,"peak":45,"weekend":60,"streak":5};
  const months = [["雪野仙鹤","#203e67"],["花灯照夜","#82233e"],["纸鸢乘风","#116668"],["杏雨江南","#405d82"],["紫藤垂香","#49386e"],["小荷初绽","#0a6556"],["锦鲤戏水","#125279"],["云端远行","#363777"],["桂影满月","#132e56"],["银杏流金","#225148"],["雁过千山","#633251"],["冬夜列车","#163954"]];
  const trees = [[1,"初藏橡实","#578642",0],[3,"春雨破壳","#388251",0],[5,"顶土而出","#1e7956",0],[10,"书页萌芽","#116955",0],[20,"新叶舒展","#168988",0],[30,"第一道分枝","#107c74",0],[50,"迎风抽梢","#0c705e",0],[75,"小小树荫","#105e49",0],[100,"枝头新家","#104e3d",0],[150,"枝叶成荫","#ad632a",0],[200,"雏鸟试飞","#a45229",0],[250,"花苞初绽","#9c4229",0],[300,"繁花来信","#963731",0],[350,"花间秋千","#8a3237",0],[400,"落英纷飞","#822e40",0],[450,"花下小憩","#762b45",0],[500,"树下长椅","#682744",0],[600,"初果压枝","#28779b",0],[700,"双枝结实","#206591",0],[800,"果香满树","#185484",0],[900,"林间果篮","#174373",0],[1000,"千时丰收","#15345d",5],[1500,"树上平台","#7555a2",5],[2000,"枝间书架","#674a9b",5],[2500,"书屋初筑","#5c4091",5],[3000,"萤火树屋","#513886",5],[3500,"对窗夜读","#47307a",5],[4000,"长廊藏书","#412871",5],[4500,"灯火相连","#382364",5],[5000,"林间书馆","#311d57",10],[6000,"书馆新苗","#183958",10],[7000,"双木相依","#172e53",10],[8000,"枝间连桥","#1e2651",10],[9000,"万家书灯","#27204f",10],[10000,"藏书森林","#301952",0]];
  const levels = [{"days":7,"minutes":300,"metal":"bronze","name":"一星月章"},{"days":15,"minutes":900,"metal":"silver","name":"二星月章"},{"days":22,"minutes":1800,"metal":"gold","name":"三星月章"},{"days":28,"minutes":3000,"metal":"platinum","name":"四星典藏章"}];
  const criteria = {"minutes":"累计分钟","days":"阅读天数","peak":"单日分钟","weekend":"周末分钟","streak":"连续天数"};
  const gaps = [7,30,90,180,365];
  const dayMs = 86400000;
  const festivalTable = ["01-25 06-25 10-01","02-12 06-14 09-21","02-01 06-03 09-10","01-22 06-22 09-29","02-10 06-10 09-17","01-29 05-31 10-06","02-17 06-19 09-25","02-06 06-09 09-15","01-26 05-28 10-03","02-13 06-16 09-22","02-02 06-05 09-12","01-23 06-24 10-01","02-11 06-12 09-19","01-31 06-01 09-08","02-19 06-20 09-27","02-08 06-10 09-16","01-28 05-30 10-04","02-15 06-18 09-24","02-04 06-07 09-13","01-24 05-27 10-02","02-12 06-14 09-20"];
  const eggs = [{"key":"ocean","name":"周末远航","condition":"周末累计阅读 120 分钟","enamel":"#154c72"},{"key":"star","name":"沉浸星河","condition":"单日累计阅读 180 分钟","enamel":"#493566"},{"key":"dust","name":"书架积灰","condition":7,"enamel":"#42325c"},{"key":"sleep","name":"冬眠结束","condition":30,"enamel":"#243668"},{"key":"dino","name":"远古读者","condition":90,"enamel":"#125451"},{"key":"ghost","name":"失踪人口回归","condition":180,"enamel":"#3b2863"},{"key":"relic","name":"文物出土","condition":365,"enamel":"#614337"},{"key":"fish","name":"摸鱼大师","condition":"连续 5 天每天有阅读且不足 5 分钟","enamel":"#164969"},{"key":"minute","name":"极限打卡","condition":"单日只读了 1 分钟","enamel":"#52214a"},{"key":"sprint","name":"突然上进","condition":"前一天读了不到 10 分钟，次日超过 3 小时","enamel":"#42235d"},{"key":"sofa","name":"周末特种兵","condition":"同一个周末累计阅读 8 小时","enamel":"#1c465b"},{"key":"spark","name":"新年第一页","condition":"01-01","enamel":"#172963","minutes":15},{"key":"feast","name":"岁岁有书","condition":"eve","enamel":"#802537","minutes":20},{"key":"luck","name":"开卷大吉","condition":"spring","enamel":"#a52426","minutes":10},{"key":"tangyuan","name":"灯火阑珊","condition":"lantern","enamel":"#8b3453","minutes":15},{"key":"rosebud","name":"书中情人","condition":"02-14","enamel":"#802046","minutes":14},{"key":"joker","name":"今天不骗人","condition":"04-01","enamel":"#452764","minutes":41},{"key":"globe","name":"以书为友","condition":"04-23","enamel":"#124474","minutes":42},{"key":"dragon","name":"粽有书香","condition":"dragon","enamel":"#125351","minutes":15},{"key":"palace","name":"千里共婵娟","condition":"autumn","enamel":"#2c366a","minutes":20},{"key":"pumpkin","name":"万圣奇遇","condition":"10-31","enamel":"#422261","minutes":30},{"key":"sleigh","name":"圣诞来信","condition":"12-25","enamel":"#0d4d44","minutes":25},{"key":"hourglass","name":"最后一页","condition":"12-31","enamel":"#253255","minutes":30},{"key":"trio","name":"三生有幸","condition":"单日恰好阅读 33 分钟","enamel":"#40356a"},{"key":"six","name":"六六大顺","condition":"单日恰好阅读 66 分钟","enamel":"#882a36"},{"key":"fortune","name":"一路发发","condition":"累计阅读 888 小时","enamel":"#693021"},{"key":"heart","name":"书海告白","condition":"累计阅读 520 小时","enamel":"#792445"},{"key":"knot","name":"一生一世","condition":"累计阅读 1314 小时","enamel":"#722d26"},{"key":"leap","name":"时间旅行者","condition":"闰年 2 月 29 日有阅读","enamel":"#173955"},{"key":"perfect","name":"完美主义者","condition":"自然月内每天都有阅读","enamel":"#125449"}];
  const festivals = new Map(), byKey = new Map(eggs.map(e => [e.key, e]));
  const byId = new Map(trees.map(([hours, , , slots]) => ["hours-" + hours, {hours, slots}]));
  const hourOf = (m) => byId.get(m?.id);
  const validDay = function validDay(day) {
    if (typeof day !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(day)) return false;
    const d = new Date(day + 'T00:00:00Z');
    return Number.isFinite(+d) && d.toISOString().slice(0, 10) === day;
  };
  const civilDay = (raw) => String(raw).replace(/^(\d{4})(\d{2})(\d{2})$/, '$1-$2-$3');
  const shift = (day, n) => new Date(Date.parse(day) + n * dayMs).toISOString().slice(0, 10);
  const calendar = function calendar(day) {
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
  };
  const periodKey = function periodKey(day, period) {
    if (period === 'life') return 'life';
    const c = calendar(day);
    return period === 'week' ? c.weekKey : c.monthKey;
  };
  const readDays = function readDays(stats) {
    if (!Array.isArray(stats?.daily)) throw Error('没有可用的逐日记录');
    const records = new Map();
    for (const { date, sec } of stats.daily) {
      const day = String(date).replace(/^(\d{4})(\d{2})(\d{2})$/, '$1-$2-$3');
      if (validDay(day) && Number.isSafeInteger(sec) && sec > 0)
        records.set(day, Math.max(sec, records.get(day) || 0));
    }
    return [...records].sort(([a], [b]) => a.localeCompare(b));
  };
  const readingLedger = function readingLedger(stats) {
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
  };
  const grows = (m) => m.period === 'month' && m.growth === 'ladder';
  const progress = function progress(m, s) {
    if (grows(m)) {
      const passed2 = levels.filter((l) => s.days >= l.days || s.minutes >= l.minutes).length;
      return { goals: ['minutes', 'days'], passed: passed2, won: passed2 > 0 };
    }
    if (eggOf(m) && !m.peak && !m.weekend && !m.minutes)
      return { goals: [], won: !!s.earned, passed: s.earned ? 1 : 0 };
    const goals = Object.keys(criteria).filter((k) => m[k] > 0);
    const passed = goals.filter((k) => s[k] >= m[k]).length;
    return { goals, passed, won: passed >= m.need };
  };
  const evaluate = function evaluate(m, rows, through) {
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
  };
  const litGems = function litGems(step, minutes) {
    return Math.max(0, Math.min(step.slots, Math.floor((minutes - step.hours * 60) / 6e3)));
  };
  const eggOf = function eggOf(m) {
    if (!m.id?.startsWith('secret-')) return;
    const e = byKey.get(m.id.split('-')[1]);
    if (e && m.id === 'secret-' + e.key + (e.minutes ? '-' + m.issue?.slice(0, 4) : '')) return e;
  };
  const findEgg = function findEgg(m, rows, through) {
    const e = eggOf(m);
    if (!e || m.weekend || m.peak || m.minutes) return null;
    return discoveryDay(e, m.issue, rows, through);
  };
  const discoveryDay = function discoveryDay(e, issue, rows, through) {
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
  };
  const lunarDates = function lunarDates(year) {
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
  };
  const tableDates = function tableDates(year) {
    const row = festivalTable[year - 2020];
    if (!row) return {};
    const [spring, dragon, autumn] = row.split(' ').map((s) => year + '-' + s);
    const dates = { spring, dragon, autumn, eve: shift(spring, -1), lantern: shift(spring, 14) };
    festivals.set(year, dates);
    return dates;
  };
  const festivalDates = function festivalDates(year) {
    try {
      return lunarDates(year);
    } catch {
      return tableDates(year);
    }
  };
  const hiddenDesigns = function hiddenDesigns(year, base2) {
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
  };
  // END generated medal rules
  const banner = document.getElementById('medalBanner');
  const button = document.getElementById('openMedalsBtn');
  const shortcut = document.getElementById('medalShortcut');
  const preference = 'kd_medal_banner';
  function setBannerHidden(hidden) {
    banner.hidden = hidden;
    shortcut.hidden = !hidden;
  }
  const launcher = {
    get hidden() { return banner.hidden; },
    get entry() { return banner.hidden ? shortcut : button; },
    toggle() {
      setBannerHidden(!banner.hidden);
      if (!banner.hidden) update();
      try {
        localStorage.setItem(preference, banner.hidden ? 'off' : 'on');
      } catch {
        toast('横幅设置仅本次有效');
        return;
      }
      toast(banner.hidden ? '已隐藏，点「生成报告」旁的勋章可重新开启' : '已显示勋章横幅');
    }
  };
  try { setBannerHidden(localStorage.getItem(preference) === 'off'); }
  catch { setBannerHidden(false); }
  const content = document.getElementById('mbContent');
  const coin = button.querySelector('.weekly-coin');
  const dots = [...document.querySelectorAll('#mbDots button')];
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const blank = { family: 'week', title: '阅读勋章', hint: '查看勋章馆', tile: 2 };
  const claimTag = document.getElementById('mbClaimTag');
  const claimPrefix = 'box.medals.claimed.v1:';
  const claimPriority = { secret: 0, month: 1, hours: 2, week: 3 };
  let cards = [blank], active = 0, manual = false, lastStats;
  let unclaimed = [], claimStats = null, pulseTimer = null;
  let serverStatusSynced = !!(S.status?.ok && S.online);
  let lastPushedSig = '';

  function claimKey() {
    const scopeId = S.status?.deviceId || (typeof _pageDeviceId === 'string' && _pageDeviceId) || location.host;
    return claimPrefix + scopeId;
  }
  function normalizeClaimStore(raw) {
    if (!raw || typeof raw !== 'object') return null;
    const seen = (raw.seen && typeof raw.seen === 'object') ? raw.seen : {};
    const lastToday = typeof raw.lastToday === 'string' && validDay(raw.lastToday) ? raw.lastToday : '';
    if (!lastToday && Object.keys(seen).length === 0) return null;
    const cleanSeen = {};
    for (const [k, v] of Object.entries(seen)) {
      const n = Number(v);
      if (k && Number.isFinite(n) && n > 0) cleanSeen[k] = n;
    }
    return { v: 1, lastToday, seen: cleanSeen };
  }
  function readLocalClaimStore() {
    try {
      const raw = localStorage.getItem(claimKey());
      return raw ? normalizeClaimStore(JSON.parse(raw)) : null;
    } catch {
      return null;
    }
  }
  function readServerClaimStore() {
    return normalizeClaimStore(S.status?.medals);
  }
  function mergeClaimStores(a, b) {
    if (!a && !b) return null;
    if (!a) return { v: 1, lastToday: b.lastToday, seen: { ...b.seen } };
    if (!b) return { v: 1, lastToday: a.lastToday, seen: { ...a.seen } };
    const seen = { ...a.seen };
    for (const [k, v] of Object.entries(b.seen)) {
      seen[k] = Math.max(Number(seen[k] || 0), Number(v || 0));
    }
    const lastToday = !a.lastToday ? b.lastToday : (!b.lastToday || a.lastToday >= b.lastToday ? a.lastToday : b.lastToday);
    return { v: 1, lastToday, seen };
  }
  function claimStoresEqual(a, b) {
    if (!a && !b) return true;
    if (!a || !b) return false;
    if ((a.lastToday || '') !== (b.lastToday || '')) return false;
    const ak = Object.keys(a.seen || {});
    const bk = Object.keys(b.seen || {});
    if (ak.length !== bk.length) return false;
    for (const k of ak) {
      if (Number(a.seen[k]) !== Number(b.seen[k])) return false;
    }
    return true;
  }
  function readClaimStore() {
    return mergeClaimStores(readLocalClaimStore(), readServerClaimStore());
  }
  function syncClaimStoreToServer(store) {
    if (!store || !S.authenticated || !S.online || document.documentElement.classList.contains('is-offline')) return;
    const payload = { v: 1, lastToday: store.lastToday || '', seen: store.seen || {} };
    const sig = JSON.stringify(payload);
    if (sig === lastPushedSig) return;
    lastPushedSig = sig;
    fetch('/api/medals/state', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: sig,
      keepalive: true,
    }).then(r => (r.ok ? r.json() : null)).then(data => {
      if (data?.ok && data.medals && S.status && typeof S.status === 'object') {
        S.status.medals = data.medals;
      }
    }).catch(() => {
      if (lastPushedSig === sig) lastPushedSig = '';
    });
  }
  function writeClaimStore(store, pushServer = true) {
    const clean = { v: 1, lastToday: store?.lastToday || '', seen: store?.seen || {} };
    try {
      localStorage.setItem(claimKey(), JSON.stringify(clean));
    } catch {}
    if (S.status && typeof S.status === 'object') {
      const cur = (S.status.medals && typeof S.status.medals === 'object') ? S.status.medals : {};
      S.status.medals = { ...cur, v: 1, lastToday: clean.lastToday, seen: { ...clean.seen } };
    }
    if (pushServer) syncClaimStoreToServer(clean);
  }
  window.onServerMedalState = (serverMedals, isSnapshot) => {
    if (!isSnapshot) serverStatusSynced = true;
    const local = readLocalClaimStore();
    const remote = normalizeClaimStore(serverMedals);
    const merged = mergeClaimStores(local, remote);
    if (merged && !claimStoresEqual(merged, local)) {
      writeClaimStore(merged, false);
    }
    if (!isSnapshot && merged && !claimStoresEqual(merged, remote)) {
      syncClaimStoreToServer(merged);
    }
    if (S.readingStats?.ok) {
      syncUnclaimed(S.readingStats, true);
      render();
    }
  };
  function collectEarnedAwards(stats, prevSeen) {
    if (!stats?.ok || !validDay(civilDay(stats.today)) || (stats.daily && !Array.isArray(stats.daily))) return null;
    const ledger = readingLedger(stats);
    const today = ledger.today;
    const items = [];
    for (const [key, events] of ledger.periods) {
      if (!events.length) continue;
      const lastDay = events[events.length - 1][0];
      const period = { today: lastDay, current: calendar(lastDay), periods: ledger.periods };
      if (key.includes('W')) {
        const card = weekly(period);
        if (card.won) {
          items.push({
            id: card.id,
            family: 'week',
            year: period.current.year,
            date: card.date || lastDay,
            effectiveDate: card.date || lastDay,
            level: 1,
            priority: claimPriority.week,
          });
        }
      } else {
        const card = monthly(period);
        if (card.level > 0) {
          const prevLevel = Number(prevSeen?.[card.id] || 0);
          const eff = prevLevel > 0 ? lastDay : (card.date || lastDay);
          items.push({
            id: card.id,
            family: 'month',
            year: Number(lastDay.slice(0, 4)),
            date: card.date || lastDay,
            effectiveDate: eff,
            level: card.level,
            prevLevel,
            lastDay,
            priority: claimPriority.month,
          });
        }
      }
    }
    trees.forEach(([hours]) => {
      const threshold = hours * 3600;
      if (ledger.total < threshold) return;
      const date = ledger.total === ledger.sum
        ? (ledger.timeline.find(([, sec]) => sec >= threshold)?.[0] || '')
        : '';
      items.push({
        id: 'hours-' + hours,
        family: 'hours',
        hours,
        date,
        effectiveDate: date,
        level: 1,
        priority: claimPriority.hours,
      });
    });
    for (const card of earnedSecrets(ledger)) {
      const key = card.id.split('-')[1] || '';
      const settlesTomorrow = ['fish', 'minute', 'trio', 'six'].includes(key);
      const eff = card.date ? (settlesTomorrow ? shift(card.date, 1) : card.date) : '';
      items.push({
        id: card.id,
        family: 'secret',
        year: card.year,
        date: card.date || '',
        effectiveDate: eff,
        level: 1,
        priority: claimPriority.secret,
      });
    }
    return { today, items };
  }
  function sortPending(list) {
    return list.sort((a, b) => {
      if (a.priority !== b.priority) return a.priority - b.priority;
      const da = a.effectiveDate || a.date || '';
      const db = b.effectiveDate || b.date || '';
      if (da !== db) return db.localeCompare(da);
      if (a.hours && b.hours) return b.hours - a.hours;
      return String(b.id).localeCompare(String(a.id));
    });
  }
  function syncClaimVisuals() {
    const hasAny = unclaimed.length > 0;
    shortcut.classList.toggle('is-unclaimed', hasAny);
    const card = cards[active];
    const showOnBanner = hasAny && card && (!manual || unclaimed.some(u => u.family === card.family));
    banner.classList.toggle('is-unclaimed', showOnBanner);
    banner.dataset.unclaimed = showOnBanner ? 'true' : 'false';
    if (claimTag) {
      claimTag.hidden = !showOnBanner;
      if (showOnBanner) {
        claimTag.textContent = unclaimed.length > 1 ? '拆封 · ' + unclaimed.length : '拆封';
      }
    }
  }
  function syncUnclaimed(stats, force = false) {
    if (!S.authenticated || !stats?.ok || !validDay(civilDay(stats.today)) || (stats.daily && !Array.isArray(stats.daily))) {
      return;
    }
    if (!serverStatusSynced && !readLocalClaimStore() && !S.status?.ok) {
      return;
    }
    if (!force && claimStats === stats) return;
    claimStats = stats;
    const stored = readClaimStore();
    const collected = collectEarnedAwards(stats, stored?.seen);
    if (!collected) {
      unclaimed = [];
      return;
    }
    const { today, items } = collected;
    if (!stored) {
      const seen = {};
      for (const it of items) seen[it.id] = Math.max(seen[it.id] || 0, it.level);
      writeClaimStore({ v: 1, lastToday: today, seen });
      unclaimed = [];
      return;
    }
    // Guard against backward clock jumps or synthetic tests switching to older dates.
    if (stored.lastToday && today < shift(stored.lastToday, -2)) {
      unclaimed = [];
      return;
    }
    const seen = { ...stored.seen };
    const windowStart = shift(today, -14);
    const pending = [];
    let dirty = false;
    for (const it of items) {
      const prev = Number(seen[it.id] || 0);
      if (it.level <= prev) continue;
      const eff = it.effectiveDate;
      const inWindow = !eff || (eff >= windowStart && eff <= today);
      if (inWindow) {
        pending.push({ ...it, prevLevel: prev });
      } else {
        seen[it.id] = it.level;
        dirty = true;
      }
    }
    if (!stored.lastToday || today > stored.lastToday) {
      stored.lastToday = today;
      dirty = true;
    }
    if (dirty) writeClaimStore({ v: 1, lastToday: stored.lastToday, seen });
    unclaimed = sortPending(pending);
  }
  function markClaimed(items, lastAward) {
    if (!Array.isArray(items) || !items.length) return;
    const stored = readClaimStore() || { v: 1, lastToday: civilDay(S.readingStats?.today || ''), seen: {} };
    const seen = { ...stored.seen };
    for (const it of items) {
      if (!it?.id) continue;
      const lvl = Number(it.level || 1);
      seen[it.id] = Math.max(Number(seen[it.id] || 0), lvl);
    }
    const today = validDay(civilDay(S.readingStats?.today || '')) ? civilDay(S.readingStats.today) : stored.lastToday;
    const nextLast = !stored.lastToday || (today && today > stored.lastToday) ? today : stored.lastToday;
    writeClaimStore({ v: 1, lastToday: nextLast, seen });
    claimStats = null;
    if (S.readingStats) syncUnclaimed(S.readingStats, true);
    if (lastAward?.family) {
      const idx = cards.findIndex(c => c.family === lastAward.family);
      if (idx >= 0) {
        active = idx;
        manual = false;
      }
    }
    render();
    if (lastAward && !banner.hidden) {
      banner.classList.remove('is-claimed-pulse');
      void banner.offsetWidth;
      banner.classList.add('is-claimed-pulse');
      if (pulseTimer) clearTimeout(pulseTimer);
      pulseTimer = setTimeout(() => banner.classList.remove('is-claimed-pulse'), 720);
    }
  }
  window.absorbMedalClaimBaseline = () => {
    if (!S.authenticated || !S.readingStats?.ok) return;
    const collected = collectEarnedAwards(S.readingStats, null);
    if (!collected) return;
    const seen = {};
    for (const it of collected.items) seen[it.id] = Math.max(seen[it.id] || 0, it.level);
    writeClaimStore({ v: 1, lastToday: collected.today, seen });
    unclaimed = [];
    claimStats = S.readingStats;
    syncClaimVisuals();
  };

  function weekly({today, current, periods}) {
    const monday = shift(today, -current.dow);
    const thursday = shift(monday, 3);
    const season = day => Math.floor((Number(day.slice(5, 7)) % 12) / 3);
    const row = season(thursday);
    let col = row === 0 ? 5 : 0;
    for (let d = shift(thursday, -7); d.slice(0, 4) === String(current.year); d = shift(d, -7))
      if (season(d) === row) col++;
    col %= 14;
    const [names, colors] = weeklyThemes[row];
    const id = 'week-' + current.weekKey;
    const m = {id, period:'week', issue:monday, ...weeklyGoals};
    const rows = periods.get(current.weekKey) || [];
    const state = evaluate(m, rows, today).current;
    const {passed, won} = progress(m, state);
    const period = '第 ' + Number(current.week) + ' 周';
    const card = {
      family: 'week', id, tile: row * 14 + col, enamel: '#' + colors.split(' ')[col],
      title: (won ? names.split(' ')[col] : '周纪念章') + ' · ' + period,
      stamp: current.year + ' ✦ W' + current.week, date: state.earned, won,
    };
    if (won) return {...card, hint:'✓ 已获得'};
    const seconds = rows.find(([date]) => date === today)?.[1] || 0;
    const targets = [];
    if (state.minutes < m.minutes) targets.push(m.minutes * 60 - state.seconds);
    if (state.peak < m.peak) targets.push(m.peak * 60 - seconds);
    if (current.dow >= 5 && state.weekend < m.weekend) targets.push(m.weekend * 60 - state.weekendSec);
    if (!seconds && (state.days === m.days - 1 ||
        (state.run === m.streak - 1 && state.last === Date.parse(today) - dayMs))) targets.push(60);
    const minutes = Math.ceil(Math.min(...targets) / 60);
    const next = passed === m.need - 1 && Number.isFinite(minutes)
      ? '再读 ' + minutes + ' 分钟' : '还差 ' + (m.need - passed) + ' 项';
    return {...card, fraction: passed / m.need, hint: passed + '/' + m.need + ' · ' + next};
  }

  function duration(min) {
    const h = Math.floor(min / 60), rest = min % 60;
    return h && rest ? h + '时' + rest + '分' : h ? h + ' 小时' : rest + ' 分钟';
  }
  function monthly({current, periods, today}) {
    const index = Number(current.month) - 1;
    const [name, enamel] = months[index];
    const id = 'month-' + current.monthKey;
    const m = {id, period:'month', issue:current.monthKey + '-01', growth:'ladder'};
    const s = evaluate(m, periods.get(current.monthKey) || [], today).current;
    const title = (s.level ? name : '月纪念章') + ' · ' + (index + 1) + ' 月';
    const card = {family:'month', id, title, enamel,
      tile:56 + index, date:s.earned, level:s.level, won:s.level > 0};
    const target = levels[s.level];
    if (!target) return {...card, hint:'四星典藏', done:true};
    const days = target.days - s.days, min = target.minutes - s.minutes;
    const remainingDays = new Date(Date.UTC(+today.slice(0, 4), index + 1, 0)).getUTCDate()
      - Number(today.slice(8)) + (s.last === Date.parse(today) ? 0 : 1);
    const byDays = s.days / target.days, byTime = s.minutes / target.minutes;
    const useDays = days <= remainingDays && byDays >= byTime;
    return {...card, fraction:useDays ? byDays : byTime,
      hint:'再读 ' + (useDays ? days + ' 天' : duration(min)) + (s.level ? '升星' : '获章')};
  }
  function cumulative({total}) {
    const next = trees.findIndex(([hours]) => total < hours * 3600);
    const growing = next > 0 && trees[next - 1][3] > 0;
    const i = next < 0 ? trees.length - 1 : growing ? next - 1 : next;
    const [hours, name, enamel, slots] = trees[i];
    const won = growing || next < 0;
    const card = {family:'hours', id:'hours-' + hours, title:(won ? name + ' · ' : '累计阅读 ') + hours + ' 小时',
      tile:68 + i, enamel, won};
    if (next < 0) return {...card, hint:'✓ 已达最高阶段'};
    if (growing) {
      const gems = litGems({hours, slots}, total / 60);
      const left = Math.ceil((trees[next][0] * 3600 - total) / 60);
      return {...card, slots, gems, hint:'宝石 ' + gems + '/' + slots + ' · 还差 ' + duration(left)};
    }
    const left = Math.ceil((hours * 3600 - total) / 60);
    return {...card, fraction:total / (hours * 3600), hint:'还差 ' + duration(left)};
  }

  function* earnedSecrets({rows, today, years, total, sum, timeline}, latestOnly = false) {
    let latestDate = '';
    const year = Number(today.slice(0, 4));
    // Lifetime awards span all years. A festival belongs to its own edition.
    for (const y of [...years].sort((a,b) => b - a)) {
      if (y > year || (latestOnly && latestDate.slice(0, 4) > String(y))) continue;
      const designs = hiddenDesigns(y, (family, key, number) =>
        ({id:family + '-' + key, number, period:'life', need:1}));
      for (const m of designs) {
        if (y !== year && !m.issue) continue;
        let date = '';
        if (m.minutes) {
          if (total < m.minutes * 60) continue;
          if (total === sum) date = timeline.find(([, sec]) => sec >= m.minutes * 60)[0];
        } else {
          date = evaluate(m, rows, today).current.earned;
          if (!date) continue;
        }
        if (date > latestDate) latestDate = date;
        // Short-session awards settle after midnight. Keep their original
        // engraving date but feature them on the first day they can be seen.
        const settlesTomorrow = ['fish', 'minute', 'trio', 'six'].includes(eggOf(m).key);
        const fresh = date === today || (settlesTomorrow && date && shift(date, 1) === today);
        yield {family:'secret', id:m.id, year:m.issue && y !== year ? y : undefined, tile:103 + m.number - 1,
          enamel:m.enamel, title:m.name + ' · 彩蛋', date, fresh, won:true,
          hint:fresh ? '✦ 今天发现' : date ? date.replace(/-/g, '.') + ' 发现' : '✓ 已获得'};
      }
    }
  }

  function latestSecret(ledger) {
    let latest;
    for (const card of earnedSecrets(ledger, true))
      if (!latest || card.date > latest.date) latest = card;
    return latest || {family:'secret', title:'隐藏彩蛋', hint:'查看线索', mystery:true, enamel:'#704126'};
  }

  // Reuse banner rules and artwork without downloading the 3D gallery.
  // Yearly reports use actual award dates, including across ISO week boundaries.
  window.readingReportSummary = (stats) => {
    if (!validDay(civilDay(stats?.today)) || (stats.daily && !Array.isArray(stats.daily)))
      return {daily:[], awards:[]};
    const ledger = readingLedger(stats);
    const year = ledger.today.slice(0, 4);
    const groups = {week: [], month: [], hours: [], secret: []};
    function add(card) {
      if (card.won && card.date.startsWith(year)) groups[card.family].push(card);
    }
    for (const [key, events] of ledger.periods) {
      const today = events[events.length - 1][0];
      if (!today.startsWith(year)) continue;
      const period = {today, current:calendar(today), periods:ledger.periods};
      add(key.includes('W') ? weekly(period) : monthly(period));
    }
    trees.forEach(([hours, name, enamel], index) => {
      const threshold = hours * 3600;
      if (ledger.total < threshold) return;
      const date = ledger.total === ledger.sum ? ledger.timeline.find(([, sec]) => sec >= threshold)[0] : '';
      add({family:'hours', id:'hours-' + hours, hours, won:true, title:name, enamel, tile:68 + index, date});
    });
    for (const card of earnedSecrets(ledger)) add(card);
    const awards = Object.values(groups).filter(group => group.length).map(items => {
      items.sort((a, b) => a.date.localeCompare(b.date));
      // Keep the latest award summary alongside the full chronological collection.
      const last = items[items.length - 1];
      return {...last, title:last.title.split(' · ')[0], count:items.length, items};
    });
    const daily = ledger.rows.map(([date, sec]) => ({date:date.replace(/-/g, ''), sec}));
    return {daily, awards};
  };

  function render(direction = 0) {
    const card = cards[active];
    banner.dataset.medalFamily = card.family;
    button.dataset.weekly = card.won ? 'earned' : card.fraction != null ? 'pending' : 'unknown';
    button.dataset.mystery = String(!!card.mystery);
    const ratingLabel = card.level == null ? '' : '，' + card.level + ' 星';
    button.setAttribute('aria-label', dots[active].getAttribute('aria-label') + ratingLabel + '，打开阅读勋章');
    document.getElementById('weeklyName').textContent = card.title;
    document.getElementById('weeklyHint').textContent = card.hint;
    document.getElementById('weeklyStamp').textContent = card.stamp || '';
    const rating = document.getElementById('mbRating');
    rating.textContent = card.level == null ? '' : '★'.repeat(card.level) + '☆'.repeat(4 - card.level);
    const track = button.querySelector('.weekly-track');
    track.hidden = card.fraction == null;
    document.getElementById('weeklyFill').style.width = (100 * (card.fraction || 0)) + '%';
    const gems = document.getElementById('mbGems');
    gems.textContent = '';
    for (let i = 0; i < (card.slots || 0); i++) {
      const gem = document.createElement('i');
      if (i < card.gems) gem.className = 'lit';
      gems.append(gem);
    }
    coin.style.setProperty('--enamel', card.enamel || '#303368');
    const tile = card.tile || 0;
    coin.style.setProperty('--motif', (tile % 14 * 100 / 13) + '% ' + (Math.floor(tile / 14) * 100 / 9) + '%');
    document.getElementById('mbDots').hidden = cards.length < 2;
    dots.forEach((dot, i) => dot.setAttribute('aria-pressed', String(i === active)));
    syncClaimVisuals();
    if (direction && !reduced.matches && content.animate) {
      content.getAnimations?.().forEach(a => a.cancel());
      content.animate([{transform:'translateX(' + direction * 32 + 'px)', opacity:.25},
        {transform:'translateX(0)', opacity:1}], {duration:260, easing:'cubic-bezier(.2,.75,.28,1)'});
    }
  }

  function update() {
    const stats = S.readingStats;
    syncUnclaimed(stats);
    if (banner.hidden) {
      syncClaimVisuals();
      return;
    }
    if (lastStats !== stats) {
      lastStats = stats;
      if (!stats?.ok || !validDay(civilDay(stats.today)) || (stats.daily && !Array.isArray(stats.daily))) cards = [blank];
      else {
        const ledger = readingLedger(stats);
        const week = weekly(ledger), month = monthly(ledger);
        if (stats.format === 'v1' && !ledger.rows.length) {
          for (const card of [week, month]) {
            card.hint = '查看勋章馆';
            delete card.fraction;
            delete card.level;
          }
        }
        cards = [week, month, cumulative(ledger), latestSecret(ledger)];
      }
    }
    if (!manual || active >= cards.length) {
      if (unclaimed.length > 0) {
        const idx = cards.findIndex(c => c.family === unclaimed[0].family);
        if (idx >= 0) active = idx;
      } else {
        const [week, month, , secret] = cards;
        const today = civilDay(stats?.today);
        if (secret?.fresh) active = 3;
        else if (!week.won || week.date === today) active = 0;
        else active = month.done ? 2 : 1;
      }
    }
    render();
  }
  function select(index, direction) {
    if (cards.length < 2 || button.disabled) return;
    manual = true;
    active = (index + cards.length) % cards.length;
    render(direction);
  }
  dots.forEach((dot, i) => dot.onclick = () => select(i, Math.sign(i - active)));
  banner.addEventListener('keydown', event => {
    if (!['ArrowLeft','ArrowRight'].includes(event.key)) return;
    event.preventDefault();
    const step = event.key === 'ArrowLeft' ? -1 : 1;
    select(active + step, step);
    if (event.target !== button) dots[active].focus({preventScroll:true});
  });
  // Trackpads send a burst of wheel events, including inertia. Count a
  // deliberate horizontal gesture once and leave vertical page scroll alone.
  let lastWheel = -Infinity, distance = 0, switched = false;
  banner.addEventListener('wheel', e => {
    if (e.ctrlKey || Math.abs(e.deltaX) <= Math.abs(e.deltaY) * 1.25 || cards.length < 2) return;
    e.preventDefault();
    if (e.timeStamp - lastWheel > 160) {
      distance = 0;
      switched = false;
    }
    lastWheel = e.timeStamp;
    distance += e.deltaX * (e.deltaMode === 0 ? 1 : 16);
    if (!switched && Math.abs(distance) >= 34) {
      switched = true;
      const step = Math.sign(distance);
      select(active + step, step);
    }
  }, {passive:false});
  // Let the browser decide whether a small drift is still a tap.
  const swipeDistance = 30;
  let drag, suppressTap = false;
  button.onpointerdown = e => {
    if (!e.isPrimary || e.button !== 0 || button.disabled) return;
    suppressTap = false;
    drag = {id:e.pointerId, x:e.clientX, y:e.clientY};
    button.setPointerCapture(e.pointerId);
  };
  button.onpointermove = e => {
    if (drag?.id !== e.pointerId) return;
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
    if (Math.abs(dx) <= 8 || Math.abs(dx) <= Math.abs(dy)) return;
    if (Math.abs(dx) >= swipeDistance) suppressTap = true;
    if (!reduced.matches) content.style.transform = 'translateX(' + Math.max(-36, Math.min(36, dx * .32)) + 'px)';
  };
  button.onpointerup = button.onpointercancel = button.onlostpointercapture = e => {
    if (drag?.id !== e.pointerId) return;
    const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
    drag = null;
    content.style.transform = '';
    if (e.type !== 'pointerup' || Math.abs(dy) >= swipeDistance) suppressTap = true;
    if (e.type !== 'pointerup' || Math.abs(dx) < swipeDistance || Math.abs(dx) < Math.abs(dy) * 1.25) return;
    suppressTap = true;
    const step = dx < 0 ? 1 : -1;
    select(active + step, step);
  };
  button.onclick = e => {
    if (suppressTap && e.detail) return;
    if (unclaimed.length > 0 && banner.classList.contains('is-unclaimed')) {
      openReadingMedals(cards[active], unclaimed.slice());
    } else {
      openReadingMedals(cards[active]);
    }
  };
  shortcut.onclick = () => {
    if (unclaimed.length > 0) openReadingMedals(null, unclaimed.slice());
    else openReadingMedals();
  };
  new MutationObserver(update).observe(document.getElementById('stWeek'), {childList:true});
  const status = document.getElementById('view0');
  new MutationObserver(() => {
    if (!status.classList.contains('is-active')) manual = false;
    else update();
  }).observe(status, {attributes:true, attributeFilter:['class']});
  update();

  let cssReady;
  function ensureMedalStyles() {
    if (!cssReady)
      cssReady = new Promise((resolve, reject) => {
        const link = document.createElement('link');
        link.rel = 'stylesheet';
        link.href = '/assets/reading-medals.css';
        link.onload = resolve;
        link.onerror = () => {
          link.remove();
          cssReady = null;
          reject(Error('勋章样式未加载'));
        };
        document.head.append(link);
      });
    return cssReady;
  }
  async function openReadingMedals(target, pendingAwards) {
    const entry = launcher.entry;
    if (!S.authenticated || entry.disabled) return;
    entry.disabled = true;
    entry.setAttribute('aria-busy', 'true');
    try {
      const [medals] = await Promise.all([import('/assets/reading-medals.js'), ensureMedalStyles()]);
      if (S.authenticated && S.tab === 0) {
        if (Array.isArray(pendingAwards) && pendingAwards.length && typeof medals.openMedalClaim === 'function') {
          await medals.openMedalClaim(launcher, pendingAwards, {
            onClaim: markClaimed,
            onOpenGallery: (galTarget) => medals.openMedals(launcher, galTarget),
          });
        } else {
          await medals.openMedals(launcher, target);
        }
      }
    } catch (error) {
      console.error(error);
      toast('勋章加载失败，请重试', 'err');
    } finally {
      entry.disabled = false;
      entry.removeAttribute('aria-busy');
    }
  }
})();
