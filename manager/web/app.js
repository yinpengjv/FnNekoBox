/* FnNekoBox (fnnekobox) — Web panel logic */
(function () {
  'use strict';

  const BASE = location.pathname.replace(/\/ui(\/.*)?$/, '').replace(/\/+$/, '');
  const API = BASE + '/api';

  const state = {
    page: 'dashboard',
    status: null,
    settings: null,
    nodes: [],
    subs: [],
    proxies: null,
    delays: {},          // name -> {delay, ts, testing}
    groupTag: 'proxy',
    autoTag: 'auto',
    search: '',
    sort: 'default',
    testingAll: false,
    testDone: 0,
    testTotal: 0,
    formFilled: false,
    logLast: 0,
    logLines: [],
    busy: false,
    loadError: '',
    traffic: null,
    services: null,
    svcTimer: null,
    lastCorePid: 0,
    dlgMode: 'first',
  };

  // ---------- disclaimer text ----------
  const DISCLAIMER_INTRO = '在使用 <b class="dl-brand">FnNekoBox</b>（以下简称「本软件」）前，请仔细阅读并充分理解本声明。点击「同意」或继续使用本软件，表示你已阅读并理解以下全部内容；如不想继续，可点击「退出」或直接卸载本软件。本声明会随软件更新而调整，更新后的版本自你再次打开本软件时生效。';
  const DISCLAIMER_SECTIONS = [
    { t: '软件性质', ps: [
      '本软件是基于 sing-box 内核的开源网络代理客户端，仅提供配置管理、规则分流与流量转发等本地工具功能。',
      '本软件自身不提供任何代理服务器、节点、订阅、机场或网络接入服务，也不与任何此类服务的提供者存在合作、代理或担保关系。',
      '本软件是一个通用工具，不针对也不适用于任何特定用途。你自行决定是否使用、如何使用，以及由此产生的全部后果。',
    ] },
    { t: '使用说明', ps: [
      '任何基于本软件开展的商业活动，包括付费分发、捆绑销售或作为商业服务的组成部分，均与本软件的开发者无关，开发者不为其提供背书、支持或担保。',
      '你须自行遵守所在国家或地区的法律法规，因违法使用本软件产生的后果由你自行承担。',
    ] },
    { t: '用户责任', ps: [
      '你应自行确认使用本软件在你所在国家或地区是否合法，并对使用本软件的全部行为及其后果独立承担法律责任。',
      '你导入的订阅、节点与配置由你自行选择和判断，其来源是否合法、内容是否安全、服务是否稳定，均由你与相关提供者自行负责。',
      '你应妥善保管订阅链接、凭据与本机配置，避免在公开场合泄露或被他人利用。',
    ] },
    { t: '第三方内容', ps: [
      '订阅链接、配置文件、规则集、脚本、外部资源及外部链接均由第三方提供，开发者无法也不会对其合法性、准确性、安全性和可用性进行审查或担保。',
      '因使用第三方内容导致的数据泄露、财产损失、账号封禁或其他任何损失，由你与第三方自行解决，开发者不承担任何责任。',
    ] },
    { t: '无担保声明', ps: [
      '本软件按「现状」和「可用」的原则提供，不附带任何明示或默认的担保，包括但不限于适销性、特定用途适用性、不侵权以及持续可用、无错误、无安全漏洞的担保。',
      '开发者不保证本软件能满足你的需求，也不保证本软件的运行不会中断或不会出现错误。本软件随时可能因内核升级、系统兼容、依赖变化等原因调整或停止维护。',
    ] },
    { t: '责任限制', ps: [
      '在适用法律允许的最大范围内，开发者及所有贡献者均不对因使用或无法使用本软件而产生的任何直接、间接、偶然、特殊、惩罚性或后果性损失承担责任，包括但不限于数据丢失、设备损坏、网络异常、业务中断、利润损失或因超出本声明引起的任何法律纠纷，即使已被告知发生此类损害的可能性。',
    ] },
    { t: '数据收集与隐私', ps: [
      '本软件不会收集或上传你的订阅地址、节点信息、配置内容、访问的网站、连接记录、流量内容和日志，这些数据仅保存在你的设备本地，开发者无法获取。',
      '本软件只会在你使用相应功能时访问外部网络，例如更新订阅时访问你提供的订阅地址，以及在你开启内核后检测常用站点连通性时访问对应站点。除此之外不会主动连接任何服务器。',
      '本软件在所有平台上均未采集任何数据统计或崩溃上报服务。',
    ] },
    { t: '开源软件与许可', ps: [
      '本软件以 GPL-3.0 许可协议开源发布，许可全文见随包附带的 LICENSE 文件；修改版源代码托管于 <a href="https://github.com/yinpengjv/FnNekoBox" target="_blank" rel="noopener">github.com/yinpengjv/FnNekoBox</a>。',
      '本免责声明不限制、也不替代 GPL-3.0 授予你的任何权利；如本声明与 GPL-3.0 存在冲突，以 GPL-3.0 为准。',
      '本软件使用 <a href="https://github.com/SagerNet/sing-box" target="_blank" rel="noopener">sing-box</a>（GPL-3.0）作为代理内核，并参考 <a href="https://github.com/MatsuriDayo/NekoBoxForAndroid" target="_blank" rel="noopener">NekoBox for Android</a>（GPL-3.0）的协议实现；相关版权与许可声明见随包附带的 THIRD-PARTY-NOTICES.md。',
      '本软件不捆绑 Node.js、Docker 等外部运行时，代理内核与管理服务均为本包内的原生可执行文件。',
    ] },
    { t: '修改版与二次分发', ps: [
      '基于本软件修改或分发的版本所产生的任何问题，与原作者无关。',
      '你自行修改、编译或重新分发本软件（含改名、换图标、裁剪功能后二次打包）所产生的任何功能异常、数据损失、安全问题或法律纠纷，均由你自行解决，原作者不承担任何责任，也不对任何衍生版本提供支持或担保。',
    ] },
    { t: '免责声明的更新', ps: [
      '本声明可能随功能变化或法律要求更新。更新后的版本自你在其生效后再次打开本软件时适用，继续使用即视为接受更新后的声明。',
      '若你不同意本声明的任何内容，请点击「退出」并卸载本软件，停止使用。',
    ] },
  ];

  const SVC_BASE = [
    { id: 'google', name: 'Google', badge: 'G' },
    { id: 'github', name: 'GitHub', badge: 'GH' },
    { id: 'youtube', name: 'YouTube', badge: 'YT' },
    { id: 'chatgpt', name: 'ChatGPT', badge: 'AI' },
  ];

  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  const PAGE_META = {
    dashboard: ['仪表盘', 'FnNekoBox · sing-box 内核 · 飞牛 fnOS 版'],
    nodes: ['节点', '管理导入的节点：测速、切换当前出口'],
    subs: ['订阅', '导入订阅链接或节点内容，自动换算为 sing-box 出站'],
    settings: ['设置', '代理端口、TUN 全局模式与路由方式'],
    logs: ['日志', '内核与管理服务的实时输出（最近 600 行）'],
  };

  // ---------- utils ----------
  function toast(msg, type) {
    const el = document.createElement('div');
    el.className = 'toast' + (type ? ' ' + type : '');
    el.textContent = msg;
    $('toastWrap').appendChild(el);
    setTimeout(() => {
      el.style.transition = 'opacity .25s, transform .25s';
      el.style.opacity = '0';
      el.style.transform = 'translateY(8px)';
      setTimeout(() => el.remove(), 260);
    }, type === 'err' ? 5200 : 3200);
  }

  async function api(path, opts) {
    const res = await fetch(API + path, Object.assign({ headers: { 'Content-Type': 'application/json' } }, opts || {}));
    let data = null;
    const text = await res.text();
    try { data = text ? JSON.parse(text) : null; } catch (e) { data = null; }
    if (!res.ok || (data && data.ok === false)) {
      const msg = (data && data.error) || ('请求失败 HTTP ' + res.status);
      throw new Error(msg);
    }
    return data;
  }

  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' B';
    const units = ['KB', 'MB', 'GB', 'TB'];
    let i = -1;
    do { n /= 1024; i++; } while (n >= 1024 && i < units.length - 1);
    return n.toFixed(n >= 100 ? 0 : 1) + ' ' + units[i];
  }

  function fmtTraffic(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' B';
    const gb = n / 1073741824;
    if (gb >= 1) return gb.toFixed(2) + ' GB';
    const mb = n / 1048576;
    if (mb >= 1) return mb.toFixed(2) + ' MB';
    return (n / 1024).toFixed(1) + ' KB';
  }

  function fmtRate(bps) {
    bps = Math.max(0, Number(bps) || 0);
    if (bps < 1024) return { num: bps.toFixed(0), unit: 'B/s' };
    if (bps < 1048576) return { num: (bps / 1024).toFixed(bps < 10240 ? 1 : 0), unit: 'KB/s' };
    return { num: (bps / 1048576).toFixed(2), unit: 'MB/s' };
  }

  function fmtRateStr(bps) {
    const r = fmtRate(bps);
    return r.num + ' ' + r.unit;
  }

  function fmtDuration(sec) {
    sec = Math.max(0, Math.floor(Number(sec) || 0));
    const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60;
    if (d > 0) return d + ' 天 ' + h + ' 小时';
    if (h > 0) return h + ' 小时 ' + m + ' 分';
    if (m > 0) return m + ' 分 ' + s + ' 秒';
    return s + ' 秒';
  }

  function fmtTime(ts) {
    if (!ts) return '—';
    const d = new Date(ts * 1000);
    const p = (x) => String(x).padStart(2, '0');
    return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
  }

  function relTime(ts) {
    if (!ts) return '从未更新';
    const diff = Math.max(0, Math.floor(Date.now() / 1000 - ts));
    if (diff < 60) return '刚刚';
    if (diff < 3600) return Math.floor(diff / 60) + ' 分钟前';
    if (diff < 86400) return Math.floor(diff / 3600) + ' 小时前';
    return Math.floor(diff / 86400) + ' 天前';
  }

  function typeLabel(t) {
    t = String(t || '').toLowerCase();
    const map = { shadowsocks: 'SS', vmess: 'VMess', vless: 'VLESS', trojan: 'Trojan', hysteria2: 'HY2', hysteria: 'HY', tuic: 'TUIC', socks: 'SOCKS', http: 'HTTP', anytls: 'AnyTLS', wireguard: 'WG', ssh: 'SSH' };
    return map[t] || t.toUpperCase();
  }

  function badgeClass(t) {
    t = String(t || '').toLowerCase();
    if (t === 'shadowsocks') return 'ss';
    if (t === 'hysteria2') return 'hy2';
    if (t === 'vmess' || t === 'socks') return 'ws';
    return t;
  }

  function fmtDelay(d) {
    if (d === undefined || d === null || d === 0) return null;
    if (d < 0) return null;
    return d;
  }

  // ---------- navigation ----------
  const PAGE_ORDER = ['dashboard', 'nodes', 'subs', 'settings', 'logs'];
  let lastSlideDir = 0;

  function updateNavSlide() {
    const nav = $('nav');
    const slide = $('navSlide');
    const act = nav && nav.querySelector('.nav-item.active');
    if (!nav || !slide || !act) return;
    const nr = nav.getBoundingClientRect();
    const ar = act.getBoundingClientRect();
    slide.style.width = ar.width + 'px';
    slide.style.height = ar.height + 'px';
    slide.style.transform = 'translate(' + (ar.left - nr.left) + 'px,' + (ar.top - nr.top) + 'px)';
    nav.classList.add('has-slide');
  }

  function go(page) {
    if (!PAGE_META[page]) page = 'dashboard';
    const prev = state.page;
    const dir = PAGE_ORDER.indexOf(page) - PAGE_ORDER.indexOf(prev);
    state.page = page;
    document.querySelectorAll('.nav-item').forEach((b) => b.classList.toggle('active', b.dataset.page === page));
    document.querySelectorAll('.page').forEach((p) => {
      const on = p.id === 'page-' + page;
      p.classList.remove('slide-in-right', 'slide-in-left');
      p.classList.toggle('active', on);
      if (on && dir !== 0) {
        void p.offsetWidth; // restart the animation
        p.classList.add(dir > 0 ? 'slide-in-right' : 'slide-in-left');
      }
    });
    lastSlideDir = dir;
    updateNavSlide();
    requestAnimationFrame(updateNavSlide);
    $('pageTitle').textContent = PAGE_META[page][0];
    $('pageSub').textContent = PAGE_META[page][1];
    if (page === 'settings') fillSettingsForm();
    if (page === 'logs') loadLogs(true);
    if (page === 'nodes') renderNodes();
    if (page === 'subs') { renderSubs(); loadSubs().then(renderSubs); }
    if (page === 'dashboard') renderDashboard();
    try { history.replaceState(null, '', '#' + page); } catch (e) {}
  }
  window.go = go;

  document.querySelectorAll('.nav-item').forEach((b) => b.addEventListener('click', () => go(b.dataset.page)));

  // ---------- status ----------
  async function refreshStatus() {
    try {
      const r = await api('/status');
      state.status = r.data;
      state.settings = r.data.settings;
      state.groupTag = r.data.groupTag || 'proxy';
      state.autoTag = r.data.autoTag || 'auto';
      state.loadError = '';
      applyStatus();
      if (state.page === 'dashboard') renderDashboard();
    } catch (e) {
      state.loadError = e.message || String(e);
      $('sideStatus').innerHTML = '<i class="dot off"></i><span>服务不可达</span>';
    }
  }

  function applyStatus() {
    const d = state.status;
    if (!d) return;
    const st = d.status || {};
    const running = !!st.running;
    const pill = $('sideStatus');
    pill.innerHTML = running
      ? '<i class="dot on"></i><span>内核运行中</span>'
      : '<i class="dot off"></i><span>内核已停止</span>';
    $('verText').textContent = 'v' + (d.appVersion || '1.1.4');
    $('coreChip').textContent = d.coreVersion || 'sing-box';
    const mode = (d.settings && d.settings.mode) || 'rule';
    $('modeChip').textContent = mode === 'global' ? '全局模式' : '规则模式';
    $('modeChip').style.display = running ? '' : 'none';

    // hero
    $('heroDot').className = 'state-dot ' + (running ? 'on' : 'off');
    $('radar').classList.toggle('on', running);
    $('heroState').textContent = running ? '内核运行中' : '内核已停止';
    const port = (d.settings && d.settings.mixedPort) || 7890;
    if (running) {
      const sel = currentSelectionText();
      $('heroSub').textContent = '代理端口 ' + port + ' 已就绪 · 当前出口：' + (sel || '—');
    } else {
      $('heroSub').textContent = '点击右侧按钮启动 sing-box 内核，启动后即可使用代理端口。';
    }
    $('heroUptime').textContent = '运行时长 ' + (running ? fmtDuration(st.uptime) : '—');
    $('heroMem').textContent = '内存 ' + (running && st.memBytes ? fmtBytes(st.memBytes) : '—');
    $('heroTun').textContent = d.settings && d.settings.tunEnabled ? 'TUN 已开启' : 'TUN 关闭';

    $('btnToggleIc').textContent = running ? '■' : '▶';
    $('btnToggleTx').textContent = running ? '停止内核' : '启动内核';
    $('btnToggle').classList.toggle('primary', !running);
    $('btnRestart').style.display = running ? '' : 'none';

    const errBox = $('heroErr');
    if (st.lastError && !running) {
      errBox.hidden = false;
      errBox.textContent = '最近一次错误：' + st.lastError;
    } else {
      errBox.hidden = true;
    }
  }

  function selectedGroup() {
    const px = state.proxies && state.proxies.proxies;
    if (!px) return null;
    return px[state.groupTag] || null;
  }

  function autoGroup() {
    const px = state.proxies && state.proxies.proxies;
    if (!px) return null;
    return px[state.autoTag] || null;
  }

  function currentSelectionText() {
    const g = selectedGroup();
    if (!g) return '';
    if (g.now === state.autoTag) {
      const a = autoGroup();
      return '自动选择' + (a && a.now ? ' · ' + a.now : '');
    }
    return g.now || '';
  }

  function selectedIsAuto() {
    const g = selectedGroup();
    return !!(g && g.now === state.autoTag);
  }

  function effectiveNodeName() {
    const g = selectedGroup();
    if (!g) return '';
    if (g.now === state.autoTag) {
      const a = autoGroup();
      return a && a.now ? a.now : '';
    }
    return g.now || '';
  }

  // ---------- clash proxies poll ----------
  async function refreshProxies() {
    const d = state.status;
    if (!d || !d.status || !d.status.running) {
      state.proxies = null;
      return;
    }
    try {
      const r = await api('/clash/proxies');
      state.proxies = r;
      // seed delays from clash history if we don't have a fresher local result
      const px = (r && r.proxies) || {};
      Object.keys(px).forEach((k) => {
        const hist = px[k] && px[k].history;
        if (Array.isArray(hist) && hist.length) {
          const last = hist[hist.length - 1];
          const cur = state.delays[k];
          if (!cur || (!cur.testing && (!cur.ts || Date.now() - cur.ts > 120000))) {
            state.delays[k] = { delay: last.delay || 0, ts: Date.now() - 1000 };
          }
        }
      });
    } catch (e) {
      state.proxies = null;
    }
  }

  // ---------- dashboard: site traffic / live throughput / service checks ----------
  function primarySubscription() {
    const subs = state.subs || [];
    return subs.find((s) => (s.total || 0) > 0) || null;
  }

  function renderSiteCard() {
    const body = $('siteBody');
    const empty = $('siteEmpty');
    if (!body) return;
    const subCount = (state.subs || []).length;
    const nodeCount = (state.status && state.status.nodeCount != null) ? state.status.nodeCount : (state.nodes || []).length;
    if ($('siteCounts')) $('siteCounts').textContent = subCount + ' 订阅 · ' + nodeCount + ' 节点';
    const sub = primarySubscription();
    if (!sub) {
      body.hidden = true;
      empty.hidden = false;
      return;
    }
    body.hidden = false;
    empty.hidden = true;
    const used = (sub.upload || 0) + (sub.download || 0);
    const total = sub.total || 0;
    const left = Math.max(0, total - used);
    const pct = total > 0 ? Math.min(100, Math.round((used / total) * 100)) : 0;
    $('siteName').textContent = sub.name || '订阅';
    $('siteTag').textContent = sub.url ? '远程订阅' : '本地导入';
    const upd = sub.updatedAt ? ('更新于 ' + relTime(sub.updatedAt) + '（' + fmtTime(sub.updatedAt) + '）') : '尚未更新';
    $('siteUpdated').textContent = upd + (sub.lastError ? ' · 上次更新失败' : '');
    $('sitePct').textContent = pct + '%';
    $('siteGB').textContent = fmtTraffic(used) + ' / ' + fmtTraffic(total);
    const bar = $('siteBar');
    bar.style.width = pct + '%';
    bar.className = (pct <= 0 ? 'w0' : '') + (pct >= 95 ? ' full' : (pct >= 75 ? ' warn' : ''));
    $('siteTotal').textContent = fmtTraffic(total);
    $('siteUsed').textContent = fmtTraffic(used);
    $('siteLeft').textContent = fmtTraffic(left);
  }

  const CHART_MIN = 60;

  function drawTrafficChart(canvasId, raw, rgb, active) {
    const cv = $(canvasId);
    if (!cv) return;
    const w = cv.clientWidth || 0;
    const h = 84;
    if (w <= 0) return;
    const dpr = window.devicePixelRatio || 1;
    if (cv.width !== Math.round(w * dpr) || cv.height !== Math.round(h * dpr)) {
      cv.width = Math.round(w * dpr);
      cv.height = Math.round(h * dpr);
    }
    const ctx = cv.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    // baseline grid
    ctx.strokeStyle = 'rgba(15,40,90,.07)';
    ctx.lineWidth = 1;
    ctx.setLineDash([3, 4]);
    for (let g = 1; g <= 2; g++) {
      const gy = Math.round((h - 6) * g / 3) + 0.5;
      ctx.beginPath(); ctx.moveTo(0, gy); ctx.lineTo(w, gy); ctx.stroke();
    }
    ctx.setLineDash([]);

    let data = (raw || []).slice(-CHART_MIN).map((v) => (isFinite(v) && v > 0 ? Number(v) : 0));
    if (!data.length) data = [0];
    // left pad so 60 samples always span the full width
    const padLen = CHART_MIN - data.length;
    const arr = new Array(padLen).fill(null).concat(data);
    let max = 0;
    for (const v of data) if (v > max) max = v;
    if (max <= 0) max = 1;
    max *= 1.18;
    const top = 6, bottom = 6;
    const xAt = (i) => (i / (CHART_MIN - 1)) * w;
    const yAt = (v) => (h - bottom) - (v / max) * (h - bottom - top);

    // build point list for non-null samples
    const pts = [];
    for (let i = 0; i < arr.length; i++) {
      if (arr[i] === null) continue;
      pts.push([xAt(i), yAt(arr[i])]);
    }
    if (!pts.length) return;

    // area fill
    const grad = ctx.createLinearGradient(0, top, 0, h);
    grad.addColorStop(0, 'rgba(' + rgb + ',0.30)');
    grad.addColorStop(1, 'rgba(' + rgb + ',0.02)');
    ctx.beginPath();
    ctx.moveTo(pts[0][0], h - bottom);
    for (let i = 0; i < pts.length; i++) ctx.lineTo(pts[i][0], pts[i][1]);
    ctx.lineTo(pts[pts.length - 1][0], h - bottom);
    ctx.closePath();
    ctx.fillStyle = grad;
    ctx.fill();

    // smooth line (midpoint quadratic)
    const stroke = () => {
      ctx.beginPath();
      ctx.moveTo(pts[0][0], pts[0][1]);
      for (let i = 1; i < pts.length - 1; i++) {
        const mx = (pts[i][0] + pts[i + 1][0]) / 2;
        const my = (pts[i][1] + pts[i + 1][1]) / 2;
        ctx.quadraticCurveTo(pts[i][0], pts[i][1], mx, my);
      }
      const last = pts[pts.length - 1];
      ctx.lineTo(last[0], last[1]);
      ctx.stroke();
    };
    ctx.strokeStyle = 'rgba(' + rgb + ',0.35)';
    ctx.lineWidth = 2;
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    stroke();

    // leading segment slightly darker
    ctx.strokeStyle = active ? 'rgb(' + rgb + ')' : 'rgba(' + rgb + ',0.55)';
    ctx.lineWidth = 2.4;
    ctx.save();
    ctx.beginPath();
    const n = pts.length;
    const from = Math.max(0, n - 2);
    ctx.moveTo(pts[from][0], pts[from][1]);
    for (let i = from + 1; i < n; i++) ctx.lineTo(pts[i][0], pts[i][1]);
    ctx.stroke();
    ctx.restore();

    // live dot at the latest sample
    const last = pts[pts.length - 1];
    ctx.beginPath();
    ctx.arc(last[0] - (last[0] > w - 4 ? 3 : 0), last[1], 3.6, 0, Math.PI * 2);
    ctx.fillStyle = active ? 'rgb(' + rgb + ')' : 'rgba(' + rgb + ',0.5)';
    ctx.fill();
    ctx.beginPath();
    ctx.arc(last[0] - (last[0] > w - 4 ? 3 : 0), last[1], 7, 0, Math.PI * 2);
    ctx.fillStyle = 'rgba(' + rgb + ',0.16)';
    ctx.fill();
  }

  function renderTraffic() {
    if (!$('upRate')) return;
    const t = state.traffic || {};
    const running = !!(t.running);
    const up = fmtRate(t.upRate), down = fmtRate(t.downRate);
    $('upRate').textContent = running ? up.num : '0';
    $('upUnit').textContent = running ? up.unit : 'KB/s';
    $('downRate').textContent = running ? down.num : '0';
    $('downUnit').textContent = running ? down.unit : 'KB/s';
    $('upPeak').textContent = fmtRateStr(running ? t.upPeak : 0);
    $('downPeak').textContent = fmtRateStr(running ? t.downPeak : 0);
    $('upTotal').textContent = running ? fmtTraffic(t.upTotal) : '0 B';
    $('downTotal').textContent = running ? fmtTraffic(t.downTotal) : '0 B';
    $('upHint').textContent = running ? '经代理内核实时统计（本次运行累计）' : '代理未开启，无流量';
    $('downHint').textContent = running ? '经代理内核实时统计（本次运行累计）' : '代理未开启，无流量';
    document.querySelectorAll('.traffic-card').forEach((c, i) => {
      const active = running && ((i === 0 ? t.upRate : t.downRate) || 0) > 0;
      c.classList.toggle('active', active);
    });
    drawTrafficChart('upChart', running ? t.upHistory : [], '245,158,11', running);
    drawTrafficChart('downChart', running ? t.downHistory : [], '47,124,246', running);
  }

  function renderServices() {
    const grid = $('svcGrid');
    if (!grid) return;
    const coreRunning = !!(state.status && state.status.status && state.status.status.running);
    const svc = state.services || {};
    const testing = !!svc.testing;
    const hint = $('svcHint');
    if (!coreRunning) hint.textContent = '未启动';
    else if (testing) hint.textContent = '检测中…';
    else if (svc.testedAt) hint.textContent = relTime(svc.testedAt) + '检测';
    else hint.textContent = '等待检测';
    $('btnSvcTest').disabled = !coreRunning || testing;
    $('btnSvcTest').classList.toggle('spin', testing);

    let items = (svc.results && svc.results.length) ? svc.results : SVC_BASE;
    const html = items.map((it) => {
      let cls = '', st = '未启动', tip = '';
      if (!coreRunning) {
        cls = ''; st = '未启动';
      } else if (testing && !(svc.results && svc.results.length)) {
        cls = 'testing'; st = '检测中…';
      } else if (it.ok) {
        if (it.status && it.status >= 400) { cls = 'warn'; st = '受限 HTTP ' + it.status + ' · ' + (it.latencyMs || 0) + ' ms'; }
        else { cls = 'ok'; st = (it.latencyMs || 0) + ' ms'; }
      } else if (it.id) {
        const isTimeout = /timeout|deadline|超时/i.test(it.error || '');
        cls = 'bad'; st = isTimeout ? '超时' : '不可用';
        tip = it.error || '';
      }
      return '<div class="svc-item ' + cls + '" title="' + esc(tip || (it.name + ' — ' + st)) + '">' +
        '<div class="svc-badge">' + esc(it.badge || '?') + '<i></i></div>' +
        '<div class="svc-meta"><b>' + esc(it.name || '') + '</b><span>' + esc(st) + '</span></div></div>';
    }).join('');
    grid.innerHTML = html;
  }

  async function refreshTraffic() {
    try {
      const r = await api('/traffic');
      state.traffic = r.data || {};
    } catch (e) { /* ignore */ }
    if (state.page === 'dashboard') renderTraffic();
  }

  async function refreshServices() {
    try {
      const r = await api('/services');
      state.services = r.data || {};
    } catch (e) { /* ignore */ }
    if (state.page === 'dashboard') renderServices();
    return state.services;
  }

  function pollServicesUntilDone(delay) {
    clearTimeout(state.svcTimer);
    const loop = async () => {
      const s = await refreshServices();
      if (s && s.testing) {
        state.svcTimer = setTimeout(loop, 1200);
      }
    };
    state.svcTimer = setTimeout(loop, delay || 900);
  }

  async function triggerSvcTest() {
    const coreRunning = !!(state.status && state.status.status && state.status.status.running);
    if (!coreRunning) { toast('请先启动内核', 'err'); return; }
    try {
      state.services = { running: true, testing: true, results: [], testedAt: 0 };
      renderServices();
      await api('/services', { method: 'POST', body: '{}' });
      pollServicesUntilDone(600);
    } catch (e) { toast(e.message, 'err'); }
  }

  // ---------- dashboard render ----------
  function renderDashboard() {
    const d = state.status;
    if (!d) return;
    const settings = d.settings || {};
    const port = settings.mixedPort || 7890;
    $('tipProxy').textContent = 'http://NAS_IP:' + port;
    if ($('aboutVer')) {
      $('aboutVer').textContent = 'v' + (d.appVersion || '1.1.4');
      $('aboutCore').textContent = d.coreVersion || '—';
      $('aboutDir').textContent = d.dataDir || '—';
    }
    if ($('setAboutVer')) {
      $('setAboutVer').textContent = 'v' + (d.appVersion || '1.1.4');
      $('setAboutCore').textContent = d.coreVersion || '—';
      $('setAboutDir').textContent = d.dataDir || '—';
    }
    renderSiteCard();
    renderTraffic();
    renderServices();
  }

  // ---------- nodes ----------
  function delayOf(name) {
    const d = state.delays[name];
    return d || null;
  }

  function renderNodes() {
    const running = !!(state.status && state.status.status && state.status.status.running);
    const nodes = state.nodes || [];
    const total = nodes.length;
    const selected = effectiveNodeName();
    const autoSel = selectedIsAuto();

    // now card
    if (!running) {
      $('nowName').textContent = '内核未运行';
    } else if (selectedIsAuto()) {
      $('nowName').textContent = '自动选择' + (selected ? ' · 当前 ' + selected : '（等待 urltest 结果）');
    } else {
      $('nowName').textContent = selected || '—';
    }
    const autoBtn = $('btnSelectAuto');
    autoBtn.disabled = !running;
    autoBtn.textContent = autoSel ? '✓ 正在使用自动选择' : '使用自动选择';

    // hint
    let hint = '共 ' + total + ' 个节点，点击卡片切换当前出口，点击延迟数字单独测速。';
    if (state.testingAll) hint = '正在测速 ' + state.testDone + ' / ' + state.testTotal + ' …';
    else if (!running) hint = '内核未运行：启动内核后才能测速与切换节点。';
    $('nodeHint').textContent = hint;

    $('btnTestAll').disabled = !running || !total || state.testingAll;

    const kw = state.search.trim().toLowerCase();
    let list = nodes.filter((n) => {
      if (!kw) return true;
      return (n.name + ' ' + n.type + ' ' + n.server + ' ' + n.port).toLowerCase().indexOf(kw) >= 0;
    });

    if (state.sort === 'delay') {
      list = list.slice().sort((a, b) => {
        const da = delayOf(a.name), db = delayOf(b.name);
        const va = da && da.delay > 0 ? da.delay : 999999;
        const vb = db && db.delay > 0 ? db.delay : 999999;
        return va - vb;
      });
    }

    $('nodeEmpty').hidden = total > 0;
    $('nodeGrid').style.display = total > 0 ? '' : 'none';
    $('nowCard').style.display = total > 0 ? '' : 'none';
    $('nodeHint').style.display = total > 0 ? '' : 'none';
    if (!total) { $('nodeGrid').innerHTML = ''; return; }

    let html = '';
    // auto card
    const a = autoGroup();
    const autoDelay = a && a.history && a.history.length ? a.history[a.history.length - 1].delay : 0;
    html += '<div class="node auto' + (autoSel ? ' selected' : '') + '" data-name="' + esc(state.autoTag) + '">' +
      '<div class="node-arrow"></div>' +
      '<div class="node-head"><div class="node-name">⚡ 自动选择</div><span class="badge">AUTO</span></div>' +
      '<div class="node-foot"><span class="node-addr">urltest · 自动挑选延迟最低的节点</span>' +
      '<span class="delay ' + (autoDelay > 0 ? 'mid' : '') + '">' + (autoDelay > 0 ? autoDelay + ' ms' : '自动') + '</span></div></div>';

    for (const n of list) {
      const isSel = !autoSel && selected === n.name;
      const dl = delayOf(n.name);
      let delayCls = '', delayTx = '测速';
      if (dl && dl.testing) { delayCls = 'testing'; delayTx = '测速中'; }
      else if (dl && dl.delay > 0) {
        delayTx = dl.delay + ' ms';
        delayCls = dl.delay < 300 ? 'good' : (dl.delay < 800 ? 'mid' : 'bad');
      } else if (dl && dl.delay < 0) { delayTx = '超时'; delayCls = 'bad'; }
      html += '<div class="node' + (isSel ? ' selected' : '') + '" data-name="' + esc(n.name) + '">' +
        '<div class="node-arrow"></div>' +
        '<div class="node-head"><div class="node-name" title="' + esc(n.name) + '">' + esc(n.name) + '</div>' +
        '<span class="badge ' + esc(badgeClass(n.type)) + '">' + esc(typeLabel(n.type)) + '</span></div>' +
        '<div class="node-foot"><span class="node-addr">' + esc(n.server) + ':' + esc(n.port) + '</span>' +
        '<span class="delay ' + delayCls + '" data-test="' + esc(n.name) + '" title="点击测速">' + esc(delayTx) + '</span></div></div>';
    }
    $('nodeGrid').innerHTML = html;
  }

  async function selectNode(name) {
    if (!state.status || !state.status.status.running) { toast('请先启动内核', 'err'); return; }
    try {
      await api('/select', { method: 'POST', body: JSON.stringify({ name }) });
      toast('已切换到：' + (name === state.autoTag ? '自动选择' : name), 'ok');
      await refreshProxies();
      renderNodes();
      renderDashboard();
    } catch (e) { toast(e.message, 'err'); }
  }

  async function testNode(name) {
    if (!state.status || !state.status.status.running) { toast('请先启动内核', 'err'); return; }
    const cur = state.delays[name];
    if (cur && cur.testing) return;
    state.delays[name] = { delay: 0, ts: Date.now(), testing: true };
    renderNodes();
    const testUrl = (state.settings && state.settings.testUrl) || 'http://www.gstatic.com/generate_204';
    let delay = -1;
    try {
      const r = await api('/delay?name=' + encodeURIComponent(name) + '&timeout=5000&url=' + encodeURIComponent(testUrl));
      if (r && typeof r.delay === 'number' && r.delay > 0) delay = r.delay;
    } catch (e) { delay = -1; }
    state.delays[name] = { delay: delay, ts: Date.now(), testing: false };
    if (state.page === 'nodes') renderNodes();
    if (state.sort === 'delay' && !state.testingAll) renderNodes();
    return delay;
  }

  async function testAll() {
    const running = !!(state.status && state.status.status && state.status.status.running);
    if (!running) { toast('请先启动内核', 'err'); return; }
    const nodes = (state.nodes || []).map((n) => n.name);
    if (!nodes.length) return;
    state.testingAll = true;
    state.testDone = 0;
    state.testTotal = nodes.length;
    renderNodes();
    const queue = nodes.slice();
    const worker = async () => {
      while (queue.length) {
        if (!state.testingAll) return;
        const name = queue.shift();
        await testNode(name);
        state.testDone++;
        if (state.page === 'nodes') renderNodes();
      }
    };
    const workers = [];
    for (let i = 0; i < Math.min(6, nodes.length); i++) workers.push(worker());
    await Promise.all(workers);
    state.testingAll = false;
    if (state.page === 'nodes') renderNodes();
    const okCnt = nodes.filter((n) => state.delays[n] && state.delays[n].delay > 0).length;
    toast('测速完成：' + okCnt + ' 个可用 / 共 ' + nodes.length + ' 个', 'ok');
  }

  // events: nodes
  $('nodeGrid').addEventListener('click', (ev) => {
    const delayEl = ev.target.closest('[data-test]');
    if (delayEl) {
      ev.stopPropagation();
      testNode(delayEl.dataset.test);
      return;
    }
    const card = ev.target.closest('.node');
    if (card && card.dataset.name) selectNode(card.dataset.name);
  });
  $('btnSelectAuto').addEventListener('click', () => selectNode(state.autoTag));
  $('btnTestAll').addEventListener('click', testAll);
  $('nodeSearch').addEventListener('input', (e) => { state.search = e.target.value; renderNodes(); });
  $('nodeSort').addEventListener('change', (e) => { state.sort = e.target.value; renderNodes(); });

  // ---------- subscriptions ----------
  function renderSubs() {
    const subs = state.subs || [];
    $('subEmpty').hidden = subs.length > 0;
    $('subList').innerHTML = subs.map((s) => {
      const used = (s.upload || 0) + (s.download || 0);
      let usage = '';
      if (s.total > 0) {
        const pct = Math.min(100, Math.round((used / s.total) * 100));
        const cls = pct >= 95 ? 'full' : (pct >= 75 ? 'warn' : '');
        let exp = '';
        if (s.expire) {
          const days = Math.floor((s.expire * 1000 - Date.now()) / 86400000);
          exp = days >= 0 ? ' · 剩余 ' + days + ' 天' : ' · 已过期';
        }
        usage = '<div class="usage"><div class="usage-bar"><i class="' + cls + '" style="width:' + pct + '%"></i></div>' +
          '<div class="usage-text"><span>已用 ' + fmtBytes(used) + ' / ' + fmtBytes(s.total) + '（' + pct + '%）</span><span>' + (s.expire ? '到期 ' + fmtTime(s.expire) + exp : '长期有效') + '</span></div></div>';
      }
      return '<div class="card sub-card" data-id="' + esc(s.id) + '">' +
        '<div class="sub-top"><div style="min-width:0">' +
        '<div class="sub-name">' + esc(s.name) + '<span class="sub-count">' + (s.count || 0) + ' 个节点</span></div>' +
        (s.url ? '<div class="sub-url" title="' + esc(s.url) + '">' + esc(s.url) + '</div>' : '<div class="sub-url">手动粘贴导入</div>') +
        '</div></div>' +
        (s.lastError ? '<div class="sub-err">最近一次更新失败：' + esc(s.lastError) + '</div>' : '') +
        usage +
        '<div class="usage-text"><span>更新于 ' + relTime(s.updatedAt) + '（' + fmtTime(s.updatedAt) + '）</span></div>' +
        '<div class="sub-actions">' +
        (s.url ? '<button class="btn small primary" data-act="update">↻ 立即更新</button>' : '') +
        '<button class="btn small danger" data-act="delete">删除</button>' +
        '</div></div>';
    }).join('');
  }

  async function loadSubs() {
    try {
      const r = await api('/subscriptions');
      state.subs = r.data || [];
      if (state.page === 'subs') renderSubs();
      if (state.page === 'dashboard') renderSiteCard();
    } catch (e) { /* ignore */ }
  }

  // fill subscription list once at startup so switching to the tab is instant
  loadSubs();

  $('subList').addEventListener('click', async (ev) => {
    const btn = ev.target.closest('button[data-act]');
    if (!btn) return;
    const card = btn.closest('.sub-card');
    const id = card && card.dataset.id;
    if (!id) return;
    const sub = (state.subs || []).find((s) => s.id === id);
    if (btn.dataset.act === 'delete') {
      if (!confirm('确定删除订阅「' + (sub ? sub.name : '') + '」及其节点？')) return;
      btn.disabled = true;
      try {
        const r = await api('/subscriptions/' + encodeURIComponent(id), { method: 'DELETE' });
        toast('已删除订阅', 'ok');
        if (r.warning) toast(r.warning, 'err');
        await afterSubsChanged();
      } catch (e) { toast(e.message, 'err'); btn.disabled = false; }
    } else if (btn.dataset.act === 'update') {
      btn.disabled = true;
      btn.textContent = '更新中…';
      try {
        const r = await api('/subscriptions/' + encodeURIComponent(id) + '/update', { method: 'POST', body: '{}' });
        toast('已更新：' + r.nodes + ' 个节点' + (r.skipped ? '，跳过 ' + r.skipped + ' 个不支持的节点' : ''), 'ok');
        if (r.warning) toast(r.warning, 'err');
        await afterSubsChanged();
      } catch (e) {
        toast(e.message, 'err');
        await loadSubs();
      }
    }
  });

  async function afterSubsChanged() {
    await loadSubs();
    await refreshStatus();
    await refreshNodes();
    await refreshProxies();
    if (state.page === 'nodes') renderNodes();
    if (state.page === 'dashboard') renderDashboard();
  }

  // add form tabs
  document.querySelectorAll('#addSeg .seg-btn').forEach((b) => b.addEventListener('click', () => {
    document.querySelectorAll('#addSeg .seg-btn').forEach((x) => x.classList.toggle('active', x === b));
    const isUrl = b.dataset.mode === 'url';
    $('addUrlForm').hidden = !isUrl;
    $('addContentForm').hidden = isUrl;
  }));

  async function submitSubscription(payload, btn) {
    const old = btn.textContent;
    btn.disabled = true;
    btn.textContent = '导入中…';
    try {
      const r = await api('/subscriptions', { method: 'POST', body: JSON.stringify(payload) });
      toast('导入成功：' + r.nodes + ' 个节点' + (r.skipped ? '，跳过 ' + r.skipped + ' 个' : ''), 'ok');
      if (r.warning) toast(r.warning, 'err');
      $('subUrl').value = '';
      $('subNameUrl').value = '';
      $('subContent').value = '';
      $('subNameContent').value = '';
      await afterSubsChanged();
    } catch (e) {
      toast(e.message, 'err');
    } finally {
      btn.disabled = false;
      btn.textContent = old;
    }
  }

  $('btnAddUrl').addEventListener('click', () => {
    const url = $('subUrl').value.trim();
    if (!url) { toast('请填写订阅链接', 'err'); return; }
    submitSubscription({ url: url, name: $('subNameUrl').value.trim() }, $('btnAddUrl'));
  });
  $('btnAddContent').addEventListener('click', () => {
    const content = $('subContent').value.trim();
    if (!content) { toast('请粘贴订阅内容或节点链接', 'err'); return; }
    submitSubscription({ content: content, name: $('subNameContent').value.trim() }, $('btnAddContent'));
  });

  // ---------- settings ----------
  function fillSettingsForm() {
    const s = state.settings;
    if (!s) return;
    $('setPort').value = s.mixedPort || 7890;
    $('setLan').checked = !!s.allowLan;
    $('setTun').checked = !!s.tunEnabled;
    $('setMode').value = s.mode || 'rule';
    $('setTestUrl').value = s.testUrl || '';
    $('setAuto').checked = s.autoStart !== false;
    updatePortHint();
    state.formFilled = true;
  }

  function updatePortHint() {
    $('portHint').textContent = $('setLan').checked ? '0.0.0.0' : '127.0.0.1';
  }
  $('setLan').addEventListener('change', updatePortHint);

  $('btnSaveSettings').addEventListener('click', async () => {
    const port = parseInt($('setPort').value, 10);
    if (!port || port < 1 || port > 65535) { toast('端口需在 1-65535 之间', 'err'); return; }
    const payload = {
      mixedPort: port,
      allowLan: $('setLan').checked,
      tunEnabled: $('setTun').checked,
      mode: $('setMode').value,
      testUrl: $('setTestUrl').value.trim(),
      autoStart: $('setAuto').checked,
    };
    const btn = $('btnSaveSettings');
    btn.disabled = true;
    btn.textContent = '保存中…';
    try {
      const r = await api('/settings', { method: 'POST', body: JSON.stringify(payload) });
      state.settings = r.settings;
      $('settingsMsg').textContent = '已保存 ' + new Date().toLocaleTimeString();
      if (r.warning) toast(r.warning, 'err');
      else if (r.running) toast('设置已保存，内核已应用', 'ok');
      else toast('设置已保存，启动内核后生效', 'ok');
      await refreshStatus();
      await refreshProxies();
      if (state.page === 'dashboard') renderDashboard();
      if (state.page === 'nodes') renderNodes();
    } catch (e) {
      toast(e.message, 'err');
    } finally {
      btn.disabled = false;
      btn.textContent = '保存设置';
    }
  });

  $('btnRecheck').addEventListener('click', async () => {
    const msg = $('settingsMsg');
    msg.textContent = '校验中…';
    try {
      await api('/core/check', { method: 'POST', body: '{}' });
      msg.textContent = '配置校验通过';
      toast('配置文件校验通过', 'ok');
    } catch (e) {
      msg.textContent = e.message;
      toast(e.message, 'err');
    }
  });

  // ---------- core controls ----------
  $('btnToggle').addEventListener('click', async () => {
    if (state.busy) return;
    const running = !!(state.status && state.status.status && state.status.status.running);
    state.busy = true;
    const btn = $('btnToggle');
    btn.disabled = true;
    const old = $('btnToggleTx').textContent;
    $('btnToggleTx').textContent = running ? '正在停止…' : '正在启动…';
    try {
      await api('/core/' + (running ? 'stop' : 'start'), { method: 'POST', body: '{}' });
      toast(running ? '内核已停止' : '内核已启动', 'ok');
      await refreshStatus();
      await refreshProxies();
    } catch (e) {
      toast(e.message, 'err');
      await refreshStatus();
    } finally {
      state.busy = false;
      btn.disabled = false;
      $('btnToggleTx').textContent = old;
      applyStatus();
      if (state.page === 'dashboard') renderDashboard();
      if (state.page === 'nodes') renderNodes();
    }
  });

  $('btnRestart').addEventListener('click', async () => {
    if (state.busy) return;
    state.busy = true;
    const btn = $('btnRestart');
    btn.disabled = true;
    btn.textContent = '重启中…';
    try {
      await api('/core/restart', { method: 'POST', body: '{}' });
      toast('内核已重启', 'ok');
      await refreshStatus();
      await refreshProxies();
    } catch (e) {
      toast(e.message, 'err');
      await refreshStatus();
    } finally {
      state.busy = false;
      btn.disabled = false;
      btn.textContent = '↻ 重启';
      if (state.page === 'dashboard') renderDashboard();
      if (state.page === 'nodes') renderNodes();
    }
  });

  // ---------- logs ----------
  function fmtLogLine(e) {
    let t = esc(e.text || '');
    t = t.replace(/^(\d{2}:\d{2}:\d{2})\s/, '<span class="lt">$1</span> ');
    if (/\b(ERROR|FATAL|panic)\b/i.test(e.text || '') || (e.text || '').indexOf('[manager]') === 0 && /失败|错误|exit/.test(e.text || '')) {
      return '<span class="le">' + t + '</span>';
    }
    if (/\bWARN\b/i.test(e.text || '')) return '<span class="lw">' + t + '</span>';
    return t;
  }

  function renderLogs() {
    const view = $('logView');
    if (!state.logLines.length) { view.textContent = '暂无日志'; return; }
    view.innerHTML = state.logLines.map(fmtLogLine).join('\n');
    if ($('logFollow').checked) view.scrollTop = view.scrollHeight;
  }

  async function loadLogs(reset) {
    if (reset) { state.logLast = 0; state.logLines = []; }
    try {
      const r = await api('/logs?after=' + state.logLast);
      const data = r.data || {};
      const lines = data.lines || [];
      if (lines.length) {
        state.logLines = state.logLines.concat(lines);
        if (state.logLines.length > 600) state.logLines = state.logLines.slice(-600);
        state.logLast = data.last || state.logLast;
        if (state.page === 'logs') renderLogs();
      } else if (reset) {
        state.logLast = data.last || state.logLast;
        if (state.page === 'logs') renderLogs();
      }
    } catch (e) { /* ignore */ }
  }
  $('btnLogReload').addEventListener('click', () => loadLogs(true));

  // ---------- global refresh ----------
  async function refreshNodes() {
    try {
      const r = await api('/nodes');
      state.nodes = (r.data && r.data.nodes) || [];
      if (state.page === 'nodes') renderNodes();
    } catch (e) { /* ignore */ }
  }

  async function refreshAll() {
    await refreshStatus();
    await refreshNodes();
    await refreshProxies();
    if (state.page === 'dashboard') renderDashboard();
    if (state.page === 'nodes') renderNodes();
    if (state.page === 'subs') { await loadSubs(); renderSubs(); }
  }

  async function tick() {
    if (document.hidden) return;
    await refreshStatus();
    const st = state.status && state.status.status;
    const running = !!(st && st.running);
    if (running) {
      if (st.pid && st.pid !== state.lastCorePid) {
        // a new core process appeared: the backend starts service checks on its own
        state.lastCorePid = st.pid;
        pollServicesUntilDone(1000);
      }
      await refreshProxies();
    } else {
      state.proxies = null;
      state.lastCorePid = 0;
    }
    if (state.page === 'nodes') {
      // update delay / selection without disturbing test progress
      renderNodes();
    } else if (state.page === 'dashboard') {
      renderDashboard();
      refreshServices();
    }
  }

  // ---------- disclaimer modal ----------
  function renderDisclaimer(mode) {
    const modal = $('disclaimerModal');
    const body = $('dlgBody');
    const foot = $('dlgFoot');
    const close = $('dlgClose');
    $('dlgIntro').innerHTML = DISCLAIMER_INTRO;
    body.innerHTML = DISCLAIMER_SECTIONS.map((s, i) =>
      '<div class="dl-sec"><div class="dl-title"><span class="dl-num">' + (i + 1) + '</span><span>' + esc(s.t) + '</span></div>' +
      s.ps.map((p) => '<p>' + p + '</p>').join('') + '</div>'
    ).join('');
    if (mode === 'first') {
      close.hidden = true;
      foot.innerHTML = '<button class="btn ghost" id="dlgDecline">退出</button><button class="btn primary" id="dlgAgree">同意并继续</button>';
      $('dlgDecline').addEventListener('click', () => {
        modal.hidden = true;
        document.body.style.overflow = '';
        $('exitOverlay').hidden = false;
      });
      $('dlgAgree').addEventListener('click', async () => {
        try {
          await api('/disclaimer/accept', { method: 'POST', body: '{}' });
          if (state.status) state.status.disclaimerAccepted = true;
          modal.hidden = true;
          document.body.style.overflow = '';
          toast('欢迎使用 FnNekoBox', 'ok');
        } catch (e) { toast(e.message, 'err'); }
      });
    } else {
      close.hidden = false;
      foot.innerHTML = '<button class="btn primary" id="dlgKnown">我已知晓</button>';
      $('dlgKnown').addEventListener('click', () => {
        modal.hidden = true;
        document.body.style.overflow = '';
      });
    }
    body.scrollTop = 0;
  }

  function showDisclaimer(mode) {
    state.dlgMode = mode;
    renderDisclaimer(mode);
    $('disclaimerModal').hidden = false;
    document.body.style.overflow = 'hidden';
  }

  $('dlgClose').addEventListener('click', () => {
    $('disclaimerModal').hidden = true;
    document.body.style.overflow = '';
  });
  $('btnShowDisclaimer').addEventListener('click', () => showDisclaimer('view'));
  $('btnExitBack').addEventListener('click', () => {
    $('exitOverlay').hidden = true;
    showDisclaimer('first');
  });
  $('btnSvcTest').addEventListener('click', triggerSvcTest);
  $('btnSiteRefresh').addEventListener('click', async () => {
    const b = $('btnSiteRefresh');
    b.classList.add('spin');
    await loadSubs();
    if (state.page === 'dashboard') renderSiteCard();
    setTimeout(() => b.classList.remove('spin'), 400);
  });

  // ---------- init ----------
  (async function init() {
    const hash = (location.hash || '').replace(/^#/, '');
    await refreshAll();
    if (state.settings) fillSettingsForm();
    go(PAGE_META[hash] ? hash : 'dashboard');
    await refreshTraffic();
    await refreshServices();
    const st0 = state.status && state.status.status;
    if (st0 && st0.running && st0.pid) {
      state.lastCorePid = st0.pid;
      if (state.services && state.services.testing) pollServicesUntilDone(800);
    }
    await loadLogs(true);
    setInterval(tick, 2500);
    setInterval(() => { if (!document.hidden && state.page === 'dashboard') refreshTraffic(); }, 1000);
    window.addEventListener('resize', () => {
      updateNavSlide();
      if (state.page === 'dashboard') renderTraffic();
    });
    setTimeout(updateNavSlide, 120);
    setInterval(() => { if (state.page === 'logs' && !document.hidden) loadLogs(false); }, 1500);
    if (state.status && state.status.disclaimerAccepted === false) showDisclaimer('first');
  })();
})();
