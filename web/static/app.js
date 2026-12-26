const I18N = {
  id: {
    subtitle: "Community Linux Web Launcher · Protokol Yostar v1.8.1",
    consoleBtn: "Konsol",
    settingsBtn: "Pengaturan",
    bannerFallback: "Menunggu banner resmi dari server Yostar...",
    newsTitle: "Pengumuman",
    officialSite: "Situs Resmi ↗",
    loadingNews: "Memuat berita resmi...",
    localVersion: "Versi Terpasang",
    serverVersion: "Versi Server",
    installSize: "Ukuran Client",
    diskFree: "Ruang Disk Tersedia",
    installDir: "Direktori Game",
    noRunnerTitle: "Wine / Proton belum terdeteksi!",
    noRunnerDesc:
      "Client PC Arknights adalah binary Windows (.exe). Anda tetap bisa mengunduh & memperbarui file game sekarang, namun untuk menjalankannya di Linux silakan install umu-launcher atau wine.",
    pauseBtn: "Jeda",
    resumeBtn: "Lanjutkan",
    checkUpdateBtn: "Cek Update",
    repairBtn: "Verifikasi & Repair (CRC64)",
    uninstallBtn: "Uninstall",
    settingsTitle: "Pengaturan Launcher Linux",
    fieldGameDir: "Direktori Instalasi Game",
    fieldRunner: "Linux Compatibility Runner (Wine / Proton / UMU)",
    fieldCustomRunner: "Custom Runner Command (contoh: /usr/bin/wine64)",
    fieldConcurrency: "Koneksi Download Paralel (1–16)",
    fieldProxy: "HTTP/HTTPS Proxy (opsional)",
    fieldExtraEnv: "Extra Environment Variables (1 per baris: KEY=VALUE)",
    cancelBtn: "Batal",
    saveBtn: "Simpan",
    consoleTitle: "Live Downloader & Runner Console",
    ctaInstall: "UNDUH & INSTALL GAME",
    ctaUpdate: "UPDATE GAME",
    ctaPlay: "MAIN ARKNIGHTS",
    ctaStop: "HENTIKAN GAME",
    ctaWorking: "MEMPROSES...",
    ctaResume: "LANJUTKAN UNDUHAN",
    notInstalled: "Belum terpasang",
    serverOnline: "Server Yostar Terhubung",
    serverOffline: "Server Offline / Tidak Terjangkau",
    confirmUninstall: "Yakin ingin menghapus semua file game Arknights yang terpasang?",
    noNews: "Tidak ada berita tersedia saat ini.",
  },
  en: {
    subtitle: "Community Linux Web Launcher · Yostar Protocol v1.8.1",
    consoleBtn: "Console",
    settingsBtn: "Settings",
    bannerFallback: "Waiting for official banners from Yostar servers...",
    newsTitle: "Announcements",
    officialSite: "Official Site ↗",
    loadingNews: "Loading official news...",
    localVersion: "Installed Version",
    serverVersion: "Server Version",
    installSize: "Client Size",
    diskFree: "Available Disk Space",
    installDir: "Game Directory",
    noRunnerTitle: "No Wine / Proton runner detected!",
    noRunnerDesc:
      "The Arknights PC client is a Windows executable (.exe). You can still download & update game files now, and install umu-launcher or wine on Linux to launch it.",
    pauseBtn: "Pause",
    resumeBtn: "Resume",
    checkUpdateBtn: "Check Updates",
    repairBtn: "Verify & Repair (CRC64)",
    uninstallBtn: "Uninstall",
    settingsTitle: "Linux Launcher Settings",
    fieldGameDir: "Game Install Directory",
    fieldRunner: "Linux Compatibility Runner (Wine / Proton / UMU)",
    fieldCustomRunner: "Custom Runner Command (e.g. /usr/bin/wine64)",
    fieldConcurrency: "Parallel Download Connections (1–16)",
    fieldProxy: "HTTP/HTTPS Proxy (optional)",
    fieldExtraEnv: "Extra Environment Variables (1 per line: KEY=VALUE)",
    cancelBtn: "Cancel",
    saveBtn: "Save",
    consoleTitle: "Live Downloader & Runner Console",
    ctaInstall: "DOWNLOAD & INSTALL",
    ctaUpdate: "UPDATE GAME",
    ctaPlay: "LAUNCH ARKNIGHTS",
    ctaStop: "STOP GAME",
    ctaWorking: "WORKING...",
    ctaResume: "RESUME DOWNLOAD",
    notInstalled: "Not installed",
    serverOnline: "Yostar API Connected",
    serverOffline: "Yostar API Unreachable",
    confirmUninstall: "Are you sure you want to uninstall the installed Arknights game files?",
    noNews: "No announcements available right now.",
  },
};

