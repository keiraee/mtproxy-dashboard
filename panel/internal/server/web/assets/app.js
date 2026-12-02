/* mtproxy-dashboard 面板前端：主题切换 + toast + 复制 */
(function () {
  'use strict';

  // 主题：localStorage 持久化，默认跟随系统
  var KEY = 'mtpdash-theme';
  function applyTheme(t) {
    document.documentElement.setAttribute('data-theme', t);
  }
  var saved = localStorage.getItem(KEY);
  if (!saved) {
    saved = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }
  applyTheme(saved);
  var btn = document.querySelector('.theme-toggle');
  if (btn) {
    btn.addEventListener('click', function () {
      var cur = document.documentElement.getAttribute('data-theme') === 'dark' ? 'light' : 'dark';
      applyTheme(cur);
      localStorage.setItem(KEY, cur);
    });
  }

  // toast
  var toastTimer = null;
  window.toast = function (msg, isErr) {
    var el = document.getElementById('toast');
    if (!el) return;
    el.textContent = msg;
    el.style.background = isErr ? 'var(--live)' : '';
    el.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.classList.remove('show'); }, 2200);
  };

  // 复制（clipboard API + execMessage 兜底）
  window.copyText = function (text, label) {
    function done() { toast((label || '内容') + ' 已复制'); }
    function fail() {
      // http 环境下 clipboard API 不可用，退化到 execCommand
      var ta = document.createElement('textarea');
      ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0';
      document.body.appendChild(ta); ta.select();
      try { document.execCommand('copy'); done(); } catch (e) { toast('复制失败，请手动选择', true); }
      document.body.removeChild(ta);
    }
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(done, fail);
    } else { fail(); }
  };

  // 字节数人性化
  window.fmtBytes = function (n) {
    if (n == null || isNaN(n)) return '—';
    var units = ['B', 'KB', 'MB', 'GB', 'TB'];
    var i = 0; var v = n;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return v.toFixed(i === 0 ? 0 : 1) + ' ' + units[i];
  };
})();
