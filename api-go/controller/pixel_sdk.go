package controller

// pixelSDKSource 是 /pixel.js 返回的 JS SDK 源码。
//
// 设计目标:
//   - 极小 (~1.5KB 压缩后),在 <head> 同步加载也无感
//   - 自动从 URL 捕获 nx_cid → 写入 cookie + localStorage(双写冗余)
//   - sendBeacon 优先,失败降级 fetch → 再降级 img
//   - 命令队列设计(像 Meta Pixel / GA4):init 前的 track 也会按顺序补发
//
// 暴露全局 nx(),用法:
//
//	nx('init','px_token_xxx')
//	nx('track','Purchase',{ value: 99, currency: 'USD', transaction_id: 'ORDER_123' })
const pixelSDKSource = `/*! Pixel SDK v1 */
(function(){
  if (window.__nxLoaded) return; window.__nxLoaded = 1;
  var existing = window.nx, queue = (existing && existing.q) || [];
  var cfg = { token: '', endpoint: '' };

  function base() {
    if (cfg.endpoint) return cfg.endpoint;
    var s = document.currentScript || (function(){ var a = document.getElementsByTagName('script'); return a[a.length-1]; })();
    try {
      if (s && s.src) {
        var u = new URL(s.src, location.href);
        return u.protocol + '//' + u.host;
      }
    } catch(e) {}
    return '';
  }

  function getCookie(name) {
    try {
      var m = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'));
      return m ? decodeURIComponent(m[1]) : '';
    } catch(e) { return ''; }
  }

  function setCookie(name, value, days) {
    try {
      var d = new Date(); d.setTime(d.getTime() + days*86400000);
      document.cookie = name + '=' + encodeURIComponent(value) +
                        ';expires=' + d.toUTCString() +
                        ';path=/;SameSite=Lax';
    } catch(e) {}
  }

  function getClickID() {
    var v = getCookie('nx_cid');
    if (v) return v;
    try { return localStorage.getItem('nx_cid') || ''; } catch(e) { return ''; }
  }

  function captureFromURL() {
    try {
      var q = new URLSearchParams(location.search);
      var cid = q.get('nx_cid');
      if (cid) {
        setCookie('nx_cid', cid, 30);
        try { localStorage.setItem('nx_cid', cid); } catch(e) {}
      }
    } catch(e) {}
  }

  function tz() {
    try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch(e) { return ''; }
  }

  // 主动采集浏览器高熵 Client Hints (突破 Android Chrome 110+ UA 冻结获取真实手机型号与系统版本) + DPR (辅助 iOS 机型推断)
  var chCache = null;
  var chReady = null;
  function loadClientHints() {
    if (chReady) return chReady;
    var baseInfo = {};
    try { if (window.devicePixelRatio) baseInfo.dpr = Math.round(window.devicePixelRatio * 100) / 100; } catch(e) {}
    try {
      var uad = navigator.userAgentData;
      if (uad && typeof uad.getHighEntropyValues === 'function') {
        chReady = uad.getHighEntropyValues(['model', 'platform', 'platformVersion', 'architecture']).then(function(v) {
          if (v && v.model) baseInfo.model = String(v.model);
          if (v && v.platform) baseInfo.platform = String(v.platform);
          if (v && v.platformVersion) baseInfo.os_version = String(v.platformVersion);
          if (v && v.architecture) baseInfo.arch = String(v.architecture);
          chCache = baseInfo;
          return baseInfo;
        }).catch(function() { chCache = baseInfo; return baseInfo; });
        return chReady;
      }
    } catch(e) {}
    chCache = baseInfo;
    chReady = Promise.resolve(baseInfo);
    return chReady;
  }
  loadClientHints();

  function post(url, payload) {
    var body = JSON.stringify(payload);
    try {
      if (navigator.sendBeacon) {
        var blob = new Blob([body], { type: 'application/json' });
        if (navigator.sendBeacon(url, blob)) return true;
      }
    } catch(e) {}
    try {
      fetch(url, {
        method: 'POST', mode: 'cors', credentials: 'omit', keepalive: true,
        headers: { 'Content-Type': 'application/json' }, body: body
      });
      return true;
    } catch(e) {}
    return false;
  }

  function gif(url) {
    try { (new Image()).src = url; } catch(e) {}
  }

  function dispatch(event, props, ch) {
    if (!cfg.token) return;
    var ep = base();
    var payload = {
      event: event || 'PageView',
      click_id: getClickID(),
      page_url: location.href,
      page_title: document.title || '',
      referer: document.referrer || '',
      screen_width: screen && screen.width || 0,
      screen_height: screen && screen.height || 0,
      language: navigator.language || '',
      timezone: tz()
    };
    var meta = {};
    var hasMeta = false;
    if (ch) {
      for (var ck in ch) if (ch[ck] !== '' && ch[ck] != null) { meta[ck] = ch[ck]; hasMeta = true; }
    }
    if (props) {
      if (typeof props.value === 'number') payload.value = props.value;
      if (props.currency) payload.currency = props.currency;
      if (props.transaction_id) payload.transaction_id = props.transaction_id;
      var reserved = { value: 1, currency: 1, transaction_id: 1 };
      for (var k in props) if (!reserved[k]) { meta[k] = props[k]; hasMeta = true; }
    }
    if (hasMeta) payload.meta = meta;
    var url = ep + '/api/c/' + cfg.token;
    if (!post(url, payload)) {
      var g = ep + '/p/' + cfg.token + '.gif?event=' + encodeURIComponent(payload.event);
      if (payload.transaction_id) g += '&tid=' + encodeURIComponent(payload.transaction_id);
      if (typeof payload.value === 'number') g += '&value=' + payload.value;
      if (payload.click_id) g += '&cid=' + encodeURIComponent(payload.click_id);
      gif(g);
    }
  }

  function send(event, props) {
    if (!cfg.token) return;
    if (chCache) { dispatch(event, props, chCache); return; }
    var sent = false;
    var timer = setTimeout(function() { if (!sent) { sent = true; dispatch(event, props, chCache); } }, 120);
    loadClientHints().then(function(ch) {
      if (!sent) { sent = true; clearTimeout(timer); dispatch(event, props, ch); }
    });
  }

  function handle(args) {
    var cmd = args[0];
    if (cmd === 'init') {
      cfg.token = args[1] || '';
      if (args[2]) cfg.endpoint = args[2];
      captureFromURL();
    } else if (cmd === 'track') {
      send(args[1], args[2]);
    } else if (cmd === 'config') {
      if (args[1] && args[1].endpoint) cfg.endpoint = args[1].endpoint;
    }
  }

  var nx = function() { handle(arguments); };
  nx.q = [];
  window.nx = nx;

  // 回放队列(SDK 加载前已入队的命令)
  for (var i = 0; i < queue.length; i++) handle(queue[i]);
})();
`