const state = {
  lang: "id",
  bootstrap: null,
  download: { state: "idle" },
  runner: { running: false, logs: [] },
  banners: [],
  bannerIndex: 0,
  newsCategories: [],
  activeNewsCat: 0,
  consoleTab: "downloader",
};

const $ = (id) => document.getElementById(id);

function t(key) {
  return (I18N[state.lang] && I18N[state.lang][key]) || I18N.en[key] || key;
}

function applyTranslations() {
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const k = el.getAttribute("data-i18n");
    if (k) el.textContent = t(k);
  });
  renderActionState();
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}

function showError(msg) {
  const box = $("error-box");
  if (!msg) {
    box.classList.add("hidden");
    box.textContent = "";
  } else {
    box.textContent = msg;
    box.classList.remove("hidden");
  }
}

async function loadBootstrap() {
  showError("");
  try {
    const data = await api("/api/bootstrap");
    state.bootstrap = data;
    state.lang = data.settings?.language || state.lang;
    state.download = data.download_status || state.download;
    state.runner = data.runner_state || state.runner;

    // Server status pill
    const srvPill = $("server-pill");
    const srvText = $("server-pill-text");
    if (data.server_online) {
      srvPill.className = "pill pill-ok";
      srvText.textContent = t("serverOnline");
    } else {
      srvPill.className = "pill pill-err";
      srvText.textContent = t("serverOffline");
      if (data.server_error) showError(data.server_error);
    }

    // Runner status pill
    const runners = data.capabilities?.runners || [];
    const runPill = $("runner-pill");
    const runText = $("runner-pill-text");
    if (runners.length > 0 || data.settings?.runner_id === "custom") {
      runPill.className = "pill pill-ok";
      const chosen = runners.find((r) => r.id === data.settings?.runner_id) || runners[0];
      runText.textContent =
        data.settings?.runner_id === "custom"
          ? "Runner: Custom"
          : `Runner: ${chosen ? chosen.name : "Auto"}`;
      $("linux-runner-warning").classList.add("hidden");
    } else {
      runPill.className = "pill pill-warn";
      runText.textContent = "Runner: None";
      $("linux-runner-warning").classList.remove("hidden");
    }

    // Background image from official API
    if (data.base_config?.launcher_background_img) {
      $("bg-layer").style.backgroundImage = `url("${data.base_config.launcher_background_img}")`;
    }

    // Notice popup / banner
    if (data.base_config?.notice_pop_open && data.base_config?.notice_content) {
      $("notice-text").textContent = data.base_config.notice_content;
      $("notice-banner").classList.remove("hidden");
    } else {
      $("notice-banner").classList.add("hidden");
    }

    // Telemetry cards
    $("local-version").textContent = data.local_game?.version || t("notInstalled");
    $("server-version").textContent = data.game_config?.game_latest_version || "—";
    $("game-size").textContent = data.game_config?.decompression_size || "—";
    $("disk-free").textContent = data.disk_space?.free_human || "—";
    $("game-dir-display").textContent = data.settings?.game_dir || "";

    // Banners & News
    renderBanners(data.operations);
    renderNews(data.operations);
    renderSocials(data.social);

    applyTranslations();
    renderProgress(state.download);
  } catch (err) {
    showError(err.message);
  }
}

