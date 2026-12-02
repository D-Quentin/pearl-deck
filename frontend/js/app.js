(() => {
  'use strict';

  const appState = {
    isAdmin: false,
    config: null,
    poolPresets: [],
    tuningPresets: [],
    oyster: null,
    telemetry: null,
    pool: null,
    tuner: null,
    logs: [],
    activeTab: 'dashboard',
    logFilter: '',
    hoverIdx: null,
  };

  const tabTitles = {
    dashboard: 'Dashboard',
    gpu: 'GPU & Tuning',
    pool: 'Pool & Wallet',
    console: 'Console & Settings',
  };

  const $ = (id) => document.getElementById(id);

  function goApi() {
    return window.go && window.go.main && window.go.main.App;
  }

  function showToast(msg, type = 'info') {
    const stack = $('toastStack');
    const el = document.createElement('div');
    el.className = `toast ${type}`;
    el.textContent = msg;
    stack.appendChild(el);
    setTimeout(() => {
      el.style.opacity = '0';
      el.style.transition = 'opacity 0.2s ease';
      setTimeout(() => el.remove(), 220);
    }, 3200);
  }

  function formatUptime(secs) {
    if (!secs || secs < 0) return '00:00:00';
    const h = Math.floor(secs / 3600);
    const m = Math.floor((secs % 3600) / 60);
    const s = secs % 60;
    return [h, m, s].map((v) => String(v).padStart(2, '0')).join(':');
  }

  function formatHashrate(hs) {
    if (!hs || hs <= 0) return '0.00 H/s';
    const units = ['H/s', 'KH/s', 'MH/s', 'GH/s', 'TH/s', 'PH/s', 'EH/s'];
    let idx = 0;
    let val = hs;
    while (val >= 1000 && idx < units.length - 1) {
      val /= 1000;
      idx++;
    }
    return `${val.toFixed(2)} ${units[idx]}`;
  }

  function formatTimeShort(unixSec) {
    if (!unixSec) return '';
    return new Date(unixSec * 1000).toLocaleTimeString([], {
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  }

  function switchTab(tabId) {
    appState.activeTab = tabId;
    document.querySelectorAll('.nav-item').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.tab === tabId);
    });
    document.querySelectorAll('.tab-view').forEach((sec) => {
      sec.classList.toggle('active', sec.id === `tab-${tabId}`);
    });
    $('pageTitle').textContent = tabTitles[tabId] || 'PearlDeck';
    if (tabId === 'dashboard') {
      requestAnimationFrame(renderAllCharts);
    }
  }

  // ---------- HiDPI Synchronized Canvas Chart Engine ----------

  function niceStep(range, targetTicks) {
    const rough = range / Math.max(1, targetTicks);
    const mag = Math.pow(10, Math.floor(Math.log10(Math.max(rough, 1e-6))));
    const norm = rough / mag;
    let step;
    if (norm <= 1) step = 1;
    else if (norm <= 2) step = 2;
    else if (norm <= 2.5) step = 2.5;
    else if (norm <= 5) step = 5;
    else step = 10;
    return step * mag;
  }

  function computeScale(values, opts) {
    const nonZeroMax = values.length ? Math.max(...values) : 0;
    const rawMin = values.length ? Math.min(...values) : 0;

    let minVal = opts.fixedMin !== undefined ? opts.fixedMin : rawMin;
    let maxVal = Math.max(nonZeroMax, opts.minCeiling || 10);
    if (opts.includeRef && opts.refValue > 0 && maxVal < opts.refValue * 1.15) {
      maxVal = opts.refValue * 1.15;
    }

    if (opts.fixedMin === undefined) {
      minVal = Math.max(0, Math.floor((rawMin - 5) / 10) * 10);
    }
    const step = niceStep(Math.max(maxVal - minVal, opts.minSpan || 0.05), 4);
    const niceMin = Math.floor(minVal / step) * step;
    let niceMax = Math.ceil((maxVal * 1.06) / step) * step;
    if (niceMax <= niceMin) niceMax = niceMin + step * 4;

    const ticks = [];
    for (let v = niceMin; v <= niceMax + step * 0.001; v += step) {
      ticks.push(Math.round(v * 1000) / 1000);
    }
    return { min: niceMin, max: niceMax, ticks };
  }

  // Fritsch-Carlson monotone cubic spline for smooth, overshoot-free curves.
  function traceMonotonePath(ctx, pts) {
    const n = pts.length;
    if (n === 0) return;
    ctx.moveTo(pts[0].x, pts[0].y);
    if (n === 1) return;
    if (n === 2) {
      ctx.lineTo(pts[1].x, pts[1].y);
      return;
    }

    const dx = new Array(n - 1);
    const dy = new Array(n - 1);
    const slope = new Array(n - 1);
    for (let i = 0; i < n - 1; i++) {
      dx[i] = pts[i + 1].x - pts[i].x;
      dy[i] = pts[i + 1].y - pts[i].y;
      slope[i] = dx[i] !== 0 ? dy[i] / dx[i] : 0;
    }

    const m = new Array(n);
    m[0] = slope[0];
    m[n - 1] = slope[n - 2];
    for (let i = 1; i < n - 1; i++) {
      if (slope[i - 1] * slope[i] <= 0) {
        m[i] = 0;
      } else {
        m[i] = (slope[i - 1] + slope[i]) / 2;
      }
    }

    for (let i = 0; i < n - 1; i++) {
      if (slope[i] === 0) {
        m[i] = 0;
        m[i + 1] = 0;
      } else {
        const a = m[i] / slope[i];
        const b = m[i + 1] / slope[i];
        const h = Math.hypot(a, b);
        if (h > 3) {
          const t = 3 / h;
          m[i] = t * a * slope[i];
          m[i + 1] = t * b * slope[i];
        }
      }
    }

    for (let i = 0; i < n - 1; i++) {
      const h = dx[i] / 3;
      const cp1x = pts[i].x + h;
      const cp1y = pts[i].y + m[i] * h;
      const cp2x = pts[i + 1].x - h;
      const cp2y = pts[i + 1].y - m[i + 1] * h;
      ctx.bezierCurveTo(cp1x, cp1y, cp2x, cp2y, pts[i + 1].x, pts[i + 1].y);
    }
  }

  function renderMetricCanvas(canvasId, tipId, history, spec) {
    const canvas = $(canvasId);
    const tip = $(tipId);
    if (!canvas) return;
    const wrap = canvas.parentElement;
    const rect = wrap.getBoundingClientRect();
    if (rect.width < 20 || rect.height < 20) return;

    const dpr = Math.min(window.devicePixelRatio || 1, 2.5);
    const W = rect.width;
    const H = rect.height;
    const targetW = Math.round(W * dpr);
    const targetH = Math.round(H * dpr);
    if (canvas.width !== targetW || canvas.height !== targetH) {
      canvas.width = targetW;
      canvas.height = targetH;
    }

    const ctx = canvas.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);

    const padL = 38;
    const padR = 12;
    const padT = 12;
    const padB = 22;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const getVal = (pt) => (spec.getValue ? spec.getValue(pt) : Number(pt[spec.key] || 0));
    const values = history.map(getVal);
    const scale = computeScale(values, spec);
    const span = Math.max(1e-6, scale.max - scale.min);
    const yOf = (val) => padT + plotH - ((val - scale.min) / span) * plotH;

    // Horizontal grid & Y labels
    ctx.font = '10px "Cascadia Mono", Consolas, monospace';
    ctx.textAlign = 'right';
    ctx.textBaseline = 'middle';
    for (const tick of scale.ticks) {
      const y = Math.round(yOf(tick)) + 0.5;
      if (y < padT - 2 || y > padT + plotH + 2) continue;
      ctx.beginPath();
      ctx.strokeStyle = '#1b202c';
      ctx.lineWidth = 1;
      ctx.setLineDash([2, 3]);
      ctx.moveTo(padL, y);
      ctx.lineTo(W - padR, y);
      ctx.stroke();
      ctx.setLineDash([]);

      ctx.fillStyle = '#5a6378';
      ctx.fillText(spec.formatTick(tick), padL - 6, y);
    }

    // Optional reference line (e.g., 68W power ceiling or thermal cap)
    if (spec.refValue > 0 && spec.refValue >= scale.min && spec.refValue <= scale.max) {
      const ry = Math.round(yOf(spec.refValue)) + 0.5;
      ctx.beginPath();
      ctx.strokeStyle = spec.refColor || 'rgba(245, 158, 11, 0.45)';
      ctx.lineWidth = 1;
      ctx.setLineDash([4, 4]);
      ctx.moveTo(padL, ry);
      ctx.lineTo(W - padR, ry);
      ctx.stroke();
      ctx.setLineDash([]);

      if (spec.refLabel) {
        ctx.font = '9.5px "Cascadia Mono", Consolas, monospace';
        ctx.textAlign = 'right';
        ctx.textBaseline = 'bottom';
        ctx.fillStyle = spec.refLabelColor || '#94a3b8';
        ctx.fillText(spec.refLabel, W - padR - 2, ry - 3);
      }
    }

    if (history.length < 2) {
      ctx.font = '11.5px "Segoe UI", sans-serif';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      ctx.fillStyle = '#5a6378';
      ctx.fillText('Sampling live data...', padL + plotW / 2, padT + plotH / 2);
      tip.classList.add('hidden');
      return;
    }

    const pts = history.map((pt, i) => {
      const v = getVal(pt);
      return {
        x: padL + (i / (history.length - 1)) * plotW,
        y: yOf(v),
        v,
        ts: pt.ts,
      };
    });

    // Subtle vertical fill under monotone curve
    ctx.save();
    ctx.beginPath();
    traceMonotonePath(ctx, pts);
    ctx.lineTo(pts[pts.length - 1].x, padT + plotH);
    ctx.lineTo(pts[0].x, padT + plotH);
    ctx.closePath();
    const grad = ctx.createLinearGradient(0, padT, 0, padT + plotH);
    grad.addColorStop(0, spec.fillTop);
    grad.addColorStop(1, 'rgba(14, 17, 23, 0)');
    ctx.fillStyle = grad;
    ctx.fill();
    ctx.restore();

    // Main curve stroke
    ctx.save();
    ctx.beginPath();
    traceMonotonePath(ctx, pts);
    ctx.strokeStyle = spec.stroke;
    ctx.lineWidth = 1.8;
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    ctx.stroke();
    ctx.restore();

    // Bottom time labels
    ctx.font = '9.5px "Cascadia Mono", Consolas, monospace';
    ctx.fillStyle = '#5a6378';
    ctx.textBaseline = 'alphabetic';
    ctx.textAlign = 'left';
    ctx.fillText(formatTimeShort(pts[0].ts), padL, H - 5);
    ctx.textAlign = 'right';
    ctx.fillText(formatTimeShort(pts[pts.length - 1].ts), W - padR, H - 5);

    // Active hover crosshair or latest live dot
    const hi = appState.hoverIdx;
    if (hi !== null && hi >= 0 && hi < pts.length) {
      const p = pts[hi];
      ctx.beginPath();
      ctx.strokeStyle = 'rgba(241, 244, 249, 0.25)';
      ctx.lineWidth = 1;
      ctx.moveTo(Math.round(p.x) + 0.5, padT);
      ctx.lineTo(Math.round(p.x) + 0.5, padT + plotH);
      ctx.stroke();

      ctx.beginPath();
      ctx.arc(p.x, p.y, 4, 0, Math.PI * 2);
      ctx.fillStyle = spec.stroke;
      ctx.fill();
      ctx.lineWidth = 1.8;
      ctx.strokeStyle = '#0e1117';
      ctx.stroke();

      tip.textContent = `${formatTimeShort(p.ts)} · ${p.v.toFixed(spec.decimals)} ${spec.unit}`;
      tip.classList.remove('hidden');
      const tipW = tip.offsetWidth || 120;
      const left = Math.min(W - tipW - 6, Math.max(padL, p.x - tipW / 2));
      const top = Math.max(6, Math.min(padT + plotH - 26, p.y - 28));
      tip.style.left = `${left}px`;
      tip.style.top = `${top}px`;
    } else {
      tip.classList.add('hidden');
      const last = pts[pts.length - 1];
      ctx.beginPath();
      ctx.arc(last.x, last.y, 3.2, 0, Math.PI * 2);
      ctx.fillStyle = spec.stroke;
      ctx.fill();
      ctx.lineWidth = 1.5;
      ctx.strokeStyle = '#0e1117';
      ctx.stroke();
    }

    canvas._plotMeta = { padL, plotW, count: pts.length };
  }

  function renderAllCharts() {
    if (appState.activeTab !== 'dashboard') return;
    const history = (appState.telemetry && appState.telemetry.history) || [];
    const cfg = appState.config || {};
    const targetW = cfg.targetPowerW || 68;
    const tempCap = cfg.tempLimit || 83;

    renderMetricCanvas('canvasHashrate', 'tipHashrate', history, {
      key: 'hashrateTh',
      stroke: '#2dd4bf',
      fillTop: 'rgba(45, 212, 191, 0.18)',
      unit: 'TH/s',
      decimals: 2,
      fixedMin: 0,
      minCeiling: 20,
      formatTick: (v) => (Math.abs(v - Math.round(v)) < 1e-6 ? String(Math.round(v)) : v.toFixed(1)),
    });

    const effVal = (pt) => {
      if (pt.efficiencyThW > 0) return Number(pt.efficiencyThW);
      const hr = Number(pt.hashrateTh || 0);
      const pw = Number(pt.powerW || 0);
      return pw > 0 && hr > 0 ? hr / pw : 0;
    };

    renderMetricCanvas('canvasEfficiency', 'tipEfficiency', history, {
      key: 'efficiencyThW',
      getValue: effVal,
      stroke: '#a78bfa',
      fillTop: 'rgba(167, 139, 250, 0.18)',
      unit: 'TH/W',
      decimals: 3,
      fixedMin: 0,
      minCeiling: 0.6,
      minSpan: 0.1,
      formatTick: (v) => (v === 0 ? '0' : v.toFixed(2).replace(/0$/, '')),
    });

    renderMetricCanvas('canvasTemp', 'tipTemp', history, {
      key: 'tempC',
      stroke: '#f59e0b',
      fillTop: 'rgba(245, 158, 11, 0.16)',
      unit: '°C',
      decimals: 0,
      fixedMin: 20,
      minCeiling: Math.max(85, tempCap + 5),
      refValue: tempCap,
      refColor: 'rgba(239, 68, 68, 0.45)',
      refLabel: `${tempCap}°C cap`,
      refLabelColor: '#f87171',
      formatTick: (v) => `${Math.round(v)}°`,
    });

    renderMetricCanvas('canvasPower', 'tipPower', history, {
      key: 'powerW',
      stroke: '#60a5fa',
      fillTop: 'rgba(96, 165, 250, 0.18)',
      unit: 'W',
      decimals: 1,
      fixedMin: 0,
      minCeiling: Math.max(80, targetW + 15),
      includeRef: true,
      refValue: targetW,
      refColor: 'rgba(45, 212, 191, 0.5)',
      refLabel: `${Math.round(targetW)}W target`,
      refLabelColor: '#2dd4bf',
      formatTick: (v) => `${Math.round(v)}W`,
    });

    // Update chart footer stats (min / avg / peak)
    if (history.length > 0) {
      const hrs = history.map((p) => Number(p.hashrateTh || 0));
      const activeHrs = hrs.filter((v) => v > 0);
      const hrAvg = activeHrs.length ? activeHrs.reduce((a, b) => a + b, 0) / activeHrs.length : 0;
      const hrPeak = Math.max(...hrs);
      $('statHashAvg').textContent = `${hrAvg.toFixed(1)} TH/s`;
      $('statHashPeak').textContent = `${hrPeak.toFixed(1)} TH/s`;
      const spanMin = Math.max(1, Math.round((history[history.length - 1].ts - history[0].ts) / 60));
      $('statHashSpan').textContent = `${spanMin}m window`;

      const effs = history.map(effVal);
      const activeEffs = effs.filter((v) => v > 0);
      const effAvg = activeEffs.length ? activeEffs.reduce((a, b) => a + b, 0) / activeEffs.length : 0;
      const effPeak = effs.length ? Math.max(...effs) : 0;
      $('statEffAvg').textContent = effAvg > 0 ? `${effAvg.toFixed(3)}` : '--';
      $('statEffPeak').textContent = effPeak > 0 ? `${effPeak.toFixed(3)}` : '--';
      $('statEffSpan').textContent = `${spanMin}m window`;

      const temps = history.map((p) => Number(p.tempC || 0)).filter((v) => v > 0);
      $('statTempMin').textContent = temps.length ? `${Math.min(...temps)}°C` : '--';
      $('statTempPeak').textContent = temps.length ? `${Math.max(...temps)}°C` : '--';
      $('statTempLimit').textContent = `Cap ${tempCap}°C`;

      const pwrs = history.map((p) => Number(p.powerW || 0)).filter((v) => v > 0);
      const pAvg = pwrs.length ? pwrs.reduce((a, b) => a + b, 0) / pwrs.length : 0;
      const pPeak = pwrs.length ? Math.max(...pwrs) : 0;
      $('statPowerAvg').textContent = pwrs.length ? `${pAvg.toFixed(1)}W` : '--';
      $('statPowerPeak').textContent = pwrs.length ? `${pPeak.toFixed(1)}W` : '--';
    }
  }

  function wireChartHoverSync() {
    document.querySelectorAll('.canvas-wrap').forEach((wrap) => {
      const canvas = wrap.querySelector('canvas');
      wrap.addEventListener('mousemove', (e) => {
        const meta = canvas._plotMeta;
        if (!meta || meta.count < 2) {
          appState.hoverIdx = null;
          return;
        }
        const rect = wrap.getBoundingClientRect();
        const x = e.clientX - rect.left;
        const t = Math.max(0, Math.min(1, (x - meta.padL) / Math.max(1, meta.plotW)));
        const idx = Math.round(t * (meta.count - 1));
        if (appState.hoverIdx !== idx) {
          appState.hoverIdx = idx;
          renderAllCharts();
        }
      });
      wrap.addEventListener('mouseleave', () => {
        if (appState.hoverIdx !== null) {
          appState.hoverIdx = null;
          renderAllCharts();
        }
      });
    });

    const grid = document.querySelector('.charts-grid');
    if (grid && typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(() => requestAnimationFrame(renderAllCharts));
      ro.observe(grid);
    }
  }

  // ---------- UI Renderers ----------

  function renderAdminState() {
    const pill = $('adminBadgeBtn');
    const txt = $('adminBadgeText');
    if (appState.isAdmin) {
      pill.classList.add('is-admin');
      txt.textContent = 'Administrator';
      pill.title = 'Running elevated — NVML clock locking enabled';
    } else {
      pill.classList.remove('is-admin');
      txt.textContent = 'Standard · Elevate';
      pill.title = 'Click to relaunch as Administrator for GPU clock locking';
    }

    const cfg = appState.config;
    const needsAdmin =
      cfg &&
      (cfg.coreClock > 0 ||
        cfg.coreOffset !== 0 ||
        cfg.memClock > 0 ||
        cfg.vddcOffset < 0 ||
        cfg.powerLimit > 0 ||
        cfg.fanSpeed > 0);
    $('adminTuneBanner').classList.toggle('hidden', appState.isAdmin || !needsAdmin);
  }

  function renderPresetDropdowns() {
    $('quickPoolSelect').innerHTML = appState.poolPresets
      .map((p) => `<option value="${p.id}">${p.name}</option>`)
      .join('');

    $('quickTuningSelect').innerHTML = appState.tuningPresets
      .map((t) => `<option value="${t.id}">${t.name}</option>`)
      .join('');
  }

  function renderConfigForms() {
    const cfg = appState.config;
    if (!cfg) return;

    const missingMiner = !cfg.minerPath;
    const missingWallet = !cfg.walletAddress;
    const banner = $('setupBanner');
    if (missingMiner || missingWallet) {
      banner.classList.remove('hidden');
      if (missingMiner && missingWallet) {
        $('setupBannerTitle').textContent = 'Finish initial setup';
        $('setupBannerDesc').textContent = 'Select SRBMiner-MULTI.exe and add your prl1p... address.';
      } else if (missingMiner) {
        $('setupBannerTitle').textContent = 'SRBMiner-MULTI.exe not found';
        $('setupBannerDesc').textContent = 'Locate SRBMiner-MULTI.exe in Console & Settings.';
      } else {
        $('setupBannerTitle').textContent = 'Pearl wallet address missing';
        $('setupBannerDesc').textContent = 'Fetch your prl1p... address from Oyster or paste it in Pool & Wallet.';
      }
    } else {
      banner.classList.add('hidden');
    }

    const tp = appState.tuningPresets.find((t) => t.id === cfg.tuningPresetId);
    $('profilePill').textContent = tp ? tp.name : 'Custom';
    $('chartPowerTargetBadge').textContent = `Target ≤ ${Math.round(cfg.targetPowerW || 68)}W`;
    $('tunerTargetInput').value = Math.round(cfg.targetPowerW || 68);

    $('quickPoolSelect').value = cfg.poolPresetId || 'custom';
    $('quickTuningSelect').value = cfg.tuningPresetId || 'custom';

    // Tuning inputs
    $('tuneMemClock').value = cfg.memClock || 0;
    $('tuneCoreClock').value = cfg.coreClock || 0;
    $('tuneCoreOffset').value = cfg.coreOffset || 0;
    $('tuneVddcOffset').value = cfg.vddcOffset || 0;
    $('tunePowerLimit').value = cfg.powerLimit || 0;
    $('tuneFanSpeed').value = cfg.fanSpeed || 0;
    $('tuneTempLimit').value = cfg.tempLimit || 83;
    $('tuneGpuIds').value = cfg.gpuIds || '';
    $('tuneExtraArgs').value = cfg.extraArgs || '';
    $('tuneResetOc').checked = !!cfg.resetOc;

    // Pool & wallet inputs
    $('walletAddrInput').value = cfg.walletAddress || '';
    $('primaryPoolInput').value = cfg.primaryPool || '';
    $('failoverPoolInput').value = cfg.failoverPool || '';
    $('workerNameInput').value = cfg.workerName || '';
    $('poolPasswordInput').value = cfg.poolPassword || '';
    $('useTlsToggle').checked = !!cfg.useTls;
    $('electricityCostInput').value = cfg.electricityCost ?? 0.2;

    // Settings inputs
    $('minerPathInput').value = cfg.minerPath || '';
    $('apiPortInput').value = cfg.apiPort || 21550;
    $('autoStartToggle').checked = !!cfg.autoStartMining;

    renderPresetCards();
    renderAdminState();
    refreshCommandPreview();
    renderAllCharts();
  }

  function renderPresetCards() {
    const cfg = appState.config || {};

    const tuneGrid = $('tuningPresetGrid');
    tuneGrid.innerHTML = appState.tuningPresets
      .map((t) => {
        const active = cfg.tuningPresetId === t.id ? 'active' : '';
        const badge = t.needsAdmin
          ? `<span class="tag">Admin</span>`
          : `<span class="tag">Standard</span>`;
        const bits = [];
        if (t.coreClock > 0) bits.push(`Core ${t.coreClock}`);
        if (t.coreOffset) bits.push(`${t.coreOffset > 0 ? '+' : ''}${t.coreOffset}`);
        bits.push(`VRAM ${t.memClock > 0 ? t.memClock : 'Stock'}`);
        if (t.vddcOffset < 0) bits.push(`${t.vddcOffset}mV`);
        return `
          <button class="preset-card ${active}" data-tuning-preset="${t.id}">
            <div class="preset-top">
              <span class="preset-name">${t.name}</span>
              ${badge}
            </div>
            <div class="preset-desc">${t.description}</div>
            <div class="preset-meta mono">${bits.join(' · ')}</div>
          </button>`;
      })
      .join('');

    tuneGrid.querySelectorAll('[data-tuning-preset]').forEach((btn) => {
      btn.addEventListener('click', () => applyTuningPreset(btn.dataset.tuningPreset));
    });

    const poolGrid = $('poolPresetGrid');
    poolGrid.innerHTML = appState.poolPresets
      .map((p) => {
        const active = cfg.poolPresetId === p.id ? 'active' : '';
        const feeText = p.feePercent > 0 ? `${p.feePercent}% ${p.payoutScheme}` : p.payoutScheme;
        return `
          <button class="preset-card ${active}" data-pool-preset="${p.id}">
            <div class="preset-top">
              <span class="preset-name">${p.name}</span>
              <span class="tag mono">${feeText}</span>
            </div>
            <div class="preset-desc mono truncate">${p.primaryPool || 'Custom stratum host:port'}</div>
            <div class="preset-meta mono">${p.useTls ? 'TLS' : 'TCP'} · Min ${p.minPayoutPrl} PRL</div>
          </button>`;
      })
      .join('');

    poolGrid.querySelectorAll('[data-pool-preset]').forEach((btn) => {
      btn.addEventListener('click', () => applyPoolPreset(btn.dataset.poolPreset));
    });
  }

  function renderMinerState(status) {
    if (!status) return;
    const state = status.state || 'stopped';
    const pill = $('statusPill');
    pill.className = `status-pill ${state}`;

    const labels = {
      stopped: 'Stopped',
      starting: 'Starting',
      running: 'Mining',
      stopping: 'Stopping',
      error: 'Error',
    };
    $('statusText').textContent = labels[state] || state;
    $('uptimePill').textContent = formatUptime(status.uptimeSecs || 0);

    const toggleBtn = $('toggleMineBtn');
    const toggleLbl = $('toggleMineLabel');
    const toggleIcon = $('toggleMineIcon');
    const restartBtn = $('restartBtn');

    if (state === 'running' || state === 'starting') {
      toggleBtn.classList.remove('btn-primary');
      toggleBtn.classList.add('btn-danger');
      toggleLbl.textContent = 'Stop Mining';
      toggleIcon.innerHTML = '<rect x="5" y="5" width="14" height="14" rx="2"/>';
      restartBtn.disabled = false;
    } else {
      toggleBtn.classList.remove('btn-danger');
      toggleBtn.classList.add('btn-primary');
      toggleLbl.textContent = state === 'stopping' ? 'Stopping...' : 'Start Mining';
      toggleIcon.innerHTML = '<polygon points="6 4 20 12 6 20 6 4"/>';
      restartBtn.disabled = true;
    }
    toggleBtn.disabled = state === 'stopping';
  }

  function renderTelemetry() {
    const tel = appState.telemetry;
    if (!tel) return;

    renderMinerState(tel.minerStatus);

    const hr = tel.hashrateTh || 0;
    const hr1m = tel.hashrate1mTh || hr;
    const temp = tel.tempC || 0;
    const fan = tel.fanPercent || 0;
    const power = tel.powerW || 0;
    const eff = tel.efficiencyThW || (power > 0 && hr > 0 ? hr / power : 0);

    $('topHashrate').textContent = `${hr.toFixed(2)} TH/s`;
    $('topPower').textContent = power > 0 ? `${power.toFixed(0)} W` : '-- W';

    // Chart headers
    $('kpiHashrate').innerHTML = `${hr.toFixed(2)} <span class="unit">TH/s</span>`;
    $('chartHashAvgBadge').textContent = `1m ${hr1m.toFixed(1)}`;
    $('kpiTemp').innerHTML = `${temp > 0 ? temp : '--'} <span class="unit">°C</span>`;
    $('kpiFanBadge').textContent = `Fan ${fan}%`;
    $('kpiPower').innerHTML = `${power > 0 ? power.toFixed(1) : '--'} <span class="unit">W</span>`;
    $('statPowerClocks').textContent =
      tel.coreClockMhz > 0 ? `${tel.coreClockMhz} / ${tel.memClockMhz} MHz` : '-- MHz';

    // Overview strip + Efficiency chart header
    $('kpiEfficiency').innerHTML = `${eff > 0 ? eff.toFixed(3) : '0.000'} <span class="unit">TH/W</span>`;

    const pool = appState.pool;
    const estPrlPerTh = pool ? pool.estPrlPerThDay || 0 : 0;
    const priceUsd = pool ? pool.priceUsd || 0 : 0;
    if (eff > 0 && estPrlPerTh > 0) {
      // PRL per kWh = (TH/s / W) * 1000 W/kW * (PRL / TH / day) / 24 h/day
      const prlPerKwh = eff * 1000 * (estPrlPerTh / 24);
      $('chartEffPrlKwh').textContent = `${prlPerKwh.toFixed(3)} PRL/kWh`;
    } else {
      $('chartEffPrlKwh').textContent = '-- PRL/kWh';
    }
    const elecRate = appState.config ? appState.config.electricityCost || 0 : 0;
    const powerCostDay = (power / 1000) * 24 * elecRate;
    $('dashPowerCost').textContent = power > 0 ? `$${powerCostDay.toFixed(2)}/d` : '--';

    if (estPrlPerTh > 0 && hr > 0) {
      const prlDay = hr * estPrlPerTh;
      const usdDay = prlDay * priceUsd;
      const netDay = usdDay - powerCostDay;
      $('kpiEstDaily').innerHTML = `${prlDay.toFixed(2)} <span class="unit">PRL/d</span>`;
      $('dashNetUsd').textContent =
        priceUsd > 0 ? `${netDay >= 0 ? '+' : '-'}$${Math.abs(netDay).toFixed(2)}/d` : '--';
      $('dashNetUsd').className = netDay >= 0 ? 'positive' : 'danger';
    } else if (estPrlPerTh > 0) {
      $('kpiEstDaily').innerHTML = `${(estPrlPerTh * 100).toFixed(2)} <span class="unit">PRL/100T</span>`;
      $('dashNetUsd').textContent = 'Idle';
      $('dashNetUsd').className = 'muted';
    }

    const acc = tel.acceptedShares || 0;
    const rej = tel.rejectedShares || 0;
    const tot = acc + rej;
    $('kpiAccepted').textContent = acc;
    $('kpiRejected').textContent = rej;
    $('kpiAcceptPct').textContent = tot > 0 ? `${((acc / tot) * 100).toFixed(1)}%` : '100%';
    $('kpiHwErr').textContent = tel.computeErrors || 0;
    $('kpiPoolHost').textContent = tel.poolConnected || appState.config?.primaryPool || 'Not connected';
    $('kpiLatency').textContent =
      tel.poolLatencyMs > 0 ? `${tel.poolLatencyMs} ms` : tel.poolConnected ? 'Online' : '-- ms';
    $('kpiTlsBadge').textContent = appState.config?.useTls ? 'TLS' : 'TCP';

    // Sidebar + GPU tab
    const gpus = tel.gpus || [];
    if (gpus.length > 0) {
      const g0 = gpus[0];
      $('sideGpuName').textContent = g0.name.replace(/^NVIDIA GeForce\s+/i, '');
      $('sideGpuTemp').textContent = `${temp || g0.temperatureC}°C`;
      $('sideGpuPower').textContent = `${(power || g0.powerDrawW).toFixed(0)} W`;
      $('sideGpuVram').textContent = `${(g0.memTotalMiB / 1024).toFixed(0)} GB`;
      $('gpuDriverBadge').textContent = `Driver ${g0.driverVersion}`;

      $('gpuDeviceList').innerHTML = gpus
        .map((g, i) => {
          const livePower = i === 0 && power > 0 ? power : g.powerDrawW;
          const liveTemp = i === 0 && temp > 0 ? temp : g.temperatureC;
          const liveCore = i === 0 && tel.coreClockMhz > 0 ? tel.coreClockMhz : g.coreClockMHz;
          const liveMem = i === 0 && tel.memClockMhz > 0 ? tel.memClockMhz : g.memClockMHz;
          const vramPct = g.memTotalMiB > 0 ? Math.min(100, (g.memUsedMiB / g.memTotalMiB) * 100) : 0;
          return `
            <div class="gpu-item">
              <div class="gpu-item-head">
                <div>
                  <div class="gpu-item-name">GPU ${g.index} · ${g.name}</div>
                  <div class="card-sub mono">PCI ${g.pciBusId} · VRAM ${g.memUsedMiB} / ${g.memTotalMiB} MiB (${vramPct.toFixed(0)}%)</div>
                </div>
                <span class="tag mono">${g.utilizationPct}% Util</span>
              </div>
              <div class="gpu-metrics-row mono">
                <div class="gpu-metric"><span>Temperature</span><strong>${liveTemp}°C</strong></div>
                <div class="gpu-metric"><span>Fan</span><strong>${g.fanPercent}%</strong></div>
                <div class="gpu-metric"><span>Power</span><strong>${livePower.toFixed(1)} / ${g.powerLimitW.toFixed(0)}W</strong></div>
                <div class="gpu-metric"><span>Core</span><strong>${liveCore} MHz</strong></div>
                <div class="gpu-metric"><span>VRAM</span><strong>${liveMem} MHz</strong></div>
                <div class="gpu-metric"><span>Hashrate</span><strong class="accent">${i === 0 ? hr.toFixed(2) + ' TH/s' : '--'}</strong></div>
              </div>
            </div>`;
        })
        .join('');
    } else {
      $('sideGpuName').textContent = 'No NVIDIA GPU';
      $('gpuDeviceList').innerHTML = '<div class="empty-state">No NVIDIA GPU reported by nvidia-smi.</div>';
    }

    renderAllCharts();
  }

  function renderPoolStats() {
    const p = appState.pool;
    if (!p) return;

    $('topPrice').textContent = p.priceUsd > 0 ? `PRL $${p.priceUsd.toFixed(2)}` : 'PRL $--';
    $('kpiPrlPrice').innerHTML = p.priceUsd > 0
      ? `$${p.priceUsd.toFixed(3)} <span class="unit">PRL</span>`
      : `$-- <span class="unit">PRL</span>`;
    $('netPriceUsd').textContent = p.priceUsd > 0 ? `$${p.priceUsd.toFixed(3)}` : '--';
    $('netHeight').textContent = p.networkHeight > 0 ? p.networkHeight.toLocaleString() : '--';
    $('dashNetHeight').textContent = p.networkHeight > 0 ? `#${p.networkHeight.toLocaleString()}` : '#--';
    $('netHashrate').textContent = p.networkHashrate > 0 ? formatHashrate(p.networkHashrate) : '--';
    $('netBlockReward').textContent = p.blockRewardPrl > 0 ? `${p.blockRewardPrl.toFixed(2)} PRL` : '--';
    $('poolHashAndFee').textContent =
      p.poolHashrate > 0 ? `${formatHashrate(p.poolHashrate)} · ${p.poolFeePercent}%` : '--';
    $('poolMinersWorkers').textContent =
      p.poolMiners > 0 ? `${p.poolMiners.toLocaleString()} / ${p.poolWorkers.toLocaleString()}` : '--';
    $('poolEstPerTh').textContent =
      p.estPrlPerThDay > 0 ? `${p.estPrlPerThDay.toFixed(4)} PRL/d` : '--';

    const minPay = p.minPayoutPrl || 1.0;
    const pending = p.pendingBalancePrl || 0;
    const paid = p.paidTotalPrl || 0;
    const pct = Math.min(100, (pending / minPay) * 100);

    $('kpiPendingPrl').innerHTML = `${pending.toFixed(4)} <span class="unit">PRL</span>`;
    $('kpiPayoutBar').style.width = `${pct}%`;
    $('kpiPayoutPct').textContent = `${pct.toFixed(1)}% of ${minPay.toFixed(1)} PRL`;
    $('kpiPaidPrl').textContent = paid.toFixed(2);

    $('poolPendingVal').textContent = `${pending.toFixed(4)} PRL`;
    $('poolPaidVal').textContent = `${paid.toFixed(4)} PRL`;
    $('poolAddrRate').textContent = p.addressHashrate > 0 ? formatHashrate(p.addressHashrate) : '0.00 TH/s';
    $('poolPayoutBar').style.width = `${pct}%`;
    $('poolPayoutCaption').textContent = p.addressFound
      ? `${pct.toFixed(1)}% toward ${minPay.toFixed(2)} PRL auto-payout`
      : `Waiting for first accepted share (${minPay.toFixed(2)} PRL min payout)`;

    const updated = p.fetchedAt ? new Date(p.fetchedAt * 1000).toLocaleTimeString() : '--';
    $('poolLastUpdated').textContent = p.error
      ? `Partial update (${p.error})`
      : `${p.provider} · Updated ${updated}`;

    const wBox = $('poolWorkersBox');
    const wList = $('poolWorkersList');
    if (p.workers && p.workers.length > 0) {
      wBox.classList.remove('hidden');
      wList.innerHTML = p.workers
        .map(
          (w) => `
          <div class="worker-row mono">
            <span><span class="${w.online ? 'positive' : 'muted'}">●</span> ${w.name}</span>
            <span>${formatHashrate(w.hashrate)}</span>
          </div>`
        )
        .join('');
    } else {
      wBox.classList.add('hidden');
    }

    renderTelemetry();
  }

  function renderOysterInfo() {
    const oy = appState.oyster;
    if (!oy) return;
    const el = $('oysterStatusText');
    if (!oy.installed) {
      el.textContent = 'Oyster CLI not detected locally.';
    } else if (oy.walletDbExists) {
      const balStr = oy.hasBalance ? ` · Balance: ${oy.balancePrl.toFixed(4)} PRL` : '';
      el.textContent = `Oyster wallet detected${balStr}`;
    } else {
      el.textContent = 'Pearl CLI installed (run oystercli to initialize wallet).';
    }

    const chips = $('oysterAddrChips');
    if (oy.addresses && oy.addresses.length > 0) {
      chips.classList.remove('hidden');
      chips.innerHTML = oy.addresses
        .map(
          (a) =>
            `<button class="addr-chip" data-addr="${a}" title="Use ${a}">${a.slice(0, 14)}…${a.slice(-8)}</button>`
        )
        .join('');
      chips.querySelectorAll('[data-addr]').forEach((b) => {
        b.addEventListener('click', () => {
          $('walletAddrInput').value = b.dataset.addr;
          showToast('Selected Oyster address. Save Pool Settings to apply.', 'success');
        });
      });
    } else {
      chips.classList.add('hidden');
    }
  }

  function renderTuner() {
    const t = appState.tuner;
    if (!t) return;

    const running = !!t.running;
    $('startTunerBtn').classList.toggle('hidden', running);
    $('stopTunerBtn').classList.toggle('hidden', !running);
    $('tunerTargetInput').disabled = running;
    $('tunerPhaseBadge').textContent = t.phase || (running ? 'Running' : 'Ready');

    const hasActivity = running || t.completed || (t.results && t.results.length > 0);
    $('tunerProgressBox').classList.toggle('hidden', !hasActivity);
    if (hasActivity) {
      $('tunerStatusMsg').textContent = t.message || 'Running auto-tuner...';
      const est = Math.max(1, t.estimatedSteps || 9);
      const cur = t.currentStep || 0;
      $('tunerStepCounter').textContent = t.completed
        ? `Done (${(t.results || []).length} tested)`
        : `Step ${cur} / ~${est}`;
      const pct = t.completed ? 100 : Math.min(95, (cur / est) * 100);
      $('tunerProgressBar').style.width = `${pct}%`;
    }

    const results = t.results || [];
    const wrap = $('tunerTableWrap');
    const tbody = $('tunerResultsBody');
    if (results.length > 0) {
      wrap.classList.remove('hidden');
      const statusLabels = {
        winner: '★ WINNER',
        pass: 'PASS',
        'over-power': 'OVER W',
        unstable: 'UNSTABLE',
      };
      tbody.innerHTML = results
        .map((r) => {
          const c = r.candidate || {};
          const offStr = c.coreOffset >= 0 ? `+${c.coreOffset}` : `${c.coreOffset}`;
          const rowClass = r.status === 'winner' ? 'row-winner' : '';
          return `
            <tr class="${rowClass}" title="${r.note || ''}">
              <td>${r.step}</td>
              <td>${c.label || '-'}</td>
              <td>${c.coreClock} / ${offStr} / ${c.memClock} / ${c.vddcOffset}mV</td>
              <td>${r.avgPowerW > 0 ? r.avgPowerW.toFixed(1) + 'W' : '--'}</td>
              <td>${r.p90PowerW > 0 ? r.p90PowerW.toFixed(1) + 'W' : '--'}</td>
              <td class="accent">${r.hashrateTh > 0 ? r.hashrateTh.toFixed(2) + ' TH/s' : '--'}</td>
              <td>${r.efficiencyThW > 0 ? r.efficiencyThW.toFixed(3) : '--'}</td>
              <td>${r.tempC > 0 ? r.tempC + '°C' : '--'}</td>
              <td><span class="status-chip ${r.status}">${statusLabels[r.status] || r.status}</span></td>
            </tr>`;
        })
        .join('');
    } else {
      wrap.classList.add('hidden');
    }
  }

  function renderLogs() {
    const filter = appState.logFilter.trim().toLowerCase();
    const filtered = filter
      ? appState.logs.filter((l) => l.text.toLowerCase().includes(filter))
      : appState.logs;

    const makeRow = (l) => {
      const escaped = l.text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
      return `<div class="log-line ${l.level || 'info'}"><span class="log-ts">${l.timestamp}</span><span class="log-msg">${escaped}</span></div>`;
    };

    const fullBox = $('fullConsole');
    if (filtered.length === 0) {
      fullBox.innerHTML = '<div class="console-empty">No matching console output.</div>';
    } else {
      fullBox.innerHTML = filtered.map(makeRow).join('');
      if ($('autoScrollCheck').checked) fullBox.scrollTop = fullBox.scrollHeight;
    }

    const miniBox = $('miniConsole');
    const tail = appState.logs.slice(-8);
    if (tail.length === 0) {
      miniBox.innerHTML = '<div class="console-empty">Miner is idle. Click Start Mining to begin.</div>';
    } else {
      miniBox.innerHTML = tail.map(makeRow).join('');
      miniBox.scrollTop = miniBox.scrollHeight;
    }
  }

  async function refreshCommandPreview() {
    const api = goApi();
    if (!api || !appState.config) return;
    try {
      const cmd = await api.GetCommandPreview(appState.config);
      $('cmdPreviewBox').textContent = cmd || 'Set a pool and wallet address to generate the command.';
    } catch (_) {}
  }

  // ---------- Actions ----------

  function gatherConfigFromUI() {
    return {
      ...appState.config,
      minerPath: $('minerPathInput').value.trim(),
      apiPort: parseInt($('apiPortInput').value, 10) || 21550,
      autoStartMining: $('autoStartToggle').checked,
      targetPowerW: parseFloat($('tunerTargetInput').value) || 68,

      walletAddress: $('walletAddrInput').value.trim(),
      primaryPool: $('primaryPoolInput').value.trim(),
      failoverPool: $('failoverPoolInput').value.trim(),
      workerName: $('workerNameInput').value.trim(),
      poolPassword: $('poolPasswordInput').value.trim(),
      useTls: $('useTlsToggle').checked,
      electricityCost: parseFloat($('electricityCostInput').value) || 0,

      memClock: parseInt($('tuneMemClock').value, 10) || 0,
      coreClock: parseInt($('tuneCoreClock').value, 10) || 0,
      coreOffset: parseInt($('tuneCoreOffset').value, 10) || 0,
      vddcOffset: parseInt($('tuneVddcOffset').value, 10) || 0,
      powerLimit: parseInt($('tunePowerLimit').value, 10) || 0,
      fanSpeed: parseInt($('tuneFanSpeed').value, 10) || 0,
      tempLimit: parseInt($('tuneTempLimit').value, 10) || 0,
      gpuIds: $('tuneGpuIds').value.trim(),
      extraArgs: $('tuneExtraArgs').value.trim(),
      resetOc: $('tuneResetOc').checked,
    };
  }

  async function saveCurrentConfig(restartAfter = false) {
    const api = goApi();
    if (!api) return;
    // Backend NormalizePresets() preserves matching built-in preset IDs automatically.
    const cfg = gatherConfigFromUI();
    try {
      appState.config = await api.SaveConfig(cfg);
      renderConfigForms();
      if (restartAfter) {
        await api.RestartMining();
        showToast('Saved and restarted miner.', 'success');
      } else {
        showToast('Settings saved.', 'success');
      }
    } catch (err) {
      showToast(`Save failed: ${err}`, 'error');
    }
  }

  async function applyPoolPreset(presetId) {
    const api = goApi();
    if (!api) return;
    try {
      appState.config = await api.ApplyPoolPreset(presetId);
      renderConfigForms();
      showToast('Pool preset applied.', 'success');
    } catch (err) {
      showToast(`Pool preset error: ${err}`, 'error');
    }
  }

  async function applyTuningPreset(presetId) {
    const api = goApi();
    if (!api) return;
    try {
      appState.config = await api.ApplyTuningPreset(presetId);
      renderConfigForms();
      const preset = appState.tuningPresets.find((t) => t.id === presetId);
      const isRunning = appState.telemetry?.minerStatus?.state === 'running';
      if (preset && preset.needsAdmin && !appState.isAdmin) {
        showToast('Profile loaded — relaunch as Administrator for NVML clock locks.', 'info');
      } else if (isRunning) {
        showToast(`Loaded "${preset ? preset.name : presetId}" — click Apply & Restart to activate.`, 'success');
      } else {
        showToast(`Profile set to ${preset ? preset.name : presetId}.`, 'success');
      }
    } catch (err) {
      showToast(`Tuning preset error: ${err}`, 'error');
    }
  }

  async function toggleMining() {
    const api = goApi();
    if (!api) return;
    const st = appState.telemetry?.minerStatus?.state || 'stopped';
    try {
      if (st === 'running' || st === 'starting') {
        await api.StopMining();
        showToast('Mining stopped.', 'info');
      } else {
        await api.StartMining();
        showToast('Mining started.', 'success');
      }
    } catch (err) {
      showToast(`Miner error: ${err}`, 'error');
    }
  }

  async function relaunchAsAdmin() {
    const api = goApi();
    if (!api || appState.isAdmin) return;
    try {
      await api.RelaunchAsAdmin();
    } catch (err) {
      showToast(`Elevation failed: ${err}`, 'error');
    }
  }

  function wireEvents() {
    document.querySelectorAll('.nav-item').forEach((btn) => {
      btn.addEventListener('click', () => switchTab(btn.dataset.tab));
    });

    $('toggleMineBtn').addEventListener('click', toggleMining);
    $('restartBtn').addEventListener('click', async () => {
      try {
        await goApi().RestartMining();
        showToast('Miner restarted.', 'success');
      } catch (err) {
        showToast(`Restart failed: ${err}`, 'error');
      }
    });

    $('setupBannerAction').addEventListener('click', () => {
      if (!appState.config?.minerPath) switchTab('console');
      else switchTab('pool');
    });

    $('expandConsoleBtn').addEventListener('click', () => switchTab('console'));
    $('adminBadgeBtn').addEventListener('click', relaunchAsAdmin);
    $('relaunchAdminBtn').addEventListener('click', relaunchAsAdmin);

    wireChartHoverSync();

    // Quick selectors
    $('quickPoolSelect').addEventListener('change', (e) => applyPoolPreset(e.target.value));
    $('quickTuningSelect').addEventListener('change', (e) => applyTuningPreset(e.target.value));

    const openPool = () => goApi().OpenPoolDashboard();
    $('kpiOpenPoolBtn').addEventListener('click', openPool);
    $('quickOpenPoolBtn').addEventListener('click', openPool);
    $('openPoolDashBtn').addEventListener('click', openPool);

    const openOyster = async () => {
      try {
        await goApi().OpenOysterCLI();
      } catch (err) {
        showToast(`Could not open oystercli: ${err}`, 'error');
      }
    };
    $('quickOpenOysterBtn').addEventListener('click', openOyster);
    $('openOysterCliBtn').addEventListener('click', openOyster);

    const exportBat = async () => {
      try {
        const dest = await goApi().ExportBatchScript();
        showToast(`Synced ${dest}`, 'success');
      } catch (err) {
        showToast(`Export failed: ${err}`, 'error');
      }
    };
    $('quickSyncBatBtn').addEventListener('click', exportBat);
    $('exportBatBtn').addEventListener('click', exportBat);

    // Auto-tuner & Reset Clocks
    document.querySelectorAll('[data-target-w]').forEach((btn) => {
      btn.addEventListener('click', () => {
        $('tunerTargetInput').value = btn.dataset.targetW;
      });
    });

    $('startTunerBtn').addEventListener('click', async () => {
      const targetW = parseFloat($('tunerTargetInput').value) || 68;
      if (!appState.isAdmin) {
        showToast('Administrator privileges required — click "Relaunch as Admin" first.', 'error');
        $('adminTuneBanner').classList.remove('hidden');
        return;
      }
      try {
        await goApi().StartAutoTune(targetW);
        showToast(`Live Auto-Tuner started (target ≤ ${targetW}W).`, 'success');
      } catch (err) {
        showToast(`Auto-Tuner error: ${err}`, 'error');
      }
    });

    $('stopTunerBtn').addEventListener('click', async () => {
      await goApi().StopAutoTune();
      showToast('Stopping Auto-Tuner...', 'info');
    });

    $('resetClocksBtn').addEventListener('click', async () => {
      try {
        await goApi().ResetGPUClocks();
        showToast('GPU core & memory clocks reset to factory defaults.', 'success');
      } catch (err) {
        showToast(`Reset failed: ${err}`, 'error');
      }
    });

    // Tuning save — preserves matching built-in preset ID!
    $('applyPresetRestartBtn').addEventListener('click', () => saveCurrentConfig(true));
    $('saveTuningBtn').addEventListener('click', () => saveCurrentConfig(false));
    $('saveRestartTuningBtn').addEventListener('click', () => saveCurrentConfig(true));

    // Pool save
    $('savePoolBtn').addEventListener('click', () => saveCurrentConfig(false));
    $('saveRestartPoolBtn').addEventListener('click', () => saveCurrentConfig(true));
    $('refreshPoolBtn').addEventListener('click', async () => {
      showToast('Refreshing pool stats...', 'info');
      try {
        appState.pool = await goApi().RefreshPoolStats();
        renderPoolStats();
        showToast('Pool stats updated.', 'success');
      } catch (err) {
        showToast(`Pool refresh failed: ${err}`, 'error');
      }
    });

    // Wallet actions
    $('copyWalletBtn').addEventListener('click', async () => {
      const val = $('walletAddrInput').value.trim();
      if (!val) return;
      await navigator.clipboard.writeText(val);
      showToast('Wallet address copied.', 'success');
    });

    $('fetchOysterBtn').addEventListener('click', async () => {
      const btn = $('fetchOysterBtn');
      btn.disabled = true;
      btn.textContent = 'Querying...';
      try {
        const info = await goApi().FetchOysterWallet();
        appState.oyster = info;
        renderOysterInfo();
        if (info.addresses && info.addresses.length > 0) {
          $('walletAddrInput').value = info.addresses[0];
          await saveCurrentConfig(false);
          showToast(info.message || 'Loaded address from Oyster.', 'success');
        } else {
          showToast('No addresses found in Oyster wallet.', 'info');
        }
      } catch (err) {
        showToast(`Oyster lookup failed: ${err}`, 'error');
      } finally {
        btn.disabled = false;
        btn.textContent = 'Fetch from Oyster';
      }
    });

    // Console & Settings
    $('logFilterInput').addEventListener('input', (e) => {
      appState.logFilter = e.target.value;
      renderLogs();
    });
    $('clearLogsBtn').addEventListener('click', async () => {
      await goApi().ClearLogs();
      appState.logs = [];
      renderLogs();
    });
    $('copyLogsBtn').addEventListener('click', async () => {
      const text = appState.logs.map((l) => `[${l.timestamp}] ${l.text}`).join('\n');
      await navigator.clipboard.writeText(text);
      showToast('Console logs copied.', 'success');
    });
    $('copyCmdBtn').addEventListener('click', async () => {
      const txt = $('cmdPreviewBox').textContent;
      if (txt) {
        await navigator.clipboard.writeText(txt);
        showToast('Launch command copied.', 'success');
      }
    });
    $('browseMinerBtn').addEventListener('click', async () => {
      try {
        const picked = await goApi().BrowseMinerExecutable();
        if (picked) {
          $('minerPathInput').value = picked;
          await saveCurrentConfig(false);
        }
      } catch (err) {
        showToast(`File picker error: ${err}`, 'error');
      }
    });
    $('saveSettingsBtn').addEventListener('click', () => saveCurrentConfig(false));
    $('openMinerFolderBtn').addEventListener('click', async () => {
      try {
        await goApi().OpenMinerFolder();
      } catch (err) {
        showToast(`Could not open folder: ${err}`, 'error');
      }
    });
  }

  function subscribeBackendEvents() {
    if (!window.runtime || !window.runtime.EventsOn) return;

    window.runtime.EventsOn('miner:log', (entry) => {
      appState.logs.push(entry);
      if (appState.logs.length > 500) appState.logs.shift();
      renderLogs();
    });

    window.runtime.EventsOn('miner:state', (status) => {
      if (!appState.telemetry) appState.telemetry = {};
      appState.telemetry.minerStatus = status;
      renderMinerState(status);
    });

    window.runtime.EventsOn('telemetry:update', (snap) => {
      appState.telemetry = snap;
      renderTelemetry();
    });

    window.runtime.EventsOn('pool:update', (snap) => {
      appState.pool = snap;
      renderPoolStats();
    });

    window.runtime.EventsOn('wallet:discovered', (info) => {
      appState.oyster = info;
      renderOysterInfo();
      showToast('Auto-detected Pearl address from Oyster wallet.', 'success');
    });

    window.runtime.EventsOn('config:updated', (cfg) => {
      appState.config = cfg;
      renderConfigForms();
    });

    window.runtime.EventsOn('tuner:update', (snap) => {
      appState.tuner = snap;
      renderTuner();
      if (snap.completed && snap.winner) {
        showToast(
          `Applied winner: ${snap.winner.hashrateTh.toFixed(2)} TH/s @ ${snap.winner.avgPowerW.toFixed(1)}W`,
          'success'
        );
      }
    });
  }

  async function init() {
    wireEvents();

    for (let i = 0; i < 30 && !goApi(); i++) {
      await new Promise((r) => setTimeout(r, 50));
    }

    const api = goApi();
    if (!api) {
      showToast('Wails Go bridge unavailable.', 'error');
      return;
    }

    subscribeBackendEvents();

    try {
      const boot = await api.GetBootstrap();
      appState.isAdmin = !!boot.isAdmin;
      appState.config = boot.config;
      appState.poolPresets = boot.poolPresets || [];
      appState.tuningPresets = boot.tuningPresets || [];
      appState.oyster = boot.oyster;
      appState.telemetry = boot.telemetry;
      appState.pool = boot.pool;
      appState.tuner = boot.tuner;
      appState.logs = boot.logs || [];

      $('appVersionBadge').textContent = `v${boot.appVersion || '1.3.0'}`;
      renderPresetDropdowns();
      renderConfigForms();
      renderOysterInfo();
      renderTelemetry();
      renderPoolStats();
      renderTuner();
      renderLogs();
    } catch (err) {
      showToast(`Bootstrap error: ${err}`, 'error');
    }
  }

  document.addEventListener('DOMContentLoaded', init);
})();
