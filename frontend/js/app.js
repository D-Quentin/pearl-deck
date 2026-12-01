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
    chartMetric: 'hashrateTh',
    logFilter: '',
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
      el.style.transform = 'translateY(6px)';
      el.style.transition = 'all 0.2s ease';
      setTimeout(() => el.remove(), 220);
    }, 3400);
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
      renderChart();
    }
  }

  // ---------- Renderers ----------

  function renderAdminState() {
    const pill = $('adminBadgeBtn');
    const txt = $('adminBadgeText');
    if (appState.isAdmin) {
      pill.classList.add('is-admin');
      txt.textContent = 'Administrator';
      pill.title = 'Running elevated — NVML GPU clock locking enabled';
    } else {
      pill.classList.remove('is-admin');
      txt.textContent = 'Standard · Elevate';
      pill.title = 'Click to relaunch as Administrator for GPU clock locking';
    }

    const cfg = appState.config;
    const needsAdmin = cfg && (cfg.coreClock > 0 || cfg.coreOffset !== 0 || cfg.memClock > 0 || cfg.vddcOffset < 0 || cfg.powerLimit > 0 || cfg.fanSpeed > 0);
    $('adminTuneBanner').classList.toggle('hidden', appState.isAdmin || !needsAdmin);
  }

  function renderConfigForms() {
    const cfg = appState.config;
    if (!cfg) return;

    // Setup alert banner
    const missingMiner = !cfg.minerPath;
    const missingWallet = !cfg.walletAddress;
    const banner = $('setupBanner');
    if (missingMiner || missingWallet) {
      banner.classList.remove('hidden');
      if (missingMiner && missingWallet) {
        $('setupBannerTitle').textContent = 'Finish initial setup';
        $('setupBannerDesc').textContent = 'Point PearlDeck to SRBMiner-MULTI.exe and add your prl1p... Oyster address.';
      } else if (missingMiner) {
        $('setupBannerTitle').textContent = 'SRBMiner-MULTI.exe not found';
        $('setupBannerDesc').textContent = 'Select your SRBMiner-MULTI.exe binary in Console & Settings.';
      } else {
        $('setupBannerTitle').textContent = 'Pearl wallet address missing';
        $('setupBannerDesc').textContent = 'Fetch your prl1p... address from Oyster or paste it in Pool & Wallet.';
      }
    } else {
      banner.classList.add('hidden');
    }

    // Active tuning profile badge
    const tp = appState.tuningPresets.find((t) => t.id === cfg.tuningPresetId);
    $('profilePill').textContent = tp ? tp.name.split(' ')[0] : 'Custom';

    // Quick dropdowns
    $('quickPoolSelect').value = cfg.poolPresetID || cfg.poolPresetId || 'custom';
    $('quickTuningSelect').value = cfg.tuningPresetId || 'stock';

    // GPU & Tuning inputs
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

    // Pool & Wallet inputs
    $('walletAddrInput').value = cfg.walletAddress || '';
    $('primaryPoolInput').value = cfg.primaryPool || '';
    $('failoverPoolInput').value = cfg.failoverPool || '';
    $('workerNameInput').value = cfg.workerName || '';
    $('poolPasswordInput').value = cfg.poolPassword || '';
    $('useTlsToggle').checked = !!cfg.useTls;
    $('electricityCostInput').value = cfg.electricityCost ?? 0.20;

    // Settings inputs
    $('minerPathInput').value = cfg.minerPath || '';
    $('apiPortInput').value = cfg.apiPort || 21550;
    $('autoStartToggle').checked = !!cfg.autoStartMining;

    renderPresetCards();
    renderAdminState();
    refreshCommandPreview();
  }

  function renderPresetDropdowns() {
    const qPool = $('quickPoolSelect');
    qPool.innerHTML = appState.poolPresets
      .map((p) => `<option value="${p.id}">${p.name}</option>`)
      .join('');

    const qTune = $('quickTuningSelect');
    qTune.innerHTML = appState.tuningPresets
      .map((t) => `<option value="${t.id}">${t.name}</option>`)
      .join('');
  }

  function renderPresetCards() {
    const cfg = appState.config || {};

    // Tuning presets
    const tuneGrid = $('tuningPresetGrid');
    tuneGrid.innerHTML = appState.tuningPresets
      .map((t) => {
        const active = cfg.tuningPresetId === t.id ? 'active' : '';
        const badge = t.needsAdmin
          ? `<span class="badge">Admin</span>`
          : `<span class="badge badge-aqua">No Admin</span>`;
        const bits = [];
        if (t.coreClock > 0) bits.push(`Core: ${t.coreClock}`);
        bits.push(`VRAM: ${t.memClock > 0 ? t.memClock + ' MHz' : 'Stock'}`);
        if (t.vddcOffset < 0) bits.push(`${t.vddcOffset}mV`);
        return `
          <button class="preset-card ${active}" data-tuning-preset="${t.id}">
            <div class="preset-top">
              <span class="preset-name">${t.Name || t.name}</span>
              ${badge}
            </div>
            <div class="preset-desc">${t.description}</div>
            <div class="preset-meta mono">
              <span>${bits.join(' · ')}</span>
            </div>
          </button>`;
      })
      .join('');

    tuneGrid.querySelectorAll('[data-tuning-preset]').forEach((btn) => {
      btn.addEventListener('click', () => applyTuningPreset(btn.dataset.tuningPreset));
    });

    // Pool presets
    const poolGrid = $('poolPresetGrid');
    poolGrid.innerHTML = appState.poolPresets
      .map((p) => {
        const active = cfg.poolPresetId === p.id ? 'active' : '';
        const feeText = p.feePercent > 0 ? `${p.feePercent}% ${p.payoutScheme}` : p.payoutScheme;
        return `
          <button class="preset-card ${active}" data-pool-preset="${p.id}">
            <div class="preset-top">
              <span class="preset-name">${p.name}</span>
              <span class="badge badge-aqua">${feeText}</span>
            </div>
            <div class="preset-desc mono truncate">${p.primaryPool || 'Enter custom stratum host:port'}</div>
            <div class="preset-meta mono">
              <span>${p.useTls ? 'TLS Encrypted' : 'Plain TCP'}</span>
              <span>Min: ${p.minPayoutPrl} PRL</span>
            </div>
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
      starting: 'Starting...',
      running: 'Mining Live',
      stopping: 'Stopping...',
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
    const hr15m = tel.hashrate15mTh || hr;
    const temp = tel.tempC || 0;
    const fan = tel.fanPercent || 0;
    const power = tel.powerW || 0;
    const eff = tel.efficiencyThW || (power > 0 && hr > 0 ? hr / power : 0);

    // Topbar readout
    $('topHashrate').textContent = `${hr.toFixed(2)} TH/s`;

    // KPI 1: Hashrate & Daily estimate
    $('kpiHashrate').innerHTML = `${hr.toFixed(2)} <span class="unit">TH/s</span>`;
    $('kpiHash1m').textContent = hr1m.toFixed(2);
    $('kpiHash15m').textContent = hr15m.toFixed(2);

    const pool = appState.pool;
    const estPrlPerTh = pool ? pool.estPrlPerThDay || 0 : 0;
    const priceUsd = pool ? pool.priceUsd || 0 : 0;
    const elecRate = appState.config ? appState.config.electricityCost || 0 : 0;

    if (estPrlPerTh > 0 && hr > 0) {
      const prlDay = hr * estPrlPerTh;
      const usdDay = prlDay * priceUsd;
      $('kpiEstDaily').textContent = priceUsd > 0
        ? `~${prlDay.toFixed(2)} PRL ($${usdDay.toFixed(2)})/d`
        : `~${prlDay.toFixed(2)} PRL/day`;
      const powerCostDay = (power / 1000) * 24 * elecRate;
      const netDay = usdDay - powerCostDay;
      $('dashPowerCost').textContent = `$${powerCostDay.toFixed(2)}`;
      $('dashNetUsd').textContent = priceUsd > 0
        ? `${netDay >= 0 ? '+' : '-'}$${Math.abs(netDay).toFixed(2)}`
        : '--';
      $('dashNetUsd').className = `mono ${netDay >= 0 ? 'positive' : 'danger'}`;
    } else if (estPrlPerTh > 0) {
      $('kpiEstDaily').textContent = `${estPrlPerTh.toFixed(4)} PRL / TH / d`;
      $('dashPowerCost').textContent = power > 0 ? `$${((power / 1000) * 24 * elecRate).toFixed(2)}` : '--';
      $('dashNetUsd').textContent = 'Start mining';
      $('dashNetUsd').className = 'mono muted';
    }

    // KPI 2: Thermals & Power
    $('kpiTemp').innerHTML = `${temp > 0 ? temp : '--'} <span class="unit">°C</span>`;
    $('kpiFanBadge').textContent = `Fan ${fan}%`;
    $('kpiPower').textContent = power > 0 ? `${power.toFixed(1)} W` : '-- W';
    $('kpiEfficiency').textContent = eff > 0 ? `${eff.toFixed(3)} TH/W` : '-- TH/W';

    const tempPct = Math.min(100, Math.max(0, ((temp - 25) / 65) * 100));
    const tempBar = $('kpiTempBar');
    tempBar.style.width = `${temp > 0 ? tempPct : 0}%`;
    if (temp >= 80) tempBar.style.background = '#fb7185';
    else if (temp >= 70) tempBar.style.background = '#fbbf24';
    else tempBar.style.background = 'linear-gradient(90deg, #38e8d5, #60a5fa)';

    // KPI 3: Shares & Pool
    const acc = tel.acceptedShares || 0;
    const rej = tel.rejectedShares || 0;
    const tot = acc + rej;
    $('kpiAccepted').textContent = acc;
    $('kpiRejected').textContent = rej;
    $('kpiAcceptPct').textContent = tot > 0 ? `${((acc / tot) * 100).toFixed(1)}%` : '100%';
    $('kpiHwErr').textContent = tel.computeErrors || 0;
    $('kpiPoolHost').textContent = tel.poolConnected || (appState.config?.primaryPool || 'Not connected');
    $('kpiLatency').textContent = tel.poolLatencyMs > 0 ? `${tel.poolLatencyMs} ms` : (tel.poolConnected ? 'Connected' : '-- ms');
    $('kpiTlsBadge').textContent = appState.config?.useTls ? 'TLS' : 'TCP';

    // Sidebar GPU mini card + GPU tab device list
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
          const liveCore = i === 0 && tel.coreClockMHz > 0 ? tel.coreClockMHz : g.coreClockMHz;
          const liveMem = i === 0 && tel.memClockMHz > 0 ? tel.memClockMHz : g.memClockMHz;
          const vramPct = g.memTotalMiB > 0 ? Math.min(100, (g.memUsedMiB / g.memTotalMiB) * 100) : 0;
          return `
            <div class="gpu-item">
              <div class="gpu-item-head">
                <div>
                  <div class="gpu-item-name">GPU ${g.index} · ${g.name}</div>
                  <div class="card-sub mono">PCI ${g.pciBusId} · VRAM ${g.memUsedMiB} / ${g.memTotalMiB} MiB (${vramPct.toFixed(0)}%)</div>
                </div>
                <span class="badge badge-aqua mono">${g.utilizationPct}% Util</span>
              </div>
              <div class="gpu-metrics-row mono">
                <div class="gpu-metric"><span>Temperature</span><strong>${liveTemp}°C</strong></div>
                <div class="gpu-metric"><span>Fan Speed</span><strong>${g.fanPercent}%</strong></div>
                <div class="gpu-metric"><span>Power Draw</span><strong>${livePower.toFixed(1)}W / ${g.powerLimitW.toFixed(0)}W</strong></div>
                <div class="gpu-metric"><span>Core Clock</span><strong>${liveCore} MHz</strong></div>
                <div class="gpu-metric"><span>Memory Clock</span><strong>${liveMem} MHz</strong></div>
                <div class="gpu-metric"><span>Hashrate</span><strong class="accent">${i === 0 ? hr.toFixed(2) + ' TH/s' : '--'}</strong></div>
              </div>
            </div>`;
        })
        .join('');
    } else {
      $('sideGpuName').textContent = 'No NVIDIA GPU detected';
      $('gpuDeviceList').innerHTML = '<div class="empty-state">No NVIDIA GPU reported by nvidia-smi.</div>';
    }

    renderChart();
  }

  function renderPoolStats() {
    const p = appState.pool;
    if (!p) return;

    $('topPrice').textContent = p.priceUsd > 0 ? `PRL $${p.priceUsd.toFixed(2)}` : 'PRL $--';
    $('netPriceUsd').textContent = p.priceUsd > 0 ? `$${p.priceUsd.toFixed(3)}` : '--';
    $('netHeight').textContent = p.networkHeight > 0 ? p.networkHeight.toLocaleString() : '--';
    $('dashNetHeight').textContent = p.networkHeight > 0 ? `#${p.networkHeight.toLocaleString()}` : '--';
    $('netHashrate').textContent = p.networkHashrate > 0 ? formatHashrate(p.networkHashrate) : '--';
    $('netBlockReward').textContent = p.blockRewardPrl > 0 ? `${p.blockRewardPrl.toFixed(2)} PRL` : '--';
    $('poolHashAndFee').textContent = p.poolHashrate > 0
      ? `${formatHashrate(p.poolHashrate)} · ${p.poolFeePercent}% fee`
      : '--';
    $('poolMinersWorkers').textContent = p.poolMiners > 0
      ? `${p.poolMiners.toLocaleString()} / ${p.poolWorkers.toLocaleString()}`
      : '--';
    $('poolEstPerTh').textContent = p.estPrlPerThDay > 0
      ? `${p.estPrlPerThDay.toFixed(4)} PRL / day`
      : '--';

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
      : `Waiting for first accepted share on pool (${minPay.toFixed(2)} PRL min payout)`;

    const updated = p.fetchedAt ? new Date(p.fetchedAt * 1000).toLocaleTimeString() : '--';
    $('poolLastUpdated').textContent = p.error
      ? `Partial update (${p.error})`
      : `Live ${p.provider} stats · Updated ${updated}`;

    const wBox = $('poolWorkersBox');
    const wList = $('poolWorkersList');
    if (p.workers && p.workers.length > 0) {
      wBox.classList.remove('hidden');
      wList.innerHTML = p.workers
        .map((w) => `
          <div class="worker-row mono">
            <span><span class="${w.online ? 'positive' : 'muted'}">●</span> ${w.name}</span>
            <span>${formatHashrate(w.hashrate)}</span>
          </div>`)
        .join('');
    } else {
      wBox.classList.add('hidden');
    }

    // Re-render daily estimates on dashboard
    renderTelemetry();
  }

  function renderOysterInfo() {
    const oy = appState.oyster;
    if (!oy) return;
    const el = $('oysterStatusText');
    if (!oy.installed) {
      el.textContent = 'Oyster CLI not detected locally — paste any prl1p... address above.';
    } else if (oy.walletDbExists) {
      const balStr = oy.hasBalance ? ` · Wallet balance: ${oy.balancePrl.toFixed(4)} PRL` : '';
      el.textContent = `Oyster wallet detected${balStr}`;
    } else {
      el.textContent = 'Pearl CLI installed (run oystercli to initialize wallet).';
    }

    const chips = $('oysterAddrChips');
    if (oy.addresses && oy.addresses.length > 0) {
      chips.classList.remove('hidden');
      chips.innerHTML = oy.addresses
        .map((a) => `<button class="addr-chip" data-addr="${a}" title="Use ${a}">${a.slice(0, 14)}…${a.slice(-8)}</button>`)
        .join('');
      chips.querySelectorAll('[data-addr]').forEach((b) => {
        b.addEventListener('click', () => {
          $('walletAddrInput').value = b.dataset.addr;
          showToast('Selected Oyster payout address. Save Pool Settings to apply.', 'success');
        });
      });
    } else {
      chips.classList.add('hidden');
    }
  }

  function renderChart() {
    const svg = $('telemetrySvg');
    const history = (appState.telemetry && appState.telemetry.history) || [];
    const metric = appState.chartMetric;

    const W = 840;
    const H = 220;
    const padL = 50;
    const padR = 16;
    const padT = 18;
    const padB = 26;
    const innerW = W - padL - padR;
    const innerH = H - padT - padB;

    const meta = {
      hashrateTh: { color: '#38e8d5', grad: 'rgba(56, 232, 213, 0.32)', unit: 'TH/s', minFloor: 0 },
      tempC: { color: '#fbbf24', grad: 'rgba(251, 191, 36, 0.28)', unit: '°C', minFloor: 20 },
      powerW: { color: '#9b87ff', grad: 'rgba(155, 135, 255, 0.30)', unit: 'W', minFloor: 0 },
    }[metric];

    const values = history.map((pt) => Number(pt[metric] || 0));
    let maxVal = Math.max(...values, meta.minFloor + 1);
    let minVal = Math.min(...values, meta.minFloor);
    if (metric === 'hashrateTh') {
      minVal = 0;
      maxVal = Math.max(maxVal * 1.15, 10);
    } else if (metric === 'tempC') {
      minVal = Math.max(0, Math.floor((minVal - 5) / 5) * 5);
      maxVal = Math.max(85, Math.ceil((maxVal + 5) / 5) * 5);
    } else {
      minVal = 0;
      maxVal = Math.max(maxVal * 1.15, 50);
    }

    const span = Math.max(1, maxVal - minVal);
    const gridLines = 4;
    let gridSvg = '';
    for (let i = 0; i <= gridLines; i++) {
      const y = padT + (innerH / gridLines) * i;
      const val = maxVal - (span / gridLines) * i;
      gridSvg += `<line x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" stroke="rgba(148,179,232,0.1)" stroke-dasharray="3 4"/>`;
      gridSvg += `<text x="${padL - 8}" y="${(y + 4).toFixed(1)}" fill="#647696" font-size="10.5" font-family="Cascadia Mono, monospace" text-anchor="end">${val.toFixed(metric === 'hashrateTh' ? 1 : 0)}</text>`;
    }

    if (history.length < 2) {
      svg.innerHTML = `
        ${gridSvg}
        <text x="${W / 2}" y="${H / 2}" fill="#647696" font-size="13" text-anchor="middle" font-family="Segoe UI, sans-serif">
          Collecting live samples...
        </text>`;
      return;
    }

    const pts = history.map((pt, idx) => {
      const x = padL + (idx / Math.max(1, history.length - 1)) * innerW;
      const v = Number(pt[metric] || 0);
      const y = padT + innerH - ((v - minVal) / span) * innerH;
      return { x, y, v, ts: pt.ts };
    });

    const linePath = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
    const areaPath = `${linePath} L${pts[pts.length - 1].x.toFixed(1)},${(padT + innerH).toFixed(1)} L${pts[0].x.toFixed(1)},${(padT + innerH).toFixed(1)} Z`;
    const last = pts[pts.length - 1];

    const firstTime = new Date(pts[0].ts * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
    const lastTime = new Date(last.ts * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });

    svg.innerHTML = `
      <defs>
        <linearGradient id="chartGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="${meta.grad}" />
          <stop offset="100%" stop-color="rgba(9,13,22,0)" />
        </linearGradient>
      </defs>
      ${gridSvg}
      <path d="${areaPath}" fill="url(#chartGrad)" />
      <path d="${linePath}" fill="none" stroke="${meta.color}" stroke-width="2.2" stroke-linejoin="round" stroke-linecap="round" />
      <circle cx="${last.x.toFixed(1)}" cy="${last.y.toFixed(1)}" r="4.5" fill="${meta.color}" stroke="#090d16" stroke-width="2" />
      <text x="${padL}" y="${H - 6}" fill="#647696" font-size="10.5" font-family="Cascadia Mono, monospace">${firstTime}</text>
      <text x="${W - padR}" y="${H - 6}" fill="#647696" font-size="10.5" font-family="Cascadia Mono, monospace" text-anchor="end">${lastTime} · ${last.v.toFixed(metric === 'hashrateTh' ? 2 : 1)} ${meta.unit}</text>
    `;

    svg._chartPts = pts;
    svg._chartUnit = meta.unit;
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
      if ($('autoScrollCheck').checked) {
        fullBox.scrollTop = fullBox.scrollHeight;
      }
    }

    const miniBox = $('miniConsole');
    const tail = appState.logs.slice(-10);
    if (tail.length === 0) {
      miniBox.innerHTML = '<div class="console-empty">Miner is idle. Click <b>Start Mining</b> to begin.</div>';
    } else {
      miniBox.innerHTML = tail.map(makeRow).join('');
      miniBox.scrollTop = miniBox.scrollHeight;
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
      $('tunerStepCounter').textContent = t.completed ? `Done (${(t.results || []).length} tested)` : `Step ${cur} / ~${est}`;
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
    const cfg = gatherConfigFromUI();
    try {
      appState.config = await api.SaveConfig(cfg);
      renderConfigForms();
      showToast('Settings saved.', 'success');
      if (restartAfter) {
        await api.RestartMining();
        showToast('Miner restarted with updated settings.', 'success');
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
      showToast(`Failed to apply pool preset: ${err}`, 'error');
    }
  }

  async function applyTuningPreset(presetId) {
    const api = goApi();
    if (!api) return;
    try {
      appState.config = await api.ApplyTuningPreset(presetId);
      renderConfigForms();
      const preset = appState.tuningPresets.find((t) => t.id === presetId);
      if (preset && preset.needsAdmin && !appState.isAdmin) {
        showToast('Preset selected — relaunch as Administrator for NVML clock locks.', 'info');
      } else {
        showToast(`Tuning profile set to ${preset ? preset.name : presetId}.`, 'success');
      }
    } catch (err) {
      showToast(`Failed to apply tuning preset: ${err}`, 'error');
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
        showToast('Mining started!', 'success');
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

    // Chart metric switch
    $('chartMetricTabs').querySelectorAll('.seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        $('chartMetricTabs').querySelectorAll('.seg-btn').forEach((b) => b.classList.remove('active'));
        btn.classList.add('active');
        appState.chartMetric = btn.dataset.metric;
        renderChart();
      });
    });

    // Chart hover tooltip
    const chartWrap = $('telemetryChartWrap');
    const tooltip = $('chartTooltip');
    chartWrap.addEventListener('mousemove', (e) => {
      const svg = $('telemetrySvg');
      const pts = svg._chartPts;
      if (!pts || pts.length < 2) {
        tooltip.classList.add('hidden');
        return;
      }
      const rect = chartWrap.getBoundingClientRect();
      const relX = ((e.clientX - rect.left) / rect.width) * 840;
      let nearest = pts[0];
      let bestDist = Infinity;
      for (const p of pts) {
        const d = Math.abs(p.x - relX);
        if (d < bestDist) {
          bestDist = d;
          nearest = p;
        }
      }
      const tStr = new Date(nearest.ts * 1000).toLocaleTimeString();
      tooltip.textContent = `${tStr}  ·  ${nearest.v.toFixed(appState.chartMetric === 'hashrateTh' ? 2 : 1)} ${svg._chartUnit}`;
      tooltip.classList.remove('hidden');
      const left = Math.min(rect.width - 170, Math.max(10, e.clientX - rect.left + 12));
      const top = Math.max(8, e.clientY - rect.top - 34);
      tooltip.style.left = `${left}px`;
      tooltip.style.top = `${top}px`;
    });
    chartWrap.addEventListener('mouseleave', () => tooltip.classList.add('hidden'));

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

    // Live Auto-Tuner & Reset Clocks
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

    // Tuning save
    $('saveTuningBtn').addEventListener('click', () => {
      appState.config.tuningPresetId = 'custom';
      saveCurrentConfig(false);
    });
    $('saveRestartTuningBtn').addEventListener('click', () => {
      appState.config.tuningPresetId = 'custom';
      saveCurrentConfig(true);
    });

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
      btn.textContent = 'Querying Oyster...';
      try {
        const info = await goApi().FetchOysterWallet();
        appState.oyster = info;
        renderOysterInfo();
        if (info.addresses && info.addresses.length > 0) {
          $('walletAddrInput').value = info.addresses[0];
          await saveCurrentConfig(false);
          showToast(info.message || 'Loaded address from Oyster.', 'success');
        } else {
          showToast('Oyster wallet has no addresses yet — create one in oystercli.', 'info');
        }
      } catch (err) {
        showToast(`Oyster lookup failed: ${err}`, 'error');
      } finally {
        btn.disabled = false;
        btn.textContent = 'Fetch from Oyster';
      }
    });

    // Console & Settings actions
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
      showToast('Auto-detected your Pearl address from Oyster wallet!', 'success');
    });

    window.runtime.EventsOn('config:updated', (cfg) => {
      appState.config = cfg;
      renderConfigForms();
    });

    window.runtime.EventsOn('tuner:update', (snap) => {
      appState.tuner = snap;
      renderTuner();
      if (snap.completed && snap.winner) {
        showToast(`Auto-Tuner applied winner: ${snap.winner.hashrateTh.toFixed(2)} TH/s @ ${snap.winner.avgPowerW.toFixed(1)}W!`, 'success');
      }
    });
  }

  async function init() {
    wireEvents();

    // Wait briefly if Wails runtime is still binding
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

      $('appVersionBadge').textContent = `v${boot.appVersion || '1.1.0'}`;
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