function renderBanners(ops) {
  const list = ops?.operations_resource_open ? ops.operations_banner_list || [] : [];
  state.banners = list;
  const dots = $("banner-dots");
  dots.innerHTML = "";

  if (!list.length) {
    $("banner-placeholder").classList.remove("hidden");
    $("banner-link").classList.add("hidden");
    return;
  }

  $("banner-placeholder").classList.add("hidden");
  $("banner-link").classList.remove("hidden");

  list.forEach((_, idx) => {
    const dot = document.createElement("button");
    dot.className = "carousel-dot" + (idx === 0 ? " active" : "");
    dot.onclick = () => showBanner(idx);
    dots.appendChild(dot);
  });
  showBanner(0);
}

function showBanner(idx) {
  if (!state.banners.length) return;
  state.bannerIndex = idx % state.banners.length;
  const item = state.banners[state.bannerIndex];
  $("banner-img").src = item.banner_img;
  $("banner-link").href = item.jump_url || "https://www.arknights.global/";
  Array.from($("banner-dots").children).forEach((el, i) => {
    el.classList.toggle("active", i === state.bannerIndex);
  });
}

setInterval(() => {
  if (state.banners.length > 1) {
    showBanner(state.bannerIndex + 1);
  }
}, 5500);

function renderNews(ops) {
  const cats = ops?.news_list?.code === 0 ? ops.news_list.data?.news || [] : [];
  state.newsCategories = cats;
  const tabsEl = $("news-tabs");
  const listEl = $("news-list");
  tabsEl.innerHTML = "";
  listEl.innerHTML = "";

  if (!cats.length) {
    const btn = document.createElement("button");
    btn.className = "news-tab active";
    btn.textContent = t("newsTitle");
    tabsEl.appendChild(btn);
    listEl.innerHTML = `<li class="news-empty">${t("noNews")}</li>`;
    return;
  }

  cats.forEach((cat, idx) => {
    const btn = document.createElement("button");
    btn.className = "news-tab" + (idx === state.activeNewsCat ? " active" : "");
    btn.textContent = cat.typeLabel || "News";
    btn.onclick = () => {
      state.activeNewsCat = idx;
      renderNews(ops);
    };
    tabsEl.appendChild(btn);
  });

  const rows = cats[state.activeNewsCat]?.rows || [];
  rows.slice(0, 8).forEach((row) => {
    const li = document.createElement("li");
    li.className = "news-item";
    const a = document.createElement("a");
    a.href = row.link || "https://www.arknights.global/";
    a.target = "_blank";
    a.rel = "noopener";
    a.textContent = row.title || "(Untitled)";

    const span = document.createElement("span");
    span.className = "news-date";
    span.textContent = formatDate(row.publishTime);

    li.appendChild(a);
    li.appendChild(span);
    listEl.appendChild(li);
  });
}

function formatDate(raw) {
  if (!raw) return "";
  const d = new Date(raw);
  if (isNaN(d.getTime())) return String(raw);
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  return `${d.getFullYear()}/${mm}/${dd}`;
}

function renderSocials(social) {
  const row = $("social-row");
  row.innerHTML = "";
  const list = social?.social_media_resource_open ? social.social_media_resource_list || [] : [];
  list.forEach((item) => {
    if (!item.jump_url) return;
    const a = document.createElement("a");
    a.className = "social-chip";
    a.href = item.jump_url;
    a.target = "_blank";
    a.rel = "noopener";
    a.textContent = item.social_media_channel || "Link";
    row.appendChild(a);
  });
}

function renderProgress(st) {
  const box = $("progress-box");
  const pauseBtn = $("btn-pause");
  const busy = ["checking", "downloading", "verifying", "installing"].includes(st.state);

  if (busy || st.state === "paused") {
    box.classList.remove("hidden");
    $("progress-message").textContent = st.message || st.state;
    $("progress-percent").textContent = `${st.percent || 0}%`;
    $("progress-fill").style.width = `${Math.min(100, Math.max(0, st.percent || 0))}%`;
    $("progress-bytes").textContent = `${st.downloaded_human || "0 B"} / ${st.total_human || "0 B"}`;
    $("progress-speed").textContent = st.speed_human || "0 B/s";
    $("progress-eta").textContent = `ETA ${st.eta || "--"}`;
    $("progress-files").textContent = `${st.files_done || 0} / ${st.files_total || 0} files`;
    $("progress-current-file").textContent = st.current_file || "";
  } else {
    box.classList.add("hidden");
  }

  if (busy) {
    pauseBtn.classList.remove("hidden");
    pauseBtn.textContent = t("pauseBtn");
  } else {
    pauseBtn.classList.add("hidden");
  }

  if (st.state === "error" && st.error) {
    showError(st.error);
  }

  renderActionState();
}

function renderActionState() {
  const btn = $("btn-primary");
  const label = $("btn-primary-label");
  btn.classList.remove("btn-running");

  const dlState = state.download?.state || "idle";
  const busy = ["checking", "downloading", "verifying", "installing"].includes(dlState);

  if (state.runner?.running) {
    btn.disabled = false;
    btn.classList.add("btn-running");
    label.textContent = t("ctaStop");
    return;
  }

  if (busy) {
    btn.disabled = true;
    label.textContent = t("ctaWorking");
    return;
  }

  if (dlState === "paused") {
    btn.disabled = false;
    label.textContent = t("ctaResume");
    return;
  }

  const b = state.bootstrap;
  if (!b) {
    btn.disabled = true;
    return;
  }

  btn.disabled = false;
  if (!b.local_game?.version) {
    label.textContent = t("ctaInstall");
  } else if (b.needs_update) {
    label.textContent = t("ctaUpdate");
  } else {
    label.textContent = t("ctaPlay");
  }
}

async function handlePrimaryAction() {
  showError("");
  try {
    if (state.runner?.running) {
      await api("/api/game/stop", { method: "POST" });
      await pollRunner();
      return;
    }

    const b = state.bootstrap;
    const dlState = state.download?.state || "idle";
    if (dlState === "paused" || !b?.local_game?.version || b?.needs_update) {
      await api("/api/download/start", {
        method: "POST",
        body: JSON.stringify({ repair: false }),
      });
      return;
    }

    await api("/api/game/launch", { method: "POST" });
    await pollRunner();
  } catch (err) {
    showError(err.message);
  }
}

function connectSSE() {
  const es = new EventSource("/api/events");
  es.onmessage = (ev) => {
    try {
      const st = JSON.parse(ev.data);
      const prev = state.download?.state;
      state.download = st;
      renderProgress(st);
      if (st.state === "done" && prev !== "done") {
        loadBootstrap();
      }
    } catch (_) {}
  };
  es.onerror = () => {
    es.close();
    setTimeout(connectSSE, 3000);
  };
}

async function pollRunner() {
  try {
    const r = await api("/api/runner/state");
    state.runner = r;
    renderActionState();
    if (!$("console-modal").classList.contains("hidden")) {
      refreshConsole();
    }
  } catch (_) {}
}

async function refreshConsole() {
  try {
    const data = await api("/api/logs");
    const lines = state.consoleTab === "runner" ? data.runner_logs : data.downloader_logs;
    $("console-output").textContent = lines && lines.length ? lines.join("\n") : "No logs yet.";
    $("console-output").scrollTop = $("console-output").scrollHeight;
  } catch (_) {}
}

function openSettings() {
  const b = state.bootstrap;
  if (!b) return;
  const s = b.settings;
  $("set-game-dir").value = s.game_dir || "";
  $("set-wine-prefix").value = s.wine_prefix || "";
  $("set-concurrency").value = s.max_concurrency || 8;
  $("set-proxy").value = s.proxy_url || "";
  $("set-gamemode").checked = !!s.use_gamemode;
  $("set-mangohud").checked = !!s.use_mangohud;

  const envLines = Object.entries(s.extra_env || {}).map(([k, v]) => `${k}=${v}`);
  $("set-extra-env").value = envLines.join("\n");

  const sel = $("set-runner-id");
  sel.innerHTML = "";
  const optAuto = document.createElement("option");
  optAuto.value = "auto";
  optAuto.textContent = "Auto-detect (UMU / Proton / Wine)";
  sel.appendChild(optAuto);

  (b.capabilities?.runners || []).forEach((r) => {
    const opt = document.createElement("option");
    opt.value = r.id;
    opt.textContent = r.name;
    sel.appendChild(opt);
  });

  const optCustom = document.createElement("option");
  optCustom.value = "custom";
  optCustom.textContent = "Custom Runner Command...";
  sel.appendChild(optCustom);

  sel.value = s.runner_id || "auto";
  $("set-custom-runner").value = s.custom_runner_cmd || "";
  $("custom-runner-wrap").classList.toggle("hidden", sel.value !== "custom");

  $("settings-modal").classList.remove("hidden");
}

// Event bindings
$("btn-primary").onclick = handlePrimaryAction;
$("btn-pause").onclick = () => api("/api/download/pause", { method: "POST" }).catch((e) => showError(e.message));
$("btn-refresh").onclick = () => loadBootstrap();
$("btn-repair").onclick = () =>
  api("/api/download/start", { method: "POST", body: JSON.stringify({ repair: true }) }).catch((e) =>
    showError(e.message)
  );
$("btn-uninstall").onclick = async () => {
  if (!confirm(t("confirmUninstall"))) return;
  try {
    await api("/api/game/uninstall", { method: "POST" });
    await loadBootstrap();
  } catch (e) {
    showError(e.message);
  }
};

$("btn-lang").onclick = async () => {
  state.lang = state.lang === "id" ? "en" : "id";
  applyTranslations();
  if (state.bootstrap?.settings) {
    const next = { ...state.bootstrap.settings, language: state.lang };
    await api("/api/settings", { method: "POST", body: JSON.stringify(next) }).catch(() => {});
  }
};

$("btn-settings").onclick = openSettings;
$("close-settings").onclick = () => $("settings-modal").classList.add("hidden");
$("cancel-settings").onclick = () => $("settings-modal").classList.add("hidden");
$("set-runner-id").onchange = (e) => {
  $("custom-runner-wrap").classList.toggle("hidden", e.target.value !== "custom");
};

$("settings-form").onsubmit = async (e) => {
  e.preventDefault();
  const extraEnv = {};
  $("set-extra-env")
    .value.split("\n")
    .forEach((line) => {
      const idx = line.indexOf("=");
      if (idx > 0) {
        const k = line.slice(0, idx).trim();
        const v = line.slice(idx + 1).trim();
        if (k) extraEnv[k] = v;
      }
    });

  const payload = {
    game_dir: $("set-game-dir").value.trim(),
    runner_id: $("set-runner-id").value,
    custom_runner_cmd: $("set-custom-runner").value.trim(),
    wine_prefix: $("set-wine-prefix").value.trim(),
    use_gamemode: $("set-gamemode").checked,
    use_mangohud: $("set-mangohud").checked,
    max_concurrency: parseInt($("set-concurrency").value, 10) || 8,
    proxy_url: $("set-proxy").value.trim(),
    extra_env: extraEnv,
    language: state.lang,
  };

  try {
    await api("/api/settings", { method: "POST", body: JSON.stringify(payload) });
    $("settings-modal").classList.add("hidden");
    await loadBootstrap();
  } catch (err) {
    showError(err.message);
  }
};

$("btn-console").onclick = () => {
  $("console-modal").classList.remove("hidden");
  refreshConsole();
};
$("close-console").onclick = () => $("console-modal").classList.add("hidden");
document.querySelectorAll(".console-tab").forEach((btn) => {
  btn.onclick = () => {
    document.querySelectorAll(".console-tab").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    state.consoleTab = btn.getAttribute("data-tab");
    refreshConsole();
  };
});

// Init
loadBootstrap();
connectSSE();
setInterval(pollRunner, 2500);
