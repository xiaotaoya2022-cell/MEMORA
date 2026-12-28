const SVG = {
      zap: '<svg class="ico ico-xs" viewBox="0 0 24 24"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>',
      alert: '<svg class="ico ico-sm" style="color:#dc2626" viewBox="0 0 24 24"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
      wrench: '<svg class="ico ico-xs" viewBox="0 0 24 24"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/></svg>',
      search: '<svg class="ico ico-xs" viewBox="0 0 24 24"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>',
      box: '<svg class="ico ico-sm" style="color:#7c3aed" viewBox="0 0 24 24"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/></svg>',
      scale: '<svg class="ico ico-sm" style="color:#d97706" viewBox="0 0 24 24"><line x1="12" y1="3" x2="12" y2="21"/><path d="M3 7h18"/><path d="M3 12l3-5 3 5a3 3 0 0 1-6 0z"/><path d="M15 12l3-5 3 5a3 3 0 0 1-6 0z"/><path d="M8 21h8"/></svg>',
      check: '<svg class="ico ico-sm" style="color:#059669" viewBox="0 0 24 24"><path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/><polyline points="22 4 12 14.01 9 11.01"/></svg>',
      winMax: '<svg viewBox="0 0 14 14"><rect x="2.7" y="2.7" width="8.6" height="8.6" rx="1.6" stroke-width="1.55"/></svg>',
      winRestore: '<svg viewBox="0 0 14 14"><path d="M4.6 3.5V2.9a1.3 1.3 0 0 1 1.3-1.3h5.2a1.3 1.3 0 0 1 1.3 1.3v5.2a1.3 1.3 0 0 1-1.3 1.3h-.6" stroke-width="1.45"/><rect x="2.1" y="4.5" width="7.4" height="7.4" rx="1.4" stroke-width="1.55"/></svg>'
    };

    async function api(url, method, body) {
      const m = method || "GET";
      const opts = {
        method: m,
        cache: "no-store",
        headers: { "X-Memora-Token": TOKEN }
      };
      if (body !== undefined) {
        opts.headers["Content-Type"] = "application/json";
        opts.body = JSON.stringify(body);
      }
      const r = await fetch(url, opts);
      const txt = await r.text();
      if (!r.ok) throw new Error(txt || ("HTTP " + r.status));
      try {
        return JSON.parse(txt);
      } catch (e) {
        if (m === "GET" && url === "/api/state" && e instanceof SyntaxError) {
          await new Promise(res => setTimeout(res, 250));
          const r2 = await fetch("/api/state?_t=" + Date.now(), opts);
          const txt2 = await r2.text();
          if (!r2.ok) throw new Error(txt2 || ("HTTP " + r2.status));
          return JSON.parse(txt2);
        }
        throw e;
      }
    }

    /* Frameless Window Drag / Resize / Button Controls */
    function updateMaxVisual(isMax) {
      windowMaximized = !!isMax;
      const frame = document.getElementById("app-frame");
      const ico = document.getElementById("btn-win-max-ico");
      const tipTitle = document.getElementById("tip-max-title");
      const tipSub = document.getElementById("tip-max-sub");
      if (frame) frame.classList.toggle("is-maximized", windowMaximized);
      if (ico) ico.innerHTML = windowMaximized ? SVG.winRestore : SVG.winMax;
      if (tipTitle) tipTitle.textContent = windowMaximized ? t("tip_max_restore") : t("tip_max_expand");
      if (tipSub) tipSub.textContent = windowMaximized ? t("tip_max_restore_sub") : t("tip_max_expand_sub");
    }

    function winCtl(action) {
      return api("/api/window-ctl", "POST", { action: action })
        .then(res => {
          if (res && typeof res.maximized === "boolean") {
            updateMaxVisual(res.maximized);
          }
          return res;
        })
        .catch(() => {});
    }

    (function initFramelessChrome() {
      const bar = document.getElementById("titlebar");
      if (bar) {
        bar.addEventListener("mousedown", e => {
          if (e.button !== 0) return;
          if (e.target.closest("button, a, input, select, .win-controls, .topbar-btn")) return;
          e.preventDefault();
          winCtl("drag");
        });
        bar.addEventListener("dblclick", e => {
          if (e.target.closest("button, a, input, select, .win-controls, .topbar-btn")) return;
          winCtl("maximize");
        });
      }
      document.querySelectorAll(".win-resizer").forEach(el => {
        el.addEventListener("mousedown", e => {
          if (e.button !== 0) return;
          e.preventDefault();
          e.stopPropagation();
          winCtl(el.dataset.resize);
        });
      });
      window.addEventListener("resize", () => {
        syncTabSlider();
        syncFilterSlider();
        clearTimeout(window._winStateSyncTimer);
        window._winStateSyncTimer = setTimeout(() => winCtl("state"), 120);
      });
    })();

    function fmtBytes(b) {
      if (!b || b <= 0) return "0 MB";
      const gb = b / (1024 * 1024 * 1024);
      if (gb >= 1) return gb.toFixed(1) + " GB";
      return Math.round(b / (1024 * 1024)) + " MB";
    }
    function fmtMB(mb) {
      if (!mb || mb <= 0) return "0 MB";
      if (mb >= 1024) return (mb / 1024).toFixed(2) + " GB";
      return Math.round(mb) + " MB";
    }
    function esc(s) {
      return String(s == null ? "" : s).replace(/[&<>"']/g, c => ({
        "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;"
      }[c]));
    }

    /* Scale-Up + Count-Up / Count-Down Dynamic Numeric Tween Engine */
    const prevDisplayMap = {};
    const pendingTweens = [];
    const activeTweenRAFs = {};
    const activeSettleTimers = {};

    function parseNumTokens(str) {
      const re = /-?\d+(?:\.\d+)?/g;
      const matches = [];
      let m;
      while ((m = re.exec(str)) !== null) {
        const raw = m[0];
        const dot = raw.indexOf(".");
        matches.push({
          val: parseFloat(raw),
          decimals: dot >= 0 ? (raw.length - dot - 1) : 0,
          start: m.index,
          end: m.index + raw.length
        });
      }
      return matches;
    }

    function normalizeUnitValue(val, str, targetStr) {
      const hasMBFrom = /\bMB\b/i.test(str);
      const hasGBFrom = /\bGB\b/i.test(str);
      const hasMBTo = /\bMB\b/i.test(targetStr);
      const hasGBTo = /\bGB\b/i.test(targetStr);
      if (hasMBFrom && hasGBTo) return val / 1024;
      if (hasGBFrom && hasMBTo) return val * 1024;
      return val;
    }

    function startElementTween(el, key, fromStr, toStr) {
      if (!el) return;
      if (activeTweenRAFs[key]) cancelAnimationFrame(activeTweenRAFs[key]);
      if (activeSettleTimers[key]) clearTimeout(activeSettleTimers[key]);

      const toToks = parseNumTokens(toStr);
      const fromToks = parseNumTokens(fromStr);

      // Simultaneous start: scale-up and dynamic number interpolation begin on the exact same frame.
      el.textContent = fromStr;
      el.classList.remove("is-counting");
      void el.offsetWidth;
      el.classList.add("is-counting");

      const rollDurationMs = 1100;
      const settleTransitionMs = 260;

      if (toToks.length === 0 || fromToks.length !== toToks.length) {
        el.textContent = toStr;
        activeSettleTimers[key] = setTimeout(() => {
          delete activeSettleTimers[key];
          el.classList.remove("is-counting");
        }, Math.max(0, rollDurationMs - settleTransitionMs));
        return;
      }

      const pairs = toToks.map((tt, idx) => ({
        from: normalizeUnitValue(fromToks[idx].val, fromStr, toStr),
        to: tt.val,
        decimals: tt.decimals,
        start: tt.start,
        end: tt.end
      }));

      const anyNumericDelta = pairs.some(p => Math.abs(p.from - p.to) > 1e-6);
      if (!anyNumericDelta) {
        el.textContent = toStr;
        activeSettleTimers[key] = setTimeout(() => {
          delete activeSettleTimers[key];
          el.classList.remove("is-counting");
        }, 420);
        return;
      }

      let resetStarted = false;
      const t0 = performance.now();
      const step = now => {
        const elapsed = now - t0;
        const p = Math.min(1, elapsed / rollDurationMs);
        const ease = 1 - Math.pow(1 - p, 3);
        // Simultaneous end: trigger the 260ms scale-down transition so it finishes right as numbers reach p = 1.
        if (!resetStarted && elapsed >= rollDurationMs - settleTransitionMs) {
          resetStarted = true;
          el.classList.remove("is-counting");
        }
        let out = "";
        let cursor = 0;
        for (let i = 0; i < pairs.length; i++) {
          const pr = pairs[i];
          out += toStr.slice(cursor, pr.start);
          const cur = pr.from + (pr.to - pr.from) * ease;
          out += pr.decimals > 0 ? cur.toFixed(pr.decimals) : String(Math.round(cur));
          cursor = pr.end;
        }
        out += toStr.slice(cursor);
        el.textContent = out;
        if (p < 1) {
          activeTweenRAFs[key] = requestAnimationFrame(step);
        } else {
          delete activeTweenRAFs[key];
          el.textContent = toStr;
          el.classList.remove("is-counting");
        }
      };
      activeTweenRAFs[key] = requestAnimationFrame(step);
    }

    const prevHTMLSigMap = {};
    function setTweenHTML(elId, html) {
      const el = document.getElementById(elId);
      if (!el) return;
      if (prevHTMLSigMap[elId] === html && el.innerHTML !== "") {
        return;
      }
      const stripVals = s => s.replace(/(<span class="num-hl[^"]*" data-tween-key="[^"]+">)[^<]*(<\/span>)/g, "$1*$2");
      const newStruct = stripVals(html);
      const oldStruct = el.dataset.structSig || "";
      if (oldStruct === newStruct && el.innerHTML !== "") {
        prevHTMLSigMap[elId] = html;
        return;
      }
      prevHTMLSigMap[elId] = html;
      el.dataset.structSig = newStruct;
      el.innerHTML = html;
    }

    function hlNum(val, cls, key) {
      const nextStr = String(val);
      if (key) {
        const prevStr = prevDisplayMap[key];
        if (prevStr !== undefined && prevStr !== nextStr) {
          pendingTweens.push({ type: "key", key: key, from: prevStr, to: nextStr });
          prevDisplayMap[key] = nextStr;
          return '<span class="num-hl ' + cls + '" data-tween-key="' + esc(key) + '">' + esc(prevStr) + '</span>';
        }
        prevDisplayMap[key] = nextStr;
        return '<span class="num-hl ' + cls + '" data-tween-key="' + esc(key) + '">' + esc(nextStr) + '</span>';
      }
      return '<span class="num-hl ' + cls + '">' + esc(nextStr) + '</span>';
    }

    function setTweenText(elId, val, key) {
      const el = document.getElementById(elId);
      if (!el) return;
      const nextStr = String(val);
      const prevStr = prevDisplayMap[key];
      if (prevStr === undefined) {
        prevDisplayMap[key] = nextStr;
        el.textContent = nextStr;
        return;
      }
      if (prevStr !== nextStr) {
        prevDisplayMap[key] = nextStr;
        startElementTween(el, key, prevStr, nextStr);
      }
    }

    function flushNumericTweens() {
      while (pendingTweens.length > 0) {
        const item = pendingTweens.shift();
        const el = document.querySelector('[data-tween-key="' + item.key + '"]');
        if (el) {
          startElementTween(el, item.key, item.from, item.to);
        }
      }
    }

    let toastTimer = null;
    function showToast(msg, ms = 4200) {
      const el = document.getElementById("toast");
      el.textContent = msg;
      el.classList.add("show");
      clearTimeout(toastTimer);
      toastTimer = setTimeout(() => el.classList.remove("show"), ms);
    }

    /* Elastic Sliding Mode Pill */
    function syncModeSwitchUI(isGuard) {
      const sw = document.getElementById("mode-switch");
      const btnG = document.getElementById("mode-guard");
      const btnO = document.getElementById("mode-observe");
      if (sw) sw.classList.toggle("is-off", !isGuard);
      if (btnG) btnG.classList.toggle("active", !!isGuard);
      if (btnO) btnO.classList.toggle("active", !isGuard);
    }

    /* Elastic Sliding Workspace Tab & Filter Pills */
    function syncTabSlider() {
      const bar = document.getElementById("main-tabs");
      const thumb = document.getElementById("tab-slider-thumb");
      const active = bar && bar.querySelector(".tab-btn.active");
      if (!bar || !thumb || !active) return;
      thumb.style.transform = "translate3d(" + active.offsetLeft + "px, " + active.offsetTop + "px, 0)";
      thumb.style.width = active.offsetWidth + "px";
      thumb.style.height = active.offsetHeight + "px";
      thumb.style.opacity = "1";
    }

    function syncFilterSlider() {
      const bar = document.getElementById("proc-toolbar");
      const thumb = document.getElementById("filter-slider-thumb");
      const active = bar && bar.querySelector(".filter-pill.active");
      if (!bar || !thumb || !active) return;
      thumb.style.transform = "translate3d(" + active.offsetLeft + "px, " + active.offsetTop + "px, 0)";
      thumb.style.width = active.offsetWidth + "px";
      thumb.style.height = active.offsetHeight + "px";
    }

    function switchTab(name) {
      document.querySelectorAll(".tab-btn").forEach(btn => {
        btn.classList.toggle("active", btn.dataset.tab === name);
      });
      document.querySelectorAll(".tab-pane").forEach(pane => {
        pane.classList.toggle("active", pane.id === "tab-" + name);
      });
      requestAnimationFrame(() => {
        syncTabSlider();
        if (name === "managed") syncFilterSlider();
      });
    }

    /* Restrained Card Spotlight Effect */
    (function initCardSpotlights() {
      document.addEventListener("mousemove", e => {
        const cards = document.querySelectorAll(".spot-surface");
        for (let i = 0; i < cards.length; i++) {
          const c = cards[i];
          const r = c.getBoundingClientRect();
          if (e.clientX >= r.left - 80 && e.clientX <= r.right + 80 && e.clientY >= r.top - 80 && e.clientY <= r.bottom + 80) {
            c.style.setProperty("--mx", (e.clientX - r.left).toFixed(1) + "px");
            c.style.setProperty("--my", (e.clientY - r.top).toFixed(1) + "px");
          }
        }
      }, { passive: true });
    })();

    /* Smooth Floating List Highlight Cursor Effect */
    function bindSmoothListCursor(containerId, rowSelector) {
      const box = document.getElementById(containerId);
      if (!box) return;
      const cursor = box.querySelector(".list-hover-cursor");
      if (!cursor) return;

      let activeRow = null;
      const positionCursor = row => {
        if (!row || !box.contains(row)) {
          cursor.style.opacity = "0";
          return;
        }
        const cRect = box.getBoundingClientRect();
        const rRect = row.getBoundingClientRect();
        const top = (rRect.top - cRect.top) + box.scrollTop;
        const left = (rRect.left - cRect.left) + box.scrollLeft;
        cursor.style.transform = "translate3d(" + left.toFixed(1) + "px, " + top.toFixed(1) + "px, 0)";
        cursor.style.width = rRect.width.toFixed(1) + "px";
        cursor.style.height = rRect.height.toFixed(1) + "px";
        cursor.style.opacity = "1";
      };

      box.addEventListener("mousemove", e => {
        const row = e.target.closest(rowSelector);
        if (!row || !box.contains(row)) {
          activeRow = null;
          cursor.style.opacity = "0";
          return;
        }
        activeRow = row;
        positionCursor(row);
      }, { passive: true });

      box.addEventListener("mouseleave", () => {
        activeRow = null;
        cursor.style.opacity = "0";
      });

      box.addEventListener("scroll", () => {
        if (activeRow) positionCursor(activeRow);
      }, { passive: true });
    }

    (function initSmoothCursors() {
      bindSmoothListCursor("smart-switch-list", ".switch-row");
      bindSmoothListCursor("proc-custom-list", ".proc-row");
      bindSmoothListCursor("journal-list", ".j-item");
      bindSmoothListCursor("spawner-table-wrap", "tbody tr.hover-row");
      bindSmoothListCursor("baseline-table-wrap", "tbody tr.hover-row");
      bindSmoothListCursor("culprit-table-wrap", "tbody tr.hover-row");
      requestAnimationFrame(() => {
        syncTabSlider();
        syncFilterSlider();
      });
    })();

    function renderSparkline(svgId, vals, stroke, fill, minZero = true) {
      const svg = document.getElementById(svgId);
      if (!vals || vals.length === 0) {
        svg.innerHTML = "";
        return;
      }
      if (vals.length === 1) vals = [vals[0], vals[0]];
      const w = 180, h = 30, pad = 3;
      let lo = minZero ? 0 : Math.min(...vals);
      let hi = Math.max(...vals);
      if (hi - lo < 0.001) hi = lo + 1;
      const pts = vals.map((v, i) => {
        const x = (i / (vals.length - 1)) * w;
        const y = h - pad - ((v - lo) / (hi - lo)) * (h - pad * 2);
        return [x.toFixed(1), y.toFixed(1)];
      });
      const line = pts.map((p, i) => (i === 0 ? "M" : "L") + p[0] + "," + p[1]).join(" ");
      const area = line + " L" + w + "," + h + " L0," + h + " Z";
      svg.innerHTML = '<path d="' + area + '" fill="' + fill + '"></path><path d="' + line + '" fill="none" stroke="' + stroke + '" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"></path>';
    }

    /* Breakdown Bar Hover Pop-Out + Detailed Tooltip (Triggered ONLY by Bar Segments) */
    function buildSegDetail(segKey, s) {
      const a = (s && s.assessment) || {};
      const bd = (s && s.breakdown) || {};
      const deep = (s && s.deep) || {};
      const total = bd.total_bytes || a.total_phys_bytes || 1;
      const pct = v => (((v || 0) * 100) / total).toFixed(1) + "%";
      const isVidMode = bd.slot2_mode === "vid";
      const isEn = currentLang === "en-US";

      if (segKey === "apps") {
        const valBytes = isVidMode ? bd.app_private_ws_bytes : (bd.active_app_ws_bytes || bd.app_private_ws_bytes);
        const topG = (deep.proc_groups || []).slice(0, 3)
          .map(g => esc(g.name) + " (" + fmtBytes(g.private_ws_bytes) + ")")
          .join("、");
        return {
          color: "#3b82f6",
          title: isEn
            ? (isVidMode ? "App Private Physical Working Set" : "Foreground & Active Process Exclusive")
            : (isVidMode ? "应用独占物理工作集" : "前台与活跃进程真实独占"),
          val: fmtBytes(valBytes) + " (" + pct(valBytes) + ")",
          body: isEn
            ? ((isVidMode
                ? "Actual non-shareable private physical RAM; total working set including shared DLLs is <b>" + fmtBytes(a.ws_bytes) + "</b>."
                : "Current private physical RAM consumed by foreground focus and system core (all apps private total: <b>" + fmtBytes(bd.app_private_ws_bytes) + "</b>).") +
              (topG ? ("<br/>Top applications: " + topG) : ""))
            : ((isVidMode
                ? "各进程无法共享的真实私有物理内存；含系统共享 DLL 后的总工作集为 <b>" + fmtBytes(a.ws_bytes) + "</b>。"
                : "当前前台焦点链与系统活跃核心的真实私有物理占用（全体应用私有独占共 <b>" + fmtBytes(bd.app_private_ws_bytes) + "</b>）。") +
              (topG ? ("<br/>占比较高应用：" + topG) : ""))
        };
      }
      if (segKey === "vid") {
        if (isVidMode) {
          return {
            color: "#8b5cf6",
            title: isEn ? "Hyper-V / WSL2 VM Locked Pages (Vid)" : "Hyper-V / WSL2 虚拟机锁页 (Vid)",
            val: fmtBytes(bd.vid_bytes) + " (" + pct(bd.vid_bytes) + ")",
            body: isEn
              ? "Pages rigidly locked in physical RAM by virtualization hypervisors like <b>vmmemWSL</b>; if containers are idle, execute <code>wsl --shutdown</code> in the Root Attribution tab to reclaim."
              : "由 <b>vmmemWSL</b> 等虚拟机管理程序在物理内存中硬性锁定的页面；如未使用容器可在「真相归因」页一键执行 <code>wsl --shutdown</code> 归还。"
          };
        }
        const idleBytes = (bd.idle_app_ws_bytes || 0) + (bd.vid_bytes || 0);
        const topIdle = (bd.top_idle_apps || []).map(x => esc(x)).join("、");
        return {
          color: "#8b5cf6",
          title: isEn ? "Idle Background Resident Working Set (Non-Foreground)" : "后台静默驻留工作集（非前沿进程）",
          val: fmtBytes(idleBytes) + " (" + pct(idleBytes) + ")",
          body: isEn
            ? ("No active large WSL2 VM locks detected; slot 2 automatically monitors physical working sets held by <b>non-foreground, non-protected background apps</b> (MEMORA gently deprioritizes or converges long-idle targets)." +
              (topIdle ? ("<br/>Top background consumers: " + topIdle) : ""))
            : ("未检测到活跃的 WSL2 / 虚机大额锁页，第二槽已自适应切换为监控<b>非前台、非受保护后台应用</b>当前占用的真实物理工作集（MEMORA 将对其中久置目标温和降级或收敛）。" +
              (topIdle ? ("<br/>主要后台驻留大户：" + topIdle) : ""))
        };
      }
      if (segKey === "zombie") {
        const lk = deep.kernel_leak || {};
        return {
          color: "#ef4444",
          title: isEn ? "Kernel Zombie EPROCESS / Lingering Page Tables" : "内核僵尸 EPROCESS / 未归还页表",
          val: fmtBytes(bd.zombie_leak_bytes) + " (" + pct(bd.zombie_leak_bytes) + ")",
          body: isEn
            ? ("Kernel alive Process objects: <b>" + (lk.process_objects || 0) + "</b> vs real active processes: <b>" + (lk.active_processes || a.process_count || 0) + "</b>" +
              ", related kernel pool: <b>" + fmtBytes(lk.related_pool_bytes) + "</b>." +
              (bd.zombie_leak_bytes > 64 * 1048576
                ? "<br/>Locked in kernel by lingering driver hook reference counts. Troubleshoot conflicting drivers in the Root Attribution tab to block further growth."
                : "<br/>Kernel object counts and system load are within healthy baseline bounds."))
            : ("内核存活 Process 对象 <b>" + (lk.process_objects || 0) + "</b> 个 vs 真实活跃进程 <b>" + (lk.active_processes || a.process_count || 0) + "</b> 个" +
              "，相关内核池 <b>" + fmtBytes(lk.related_pool_bytes) + "</b>。" +
              (bd.zombie_leak_bytes > 64 * 1048576
                ? "<br/>受驱动钩子引用计数残留锁定在内核态，可在「真相归因」页排查冲突驱动并阻断增长。"
                : "<br/>当前内核对象数量与系统负载处于健康基线范围内。"))
        };
      }
      if (segKey === "kernel") {
        const sharedWS = Math.max(0, (a.ws_bytes || 0) - (a.private_ws_bytes || 0));
        const topTags = (deep.top_nonpaged_tags || []).slice(0, 2)
          .map(t => esc(t.tag) + "(" + fmtBytes(t.bytes) + (t.drivers && t.drivers.length ? " → " + esc(t.drivers[0]) : "") + ")")
          .join("、");
        return {
          color: "#f59e0b",
          title: isEn ? "Kernel Pools · System Cache · Shared Resident Pages" : "常规内核池 · 系统文件缓存 · 共享驻留页",
          val: fmtBytes(bd.kernel_driver_bytes) + " (" + pct(bd.kernel_driver_bytes) + ")",
          body: isEn
            ? ("Includes kernel <b>NonPaged</b> (" + fmtBytes(a.kernel_nonpaged_bytes) + ") + <b>Paged</b> (" + fmtBytes(a.kernel_paged_bytes) + ") pools, system file cache (" + fmtBytes(a.system_cache_bytes || 0) + "), and multi-process shared working sets (" + fmtBytes(sharedWS) + "); shared pages and cache can be safely recycled via the relief buttons above." +
              (topTags ? ("<br/>Top nonpaged pool tags: " + topTags) : ""))
            : ("包含内核 <b>NonPaged</b> (" + fmtBytes(a.kernel_nonpaged_bytes) + ") + <b>Paged</b> (" + fmtBytes(a.kernel_paged_bytes) + ") 池、系统文件缓存 (" + fmtBytes(a.system_cache_bytes || 0) + ") 与多进程共享工作集 (" + fmtBytes(sharedWS) + ")；共享页与系统缓存可通过上方释压按钮安全回收。" +
              (topTags ? ("<br/>非分页内核池前二标签：" + topTags) : ""))
        };
      }
      return {
        color: "#10b981",
        title: isEn ? "Available Physical RAM (Free + Standby Cache)" : "立即可用物理内存（空闲 + 待机缓存）",
        val: fmtBytes(bd.avail_bytes) + " (" + pct(bd.avail_bytes) + ")",
        body: isEn
          ? ("Free zeroed pages <b>" + fmtBytes(a.free_bytes) + "</b> + Standby cache <b>" + fmtBytes(a.standby_bytes) + "</b> (Windows can immediately repurpose these for new apps in milliseconds); Modified pages pending flush: <b>" + fmtBytes(a.modified_bytes) + "</b>.")
          : ("空闲清零页 <b>" + fmtBytes(a.free_bytes) + "</b> + 待机缓存 <b>" + fmtBytes(a.standby_bytes) + "</b>（Windows 随时可秒级回收让给新开启软件）；待写回已修改页 <b>" + fmtBytes(a.modified_bytes) + "</b>。")
      };
    }

    function showBreakdownHover(segKey, anchorEl) {
      const bar = document.getElementById("bd-bar");
      const wrap = document.getElementById("bd-wrap");
      const tt = document.getElementById("bd-tooltip");
      bar.classList.add("is-hovering");
      document.querySelectorAll(".seg").forEach(el => el.classList.toggle("is-hovered", el.dataset.seg === segKey));
      if (!latestState) return;
      const info = buildSegDetail(segKey, latestState);
      tt.innerHTML =
        '<div class="bd-tt-head">' +
        '  <div class="bd-tt-title"><span class="dot" style="background:' + info.color + '"></span>' + info.title + '</div>' +
        '  <div class="bd-tt-val">' + info.val + '</div>' +
        '</div>' +
        '<div class="bd-tt-body">' + info.body + '</div>';
      tt.classList.add("show");

      const wrapRect = wrap.getBoundingClientRect();
      const targetRect = (anchorEl || bar).getBoundingClientRect();
      const center = (targetRect.left + targetRect.right) / 2 - wrapRect.left;
      const ttW = tt.offsetWidth || 320;
      let left = center - ttW / 2;
      if (left < 0) left = 0;
      if (left + ttW > wrapRect.width) left = Math.max(0, wrapRect.width - ttW);
      tt.style.left = left.toFixed(0) + "px";
    }

    function hideBreakdownHover() {
      const bar = document.getElementById("bd-bar");
      const tt = document.getElementById("bd-tooltip");
      bar.classList.remove("is-hovering");
      document.querySelectorAll(".seg").forEach(el => el.classList.remove("is-hovered"));
      tt.classList.remove("show");
    }

    (function bindBreakdownEvents() {
      const bar = document.getElementById("bd-bar");
      document.querySelectorAll(".seg").forEach(seg => {
        seg.addEventListener("mouseenter", () => showBreakdownHover(seg.dataset.seg, seg));
      });
      bar.addEventListener("mouseleave", hideBreakdownHover);
    })();

    function updateBreakdownCaps() {
      const segs = Array.from(document.querySelectorAll("#bd-bar .seg"));
      const visible = [];
      for (let i = 0; i < segs.length; i++) {
        const w = parseFloat(segs[i].style.width || "0");
        const empty = !(w > 0.05);
        segs[i].classList.toggle("seg-empty", empty);
        segs[i].classList.remove("seg-first", "seg-last");
        if (!empty) visible.push(segs[i]);
      }
      if (visible.length > 0) {
        visible[0].classList.add("seg-first");
        visible[visible.length - 1].classList.add("seg-last");
      }
    }

    function renderState(s) {
      if (!s || !s.assessment) return;
      latestState = s;
      const a = s.assessment;
      const bd = s.breakdown || {};
      const cfg = s.config || {};
      if (Date.now() > langSyncPendingUntil && (cfg.language === "en-US" || cfg.language === "zh-CN") && cfg.language !== currentLang) {
        currentLang = cfg.language;
        localStorage.setItem("memora_lang", currentLang);
        applyStaticI18N();
        requestAnimationFrame(() => {
          syncTabSlider();
          syncFilterSlider();
        });
      }
      const act = cfg.actions || {};
      const thr = cfg.thresholds || {};
      const deep = s.deep || {};
      const lgWrap = s.ledger || {};
      const lg = lgWrap.data || {};
      const isGuard = s.mode === "guard";

      document.getElementById("ver-pill").textContent = "v" + (s.version || "0.4.1");
      const adminPill = document.getElementById("admin-pill");
      if (s.is_admin) {
        adminPill.textContent = t("admin_ok");
        adminPill.className = "topbar-badge admin-ok";
      } else {
        adminPill.textContent = t("admin_std");
        adminPill.className = "topbar-badge admin-std";
      }
      document.getElementById("mode-pill").textContent = isGuard ? t("mode_guard_on") : t("mode_guard_off");

      const usedPct = a.total_phys_bytes > 0 ? a.in_use_pct : 0;
      setTweenText("gauge-pct", usedPct.toFixed(1) + "%", "kpi-gauge");

      const fg = document.getElementById("gauge-fg");
      const offset = CIRCUMFERENCE * (1 - Math.max(0, Math.min(100, usedPct)) / 100);
      fg.style.strokeDashoffset = offset.toFixed(2);
      fg.style.stroke = a.smart_tier >= 3 ? "#ef4444" : (a.smart_tier === 2 ? "#f59e0b" : "#10b981");

      setTweenText("hero-used", fmtBytes(a.in_use_bytes), "kpi-used");
      document.getElementById("hero-total").textContent = t("hero_used_lbl", { tot: fmtBytes(a.total_phys_bytes) });
      setTweenText("hero-avail", fmtBytes(a.avail_phys_bytes), "kpi-avail");

      const tierPill = document.getElementById("tier-pill");
      tierPill.textContent = translateSmartLabel(a.smart_label);
      tierPill.className = "pill " + (a.smart_tier >= 3 ? "pill-red" : (a.smart_tier === 2 ? "pill-amber" : "pill-green"));

      const gamePill = document.getElementById("game-pill");
      if (a.fullscreen_quiet) {
        gamePill.textContent = t("game_quieting", { label: translateFullscreenLabel(a.fullscreen_label) });
        gamePill.className = "pill pill-amber";
      } else {
        gamePill.textContent = t("game_ready");
        gamePill.className = "pill pill-slate";
      }
      document.getElementById("family-pill").textContent = t("family_protected", { n: a.family_protected || 0 });
      document.getElementById("self-pill").textContent = t("self_stats", { ws: fmtBytes(s.self_ws_bytes), hd: s.self_handles || 0 });

      const pulsePill = document.getElementById("pulse-pill");
      if (pulsePill) {
        const isEnNow = currentLang === "en-US";
        if (isGuard && (a.afk_frozen_count || 0) > 0) {
          pulsePill.style.display = "inline-flex";
          pulsePill.className = "pill pill-violet";
          pulsePill.textContent = isEnNow
            ? ("Pulse-Gated " + a.afk_frozen_count + " · 80ms Wake")
            : ("脉冲拦截 " + a.afk_frozen_count + " 源 · 80ms 秒醒");
        } else if (isGuard && (a.soft_capped_count || 0) > 0) {
          pulsePill.style.display = "inline-flex";
          pulsePill.className = "pill pill-blue";
          pulsePill.textContent = isEnNow
            ? ("Soft WS Capped: " + a.soft_capped_count)
            : ("软配额控温 " + a.soft_capped_count + " 项");
        } else {
          pulsePill.style.display = "none";
        }
      }

      syncModeSwitchUI(isGuard);

      const baseEl = document.getElementById("baseline-pill");
      if (bd.zombie_leak_bytes >= 4 * 1073741824 && deep.conflict_pending_reboot) {
        baseEl.textContent = t("baseline_reboot", { size: fmtBytes(bd.zombie_leak_bytes) });
        baseEl.style.color = "#b45309";
        baseEl.style.borderColor = "#fde68a";
        baseEl.style.background = "#fffbeb";
      } else {
        baseEl.style.color = "";
        baseEl.style.borderColor = "";
        baseEl.style.background = "";
        if (isGuard) {
          baseEl.textContent = t("baseline_managed", { n: a.soft_managed || 0 });
        } else {
          baseEl.textContent = t("baseline_closed");
        }
      }

      const upd = s.updated_at ? new Date(s.updated_at).toLocaleTimeString() : "--";
      document.getElementById("sync-note").textContent = t("sync_note", { time: upd });

      // Commit + page list header
      document.getElementById("proc-count-pill").textContent = t("active_procs", { n: a.process_count || 0 });
      const isEn = currentLang === "en-US";
      const lblCommit = isEn ? "Commit " : "提交 ";
      const lblKern = isEn ? " · Kernel Pool " : " · 内核池 ";
      const lblStandby = isEn ? " · Standby " : " · 待机缓存 ";
      const lblMod = isEn ? " · Modified " : " · 已修改 ";
      const cPct = a.commit_pct || ((a.total_commit_bytes > 0) ? ((a.commit_bytes || 0) * 100 / a.total_commit_bytes) : 0);
      const cCls = cPct >= 92 ? "hl-red" : (cPct >= 85 ? "hl-amber" : "hl-blue");
      const cPctTxt = cPct >= 80 ? (" (" + cPct.toFixed(0) + "%)") : "";
      setTweenHTML("commit-summary",
        lblCommit + hlNum(fmtBytes(a.commit_bytes) + cPctTxt, cCls, "sum-commit") + " / " + fmtBytes(a.total_commit_bytes) +
        lblKern + hlNum(fmtBytes(a.kernel_total_bytes), "hl-amber", "sum-kern") +
        lblStandby + hlNum(fmtBytes(a.standby_bytes), "hl-emerald", "sum-standby") +
        lblMod + fmtBytes(a.modified_bytes)
      );

      // Adaptive 5-color Breakdown Bar & Legends (adapts Slot 2 between WSL2/Vid and Idle Background WS)
      const total = bd.total_bytes || a.total_phys_bytes || 1;
      const pctOf = v => Math.max(0, Math.min(100, (v || 0) * 100 / total));
      const isVidMode = bd.slot2_mode === "vid";
      const slot1Bytes = isVidMode ? (bd.app_private_ws_bytes || 0) : (bd.active_app_ws_bytes != null ? bd.active_app_ws_bytes : (bd.app_private_ws_bytes || 0));
      const slot2Bytes = isVidMode ? (bd.vid_bytes || 0) : ((bd.idle_app_ws_bytes || 0) + (bd.vid_bytes || 0));

      document.getElementById("seg-apps").style.width = pctOf(slot1Bytes).toFixed(2) + "%";
      document.getElementById("seg-vid").style.width = pctOf(slot2Bytes).toFixed(2) + "%";
      document.getElementById("seg-zombie").style.width = pctOf(bd.zombie_leak_bytes).toFixed(2) + "%";
      document.getElementById("seg-kernel").style.width = pctOf(bd.kernel_driver_bytes).toFixed(2) + "%";
      document.getElementById("seg-avail").style.width = pctOf(bd.avail_bytes).toFixed(2) + "%";
      updateBreakdownCaps();

      const lblApps = document.getElementById("bd-apps-label");
      const lblVid = document.getElementById("bd-vid-label");
      if (lblApps) lblApps.textContent = isVidMode ? t("bd_apps_single") : t("bd_apps_active");
      if (lblVid) lblVid.textContent = isVidMode ? t("bd_vid_label") : t("bd_idle_label");

      setTweenText("bd-apps-val", fmtBytes(slot1Bytes), "bd-apps");
      document.getElementById("bd-apps-pct").textContent = pctOf(slot1Bytes).toFixed(1) + (isVidMode ? t("bd_pct_app_single") : t("bd_pct_app_active"));
      setTweenText("bd-vid-val", fmtBytes(slot2Bytes), "bd-vid");
      document.getElementById("bd-vid-pct").textContent = pctOf(slot2Bytes).toFixed(1) + (isVidMode ? t("bd_pct_vid") : t("bd_pct_idle"));
      setTweenText("bd-zombie-val", fmtBytes(bd.zombie_leak_bytes), "bd-zombie");
      document.getElementById("bd-zombie-pct").textContent = pctOf(bd.zombie_leak_bytes).toFixed(1) + t("bd_pct_zombie");
      setTweenText("bd-kernel-val", fmtBytes(bd.kernel_driver_bytes), "bd-kernel");
      document.getElementById("bd-kernel-pct").textContent = pctOf(bd.kernel_driver_bytes).toFixed(1) + t("bd_pct_kernel");
      setTweenText("bd-avail-val", fmtBytes(bd.avail_bytes), "bd-avail");
      document.getElementById("bd-avail-pct").textContent = pctOf(bd.avail_bytes).toFixed(1) + t("bd_pct_avail");

      // Sparklines
      const hist = s.history || [];
      const spawnUnit = isEn ? " /min" : " /分";
      setTweenText("sp-use-val", usedPct.toFixed(1) + "%", "sp-use");
      setTweenText("sp-apps-val", fmtBytes(bd.app_private_ws_bytes), "sp-apps");
      setTweenText("sp-spawn-val", Math.round(a.spawn_rate_per_min || 0) + spawnUnit, "sp-spawn");
      setTweenText("sp-avail-val", fmtBytes(a.avail_phys_bytes), "sp-avail");
      renderSparkline("sp-use", hist.map(p => p.in_use_pct), "#2563eb", "rgba(37,99,235,0.12)");
      renderSparkline("sp-apps", hist.map(p => p.private_ws_gb), "#7c3aed", "rgba(124,58,237,0.12)");
      renderSparkline("sp-spawn", hist.map(p => p.spawn_rate), "#f59e0b", "rgba(245,158,11,0.14)");
      renderSparkline("sp-avail", hist.map(p => p.avail_gb), "#10b981", "rgba(16,185,129,0.12)");

      // Smart scheduling switches with highlighted animated numbers
      document.getElementById("chk-softprio").checked = !!act.soft_memory_priority;
      document.getElementById("sw-smart").checked = !!act.smart_memory_schedule;
      document.getElementById("sw-eco").checked = !!act.eco_qos_background;
      document.getElementById("sw-storm").checked = !!act.suppress_spawn_storm;
      document.getElementById("sw-standby").checked = !!act.purge_standby;
      document.getElementById("sw-full").checked = !!thr.quiet_on_fullscreen;
      const edgeOn = act.edge_horizon !== false;
      document.getElementById("sw-edge").checked = edgeOn;
      const startupOn = !!s.startup_enabled;
      const swStartup = document.getElementById("sw-startup");
      if (swStartup) swStartup.checked = startupOn;

      document.getElementById("dot-smart").classList.toggle("off", !isGuard || !act.smart_memory_schedule);
      document.getElementById("dot-eco").classList.toggle("off", !isGuard || !act.eco_qos_background);
      document.getElementById("dot-storm").classList.toggle("off", !isGuard || !act.suppress_spawn_storm);
      document.getElementById("dot-standby").classList.toggle("off", !isGuard || !act.purge_standby);
      document.getElementById("dot-full").classList.toggle("off", !thr.quiet_on_fullscreen);
      document.getElementById("dot-edge").classList.toggle("off", !edgeOn);
      const dotStartup = document.getElementById("dot-startup");
      if (dotStartup) dotStartup.classList.toggle("off", !startupOn);

      const ew = cfg.edge_widget || {};
      const sideLabel = ew.side === "right" ? t("pill_edge_right") : t("pill_edge_left");
      const pillEdge = document.getElementById("pill-edge-side");
      if (pillEdge) {
        pillEdge.textContent = edgeOn ? sideLabel : t("pill_edge_hidden");
        pillEdge.className = "pill " + (edgeOn ? "pill-blue" : "pill-slate");
      }

      const autoLearn = !!act.auto_learn_storm_list;
      const pillAuto = document.getElementById("pill-autolearn");
      pillAuto.textContent = autoLearn ? t("pill_autolearn_on") : t("pill_autolearn_off");
      pillAuto.className = "pill " + (autoLearn ? "pill-blue" : "pill-slate");

      const btnAuto = document.getElementById("btn-autolearn");
      const btnAutoTxt = document.getElementById("btn-autolearn-txt");
      if (btnAutoTxt) btnAutoTxt.textContent = autoLearn ? t("btn_autolearn_on") : t("btn_autolearn_off");
      btnAuto.className = "btn-sm " + (autoLearn ? "btn-auto-on" : "");

      const adaptCnt = (a.adaptive_cooldown_procs || []).length;
      const adaptNote = adaptCnt > 0 ? (isEn ? (" · Anti-rebound active for " + hlNum(adaptCnt + " procs", "hl-violet", "adapt-cnt")) : (" · 已防反扑自校准 " + hlNum(adaptCnt + " 项", "hl-violet", "adapt-cnt"))) : "";
      const leakBackoffNote = a.kernel_leak_backoff ? (isEn ? (" · " + hlNum("Leak Anti-Thrash Backoff", "hl-amber", "lk-bo")) : (" · " + hlNum("内核泄漏防抖退避", "hl-amber", "lk-bo"))) : "";

      setTweenHTML("desc-smart", !isGuard
        ? (isEn ? "Smart dispatch disabled (all managed procs restored to default OS priority, passive observation only)" : "智能调度已关闭（已恢复全部受管进程默认优先级，当前仅保持采样分析）")
        : (act.smart_memory_schedule
          ? (isEn ? ("Smart dispatch active (Current " + hlNum(translateSmartLabel(a.smart_label), "hl-emerald", "tier-lbl") + "), cumulative dynamic savings: " + hlNum(fmtMB(lg.dynamic_reclaimed_mb || 0), "hl-blue", "dyn-mb") + adaptNote + leakBackoffNote)
                  : ("智能调度运行中（当前 " + hlNum(a.smart_label || "一级 · 轻度巡航", "hl-emerald", "tier-lbl") + "），累计动态调节 " + hlNum(fmtMB(lg.dynamic_reclaimed_mb || 0), "hl-blue", "dyn-mb") + adaptNote + leakBackoffNote))
          : (isEn ? "Smart dispatch switch disabled" : "智能调度开关已关闭")));

      setTweenHTML("desc-eco", !isGuard
        ? (isEn ? "Dispatch disabled: foreground and background processes scheduled at native OS priority" : "当前已关闭调度，前台与后台进程均按 Windows 原生优先级调度")
        : (act.eco_qos_background
          ? (isEn ? ("Background CPU / EcoQoS active: gently managing " + hlNum((a.soft_managed || 0) + " idle procs", "hl-indigo", "soft-cnt") + " off-foreground")
                  : ("后台 CPU / EcoQoS 已启用，当前正在温和托管 " + hlNum((a.soft_managed || 0) + " 个", "hl-indigo", "soft-cnt") + " 非前沿闲置进程"))
          : (isEn ? "Background EcoQoS scheduling disabled (default OS priority restored)" : "后台 EcoQoS 调度已关闭（已恢复全部受管进程默认优先级）")));

      const afkCnt = a.afk_frozen_count || 0;
      const afkNote = afkCnt > 0
        ? (isEn ? (" · " + hlNum("Pulse-Gated: " + afkCnt + " spawners (80ms focus wake)", "hl-violet", "afk-cnt"))
                : (" · " + hlNum("已脉冲门控拦截 " + afkCnt + " 个派生源 (切回前台 80ms 秒醒)", "hl-violet", "afk-cnt")))
        : (isEn ? " · Auto pulse-gates off-foreground/idle spawners (-97% spawns)" : " · 全自动离焦/闲置脉冲门控（削减 97% 僵尸派生）");

      setTweenHTML("desc-storm", !isGuard
        ? (isEn ? "Dispatch disabled (auto-throttling on spawn storm hosts stopped)" : "当前已关闭调度（停止自动对后台派生宿主降级）")
        : (act.suppress_spawn_storm
          ? (isEn ? ("Spawn storm suppression active (Current rate " + hlNum(Math.round(a.spawn_rate_per_min || 0) + " /min", "hl-amber", "spawn-rt") + "), suppressed " + hlNum((lg.storm_suppressions || 0) + " times", "hl-red", "storm-cnt") + ", persistent list " + hlNum((cfg.suppressed_spawners || []).length + " items", "hl-blue", "list-cnt") + afkNote)
                  : ("派生风暴压制已启用（当前派生速率 " + hlNum(Math.round(a.spawn_rate_per_min || 0) + " 个/分", "hl-amber", "spawn-rt") + "），已压制 " + hlNum((lg.storm_suppressions || 0) + " 次", "hl-red", "storm-cnt") + "，长期名单 " + hlNum((cfg.suppressed_spawners || []).length + " 项", "hl-blue", "list-cnt") + afkNote) )
          : (isEn ? "Spawn storm suppression disabled (rapid child spawner hosts will not be throttled)" : "派生风暴压制已关闭（高频拉起短命子进程的后台宿主将不被自动降级）")));

      setTweenHTML("desc-standby", !isGuard
        ? (isEn ? "Standby cache left entirely to Windows native eviction" : "待机缓存交由 Windows 原生淘汰")
        : (act.purge_standby
          ? (isEn ? ("Standby and modified page flush active (flushes cold standby pages under high memory pressure, current standby: " + hlNum(fmtBytes(a.standby_bytes), "hl-blue", "standby-sz") + ")")
                  : ("待机页与修改页清洗已启用（高压档自动清理低优先级待机缓存，当前待机 " + hlNum(fmtBytes(a.standby_bytes), "hl-blue", "standby-sz") + "）"))
          : (isEn ? "Standby cache flush disabled (delegated entirely to Windows memory manager)" : "待机缓存清洗已关闭（全权交由 Windows 内存管理器自行淘汰）")));

      setTweenHTML("desc-full", thr.quiet_on_fullscreen
        ? (isEn ? ("Fullscreen quiet escort active, bypassed true fullscreen scenarios " + hlNum((lg.fullscreen_skips || 0) + " times", "hl-violet", "full-skips"))
                : ("全屏免打扰已启用，已累计避让真全屏独占场景 " + hlNum((lg.fullscreen_skips || 0) + " 次", "hl-violet", "full-skips")))
        : (isEn ? "Fullscreen quiet escort disabled (continues light scheduling even during games)" : "全屏免打扰已关闭（即使全屏游戏也会继续常规轻度调度）"));

      setTweenHTML("desc-edge", !edgeOn
        ? (isEn ? "Edge Horizon disabled (toggle here or right-click tray icon)" : "贴边真相光尺已关闭（可随时在此开启或右键系统托盘切换）")
        : (a.fullscreen_quiet && thr.quiet_on_fullscreen
          ? (isEn ? "Edge Horizon enabled (detected fullscreen foreground, automatically hidden)" : "贴边真相光尺已开启（检测到全屏独占前景，当前自动静音隐身）")
          : (isEn ? ("Edge Horizon active (" + sideLabel + " · height " + hlNum(Math.round((ew.y_percent || 0.22) * 100) + "%", "hl-blue", "edge-y") + "); hover to expand CPU/GPU temp & deep relief circle; drag freely to dock")
                  : ("贴边真相光尺运行中（" + sideLabel + " · 高度 " + hlNum(Math.round((ew.y_percent || 0.22) * 100) + "%", "hl-blue", "edge-y") + "）；悬停展开 CPU/GPU 温度与深释圆环，支持全屏自由拖拽与松手自动贴边"))));

      const startupPill = document.getElementById("pill-startup-mode");
      if (startupPill) {
        if (startupOn) {
          startupPill.style.display = "inline-block";
          if (s.startup_mode === "task_admin") {
            startupPill.className = "pill pill-green";
            startupPill.textContent = isEn ? "Elevated · No UAC" : "管理员免 UAC";
          } else {
            startupPill.className = "pill pill-blue";
            startupPill.textContent = isEn ? "User Run" : "注册表自启";
          }
        } else {
          startupPill.style.display = "none";
        }
      }
      const descStartup = document.getElementById("desc-startup");
      if (descStartup) {
        setTweenHTML("desc-startup", startupOn
          ? (s.startup_mode === "task_admin"
            ? (isEn ? "Enabled via elevated Scheduled Task: launches silently to system tray at Windows logon with zero UAC prompt or console flash." : "已开启（管理员计划任务）：登录 Windows 时免 UAC 静默进入系统托盘，零终端弹窗。")
            : (isEn ? "Enabled via User Run key: launches silently to system tray at Windows logon with zero console flash." : "已开启（当前用户注册表）：登录 Windows 时静默进入系统托盘，零终端弹窗。"))
          : (isEn ? "Disabled: MEMORA will not start automatically when Windows boots." : "已关闭：开机时不会自动启动 MEMORA（已清理系统自启项）。"));
      }

      // Tab 2: Truth cards, storm chips, spawner table
      const alertCount = renderDiagCards(deep, bd, a, s.is_admin, s.leak_forecast || {});
      const badgeTruth = document.getElementById("tab-badge-truth");
      if (alertCount > 0) {
        badgeTruth.textContent = t("badge_truth_alerts", { n: alertCount });
        badgeTruth.className = "tab-count alert";
      } else {
        badgeTruth.textContent = t("badge_truth_healthy");
        badgeTruth.className = "tab-count";
      }
      renderStormChips(cfg.suppressed_spawners || []);
      renderBurstSpawners(a.burst_spawners || [], a.afk_frozen_names || [], !!a.git_direct_optimized, !!a.etw_active);
      renderSpawners(a.top_spawners || [], cfg.suppressed_spawners || [], a.afk_frozen_names || []);

      // Tab 3: Custom-drawn managed processes + journal
      const managedList = s.managed_processes || [];
      document.getElementById("tab-badge-managed").textContent = String(managedList.length);
      renderManagedFiltered();
      renderJournal(s.recent_journal || []);

      // Tab 4: Ledger
      const unitHours = isEn ? " hrs" : " 小时";
      const unitTimes = isEn ? " times" : " 次";
      const unitProcs = isEn ? " procs" : " 个";
      setTweenHTML("lg-hours", hlNum(((lg.total_guard_seconds || 0) / 3600).toFixed(1) + unitHours, "hl-blue", "lg-h"));
      setTweenHTML("lg-restraint", hlNum((lgWrap.restraint_rate != null ? lgWrap.restraint_rate : 100).toFixed(1) + "%", "hl-emerald", "lg-r"));
      setTweenHTML("lg-dyn", hlNum(fmtMB(lg.dynamic_reclaimed_mb || 0), "hl-blue", "lg-d"));
      setTweenHTML("lg-peaks", hlNum((lg.peak_saves || 0) + " / " + (lg.trim_actions || 0) + unitTimes, "hl-amber", "lg-p"));
      setTweenHTML("lg-full", hlNum((lg.fullscreen_skips || 0) + unitTimes, "hl-violet", "lg-f"));
      setTweenHTML("lg-orphan", hlNum((lg.orphans_detected || 0) + unitProcs, "hl-indigo", "lg-o"));
      setTweenHTML("lg-storm", hlNum((lg.storm_suppressions || 0) + unitTimes, "hl-red", "lg-s"));
      setTweenHTML("lg-leak", hlNum((lg.kernel_leak_observations || 0) + unitTimes, "hl-red", "lg-l"));
      if (lg.last_kernel_leak_desc) {
        document.getElementById("lg-leak-desc").textContent = t("lg_leak_recent", { desc: lg.last_kernel_leak_desc });
      }
      renderBaselines(lg.daily_baselines || [], s.baseline_comparison || {});
      renderBloatCulprits(s.bloat_culprits || []);

      if (s.pending_pick && s.pending_pick_id && s.pending_pick_id !== lastConsumedPickID) {
        lastConsumedPickID = s.pending_pick_id;
        switchTab("managed");
        openPickModal(s.pending_pick);
        api("/api/pick-clear", "POST", { id: s.pending_pick_id }).catch(() => {});
      }

      flushNumericTweens();
      syncTabSlider();
    }

    function renderDiagCards(deep, bd, a, isAdmin, forecast) {
      const box = document.getElementById("diag-cards");
      const cards = [];
      let alertCount = 0;
      const isEn = currentLang === "en-US";
      const leak = deep.kernel_leak || {};
      const extras = deep.extras || {};
      const fc = forecast || {};

      if (leak.suspected || bd.zombie_leak_bytes > 512 * 1048576 || (deep.handle_leakers || []).length > 0) {
        alertCount++;
        const allTags = (deep.top_nonpaged_tags || []).concat(deep.top_paged_tags || []);
        allTags.sort((x, y) => {
          const xd = (x.drivers && x.drivers.length) ? 1 : 0;
          const yd = (y.drivers && y.drivers.length) ? 1 : 0;
          if (xd !== yd) return yd - xd;
          const xa = (x.active || 0) >= 100000 ? 1 : 0;
          const ya = (y.active || 0) >= 100000 ? 1 : 0;
          if (xa !== ya) return ya - xa;
          return (y.bytes || 0) - (x.bytes || 0);
        });
        const findings = allTags.slice(0, 6)
          .map(t => {
            const actNote = (t.active || 0) >= 10000 ? (", " + t.active + (isEn ? " objs" : "对象")) : "";
            const drvNote = (t.drivers && t.drivers.length) ? (" → " + esc(t.drivers.join(","))) : "";
            return esc(t.tag) + "(" + fmtBytes(t.bytes) + actNote + drvNote + ")";
          })
          .join(isEn ? "; " : "；");

        const hasLenovoConflict = !!(deep.has_lenovo_conflict_drv);
        const hasDualHuorong = hasLenovoConflict && allTags.some(t => {
          const drvs = (t.drivers || []).map(d => String(d).toLowerCase());
          const hasLnv = drvs.some(d => d.indexOf("lnvscenter") >= 0 || d.indexOf("lrtp") >= 0 || d.indexOf("netrtp") >= 0);
          const hasSysdiag = drvs.some(d => d.indexOf("sysdiag") >= 0);
          return (t.tag === "cckT" && hasLnv) || (hasLnv && hasSysdiag);
        });

        const mitigated = !!(deep.conflict_mitigated);
        const pendingReboot = !!(deep.conflict_pending_reboot);
        const svcChips = (deep.conflict_services || [])
          .filter(s => s && s.exists)
          .map(s => {
            const st = s.running
              ? (isEn ? "Running" : "运行中")
              : ((isEn ? "Stopped(" : "已停止(") + esc(s.start_type || "--") + ")");
            return "<code>" + esc(s.name) + ": " + st + "</code>";
          })
          .join(" ");

        const leakers = deep.handle_leakers || [];
        const leakerStr = leakers.map(g => esc(g.name) + " (" + (g.handles || 0) + (isEn ? " handles)" : " 句柄)")).join(isEn ? ", " : "、");

        // Find any resettable high-handle service leaker (e.g. ESurfingSvr >= 5000 handles)
        const resettableSvcs = [];
        leakers.forEach(g => {
          const low = String(g.name || "").toLowerCase();
          if (low === "esurfingsvr.exe" && (g.handles || 0) >= 5000) {
            resettableSvcs.push({ svc: "ESurfingSvr", label: "ESurfingSvr (" + g.handles + (isEn ? " handles)" : " 句柄)") });
          } else if (low === "lenovosmartservice.exe" && (g.handles || 0) >= 3000) {
            resettableSvcs.push({ svc: "LenovoSmartService", label: "LenovoSmartService" });
          }
        });

        const extraDiag = [];

        // Bleed rate & exhaustion ETA forecast banner (Item 4)
        if (fc.active && fc.proc_obj_rate_per_hour > 0) {
          const objRate = Math.round(fc.proc_obj_rate_per_hour);
          const mbRate = Math.round(fc.leak_mb_per_hour || 0);
          let etaTxt = "";
          if (fc.already_critical) {
            etaTxt = isEn
              ? "<b>Already past 90% saturation — reboot recommended</b>"
              : "<b>已跌破 90% 挤兑线，建议择机重启清零</b>";
          } else if (fc.eta_hours > 0) {
            etaTxt = isEn
              ? ("Est. <b>~" + fc.eta_hours.toFixed(1) + "h</b> until 90% saturation")
              : ("预计约 <b>" + fc.eta_hours.toFixed(1) + " 小时</b>后触及 90% 挤兑线");
          }
          const fcLine = isEn
            ? ("<b>Ring-0 Bleed Forecast</b>: <code>+" + objRate + " objs/hr</code> (≈ <code>+" + mbRate + " MB/hr</code>)" + (etaTxt ? (" · " + etaTxt) : ""))
            : ("<b>内核失血速率预警</b>：<code>+" + objRate + " 对象/时</code>（实测 ≈ <code>+" + mbRate + " MB/时</code>）" + (etaTxt ? (" · " + etaTxt) : ""));
          extraDiag.push('<div style="margin:4px 0;padding:5px 8px;border-radius:7px;background:rgba(220,38,38,0.08);border:1px solid rgba(220,38,38,0.22);color:#991b1b">' + fcLine + '</div>');
        }

        if (pendingReboot) {
          extraDiag.push(isEn
            ? ("<b>Conflict Driver Disabled (Start=4)</b>: Legacy kernel hooks from earlier boot still lock ~<b>" + fmtBytes(bd.zombie_leak_bytes) + "</b>. <b>Reboot once to fully reclaim this memory</b>;")
            : ("<b>冲突驱动自启已永久关闭 (Start=4)</b>：因本机已连续运行多日未重启，本次开机初期驻留的内核钩子仍锁死约 <b>" + fmtBytes(bd.zombie_leak_bytes) + "</b> 历史进程对象与 PFN 物理页；<b>择机重启一次电脑即可彻底释放这 " + fmtBytes(bd.zombie_leak_bytes) + " 内存并永久停用该驱动</b>；"));
        } else if (hasDualHuorong && mitigated) {
          extraDiag.push(isEn
            ? "<b>Conflict Driver Mitigated</b>: Lenovo conflict drivers are stopped/disabled; remaining historical <code>EPROCESS</code> objects will clear on next reboot;"
            : "<b>冲突驱动已阻断</b>：联想冲突驱动与宿主服务当前处于停止/禁用状态；下方高占用的历史内核 <code>EPROCESS</code> / 对象残留形成于阻断之前，用户态无法抹除，将在下次电脑重启后清零；");
        } else if (hasDualHuorong) {
          extraDiag.push(isEn
            ? "<b>Kernel Filter Conflict (cckT)</b>: Coexistence of <code>lnvscenter.sys</code> and <code>sysdiag.sys</code> detected, prone to Ring-0 reference leaks;"
            : "<b>内核过滤驱动冲突 (cckT / 安全钩子)</b>：检测到联想内置安全驱动 (<code>lnvscenter.sys</code>) 与独立火绒驱动 (<code>sysdiag.sys</code>) 共存，极易在 Ring 0 导致进程退出引用计数未归零；");
        }

        // Dynamic PE Import Table Process-Hook Driver Audit (Item 2)
        const hookDrvs = (deep.hook_drivers || []).filter(d => d && d.risk_level !== "low");
        if (hookDrvs.length > 0) {
          const rows = hookDrvs.slice(0, 5).map(hd => {
            const rPill = hd.risk_level === "high"
              ? '<span class="pill pill-red" style="padding:0 5px;font-size:10px">' + (isEn ? 'HIGH' : '高危') + '</span>'
              : '<span class="pill pill-amber" style="padding:0 5px;font-size:10px">' + (isEn ? 'MED' : '中危') + '</span>';
            const ver = hd.file_version ? (" v" + esc(hd.file_version)) : "";
            const comp = hd.company ? (" · " + esc(hd.company)) : "";
            const poolInfo = hd.pool_tag
              ? (" · " + (isEn ? "Pool " : "关联池 ") + "<code>" + esc(hd.pool_tag) + "</code>(" + fmtBytes(hd.pool_bytes) + (hd.pool_active >= 1000 ? (", " + hd.pool_active + (isEn ? " objs" : "对象")) : "") + ")")
              : "";
            const hooksShort = (hd.hooks || []).map(h => h
              .replace("PsSetCreateProcessNotifyRoutine", "CreateProcNotify")
              .replace("PsLookupProcessByProcessId", "LookupProcByPID")
              .replace("PsLookupProcessThreadByCid", "LookupProcThread")
              .replace("PsSetLoadImageNotifyRoutine", "LoadImageNotify")
              .replace("ObReferenceObjectByHandle", "ObRefByHandle")
              .replace("ObReferenceObjectByPointer", "ObRefByPtr")
              .replace("PsSetCreateThreadNotifyRoutine", "CreateThreadNotify")
            ).join(", ");
            return '<div style="margin-top:3px">' + rPill + ' <code>' + esc(hd.name) + '</code>' + ver + comp + ' [' + esc(hooksShort) + ']' + poolInfo + '</div>';
          }).join("");
          const hdrTxt = isEn
            ? ("<b>Ring-0 PE Driver Audit (Active Non-Microsoft Process Hooks)</b>" + (!hasLenovoConflict ? " — Lenovo drivers absent; inspect these active kernel hooks:" : ":"))
            : ("<b>本机第三方进程钩子驱动审计 (Ring 0 PE 导入表)</b>" + (!hasLenovoConflict ? "（联想冲突驱动已不存在，请重点二分排查以下仍在运行的进程钩子驱动）：" : "："));
          const sysdiagCckT = hookDrvs.find(hd => String(hd.name || "").toLowerCase() === "sysdiag.sys" && hd.pool_tag === "cckT" && (hd.pool_active || 0) >= 30000);
          const pulseBadge = (a.afk_frozen_count || 0) > 0
            ? (isEn ? (' · <b>Live Pulse Gate Active (' + a.afk_frozen_count + ' background spawners intercepted, 80ms focus wake)</b>')
                    : (' · <b>当前已脉冲门控拦截 ' + a.afk_frozen_count + ' 个后台高频派生源（切回前台 80ms 无感秒醒）</b>'))
            : '';
          const forensicNote = sysdiagCckT
            ? ('<div style="margin-top:5px;padding-top:4px;border-top:1px dashed #cbd5e1;color:#991b1b;font-size:11.5px">' +
               (isEn
                 ? ('<b>Ring-0 Culprit Pinpointed & Auto-Governed</b>: <code>sysdiag.sys</code> (Huorong v' + esc(sysdiagCckT.file_version || '6.0.0.3') + ') holds Ring-0 <code>EPROCESS</code> references on process exit (historical Ring-0 objects cannot be deleted from user mode without BSOD). MEMORA automatically runs <b>24/7 Off-Foreground & Idle Spawn Pulse Governance</b> (-97% to -100% zombie growth) and <b>Continuous Background Thermostat</b>' + pulseBadge + '.')
                 : ('<b>Ring-0 根因锁定与全自动闭环治理</b>：<code>sysdiag.sys</code>（火绒 v' + esc(sysdiagCckT.file_version || '6.0.0.3') + '）在 Ring 0 持有已退出进程引用（已产生的历史内核对象受 Windows PatchGuard 保护无法从用户态强删）；MEMORA 已全自动开启<b>离焦/闲置派生脉冲门控（削减 97%~100% 新增僵尸派生）</b>与<b>后台工作集持续恒温收敛</b>' + pulseBadge + '。')) +
               '</div>')
            : "";
          extraDiag.push('<div style="margin:4px 0;padding:6px 8px;border-radius:7px;background:rgba(15,23,42,0.035);border:1px solid #e2e8f0">' + hdrTxt + rows + forensicNote + '</div>');
        }

        if (leakerStr) {
          extraDiag.push("<b>" + (isEn ? "High-Handle Leak Host" : "高句柄泄漏宿主") + "</b>：" + leakerStr + (isEn ? " (exceeds abnormal handle baseline);" : "（单进程句柄数已超异常基线）；"));
        }
        const detailLines = [];
        if (svcChips) {
          detailLines.push("<div><b>" + (isEn ? "Live Service/Driver State" : "实时服务/驱动状态") + "</b>：" + svcChips + "</div>");
        }
        if (findings) {
          detailLines.push('<div style="margin-top:2px"><b>' + (isEn ? "Top Kernel Pool Tags" : "本机高占用内核池标签") + "</b>：" + findings + "</div>");
        }
        if (detailLines.length > 0) {
          const sumLbl = isEn ? "Show Kernel Pool Tags & Service State Details" : "展开底层内核池标签与宿主服务状态明细";
          const openAttr = window.__kernelDetailsOpen ? ' open' : '';
          extraDiag.push('<details' + openAttr + ' ontoggle="window.__kernelDetailsOpen=this.open" style="margin-top:3px;font-size:11.5px;color:#475569;cursor:pointer"><summary style="font-weight:600;color:#334155;user-select:none">' + sumLbl + '</summary><div style="margin-top:4px;padding:5px 7px;background:rgba(15,23,42,0.03);border-radius:6px;cursor:default">' + detailLines.join("") + '</div></details>');
        }

        const privTip = (isAdmin === false) ? (isEn ? " (UAC prompt if elevation needed)" : "（若需提权将自动请求 UAC）") : "";
        const actionBtns = [];
        if (hasLenovoConflict) {
          if (mitigated) {
            actionBtns.push('<button class="btn-sm" id="btn-fix-kernel-leak" onclick="doFixKernelLeak()">' + SVG.wrench + '<span>' + (isEn ? 'Re-Verify & Deep Reclaim (No Reboot)' : '再次校验并免重启深度释压') + '</span></button>');
          } else {
            actionBtns.push('<button class="btn-sm btn-danger" id="btn-fix-kernel-leak" onclick="doFixKernelLeak()">' + SVG.wrench + '<span>' + (isEn ? 'Block Conflict Drivers & Deep Reclaim' : '一键阻断冲突驱动并深度释压') + '</span></button>');
          }
        } else {
          actionBtns.push('<button class="btn-sm btn-danger" id="btn-fix-kernel-leak" onclick="doFixKernelLeak()">' + SVG.wrench + '<span>' + (isEn ? 'Hot-Unload Idle Drivers & Deep Reclaim (No Reboot)' : '一键热卸载闲置驱动并深度释压（免重启）') + '</span></button>');
        }
        resettableSvcs.forEach(item => {
          actionBtns.push('<button class="btn-sm btn-danger" onclick="doResetLeaker(\'' + esc(item.svc) + '\')">' + SVG.wrench + '<span>' + (isEn ? ('Reset Service: ' + esc(item.label)) : ('单点重置高句柄服务: ' + esc(item.label))) + '</span></button>');
        });
        if (!hasLenovoConflict && resettableSvcs.length === 0 && leakers.length > 0) {
          actionBtns.push('<button class="btn-sm btn-danger" onclick="doSuppressStorms()">' + SVG.zap + '<span>' + (isEn ? 'Throttle High-Handle Hosts' : '立即压制高句柄泄漏宿主') + '</span></button>');
        }
        actionBtns.push('<button class="btn-sm" onclick="doDeepScan()">' + SVG.search + '<span>' + (isEn ? 'Rescan Drivers (.sys)' : '重新扫描本机驱动 (.sys)') + '</span></button>');
        actionBtns.push('<button class="btn-sm" id="btn-probe-kernel-leak" onclick="doProbeKernelLeak()">' + SVG.zap + '<span>' + (isEn ? '5s Kernel Release Self-Test' : '5秒实测内核回收率') + '</span></button>');

        if (window.__lastKernelProbe) {
          const kp = window.__lastKernelProbe;
          const kpBg = kp.healthy ? "#ecfdf5" : "#fef2f2";
          const kpBorder = kp.healthy ? "#a7f3d0" : "#fecaca";
          const kpColor = kp.healthy ? "#065f46" : "#991b1b";
          const kpMeta = isEn
            ? ("Proc Tag: " + (kp.before_allocs || 0) + "/" + (kp.before_frees || 0) + " -> " + (kp.after_allocs || 0) + "/" + (kp.after_frees || 0) + " (+" + (kp.delta_allocs || 0) + " allocs, +" + (kp.delta_frees || 0) + " frees, " + Number(kp.release_rate_pct || 0).toFixed(1) + "% released)")
            : ("Proc 池实测增量：" + (kp.before_allocs || 0) + "/" + (kp.before_frees || 0) + " → " + (kp.after_allocs || 0) + "/" + (kp.after_frees || 0) + "（新增 " + (kp.delta_allocs || 0) + " 次分配，仅释放 " + (kp.delta_frees || 0) + " 次，回收率 " + Number(kp.release_rate_pct || 0).toFixed(1) + "%）");
          extraDiag.push('<div style="margin-top:6px;padding:6px 8px;border-radius:7px;background:' + kpBg + ';border:1px solid ' + kpBorder + ';color:' + kpColor + ';font-size:11.5px;line-height:1.45"><b>' + esc(kp.verdict || "") + '</b><div style="margin-top:2px;opacity:0.9">' + esc(kpMeta) + '</div></div>');
        }

        const boxCls = mitigated ? "alert-amber" : "alert-red";
        const pillCls = mitigated ? "pill-amber" : "pill-red";
        const titleTxt = mitigated
          ? (isEn ? "Root Cause 1: Conflict Mitigated · Historical Residues Pending Reboot" : "根因 1：冲突源头已阻断 · 历史内核残留待重启清零")
          : (isEn ? "Root Cause 1: Kernel Object / Handle Pool Leak Attribution" : "根因 1：内核对象 / 句柄泄漏归因");
        const procLine = isEn
          ? ("    Alive kernel Process objects: <b>" + (leak.process_objects || 0) + "</b> vs active processes: <b>" + (leak.active_processes || a.process_count || 0) + "</b> (Direct pool: <b>" + fmtBytes(leak.related_pool_bytes) + "</b>; Alloc/Free: <b>" + (leak.proc_tag_allocs || 0) + " / " + (leak.proc_tag_frees || 0) + "</b>).")
          : ("    内核存活 Process 对象 <b>" + (leak.process_objects || 0) + "</b> 个 vs 真实活跃进程 <b>" + (leak.active_processes || a.process_count || 0) + "</b> 个（直连内核池 <b>" + fmtBytes(leak.related_pool_bytes) + "</b>；Proc 分配/释放 <b>" + (leak.proc_tag_allocs || 0) + " / " + (leak.proc_tag_frees || 0) + "</b>）。");
        const descLine = mitigated
          ? (isEn
              ? ("    Boot protection is active; remaining <b>" + (leak.process_objects || 0) + "</b> zombie Process objects will clear after next reboot.")
              : ("    已开启开机自动静默压制；当前残留的 <b>" + (leak.process_objects || 0) + "</b> 个内核 Process 对象会在下次重启后释放。"))
          : (isEn
              ? ("    When Ring-0 driver hooks omit <code>ObDereferenceObject</code> on process exit, zombie <code>EPROCESS</code> structures and page tables cannot be freed from user mode — isolate the leaking driver above and reboot" + privTip + ".")
              : ("    当第三方驱动过滤钩子在 Ring 0 未正确释放引用计数或后台进程疯狂泄漏句柄时，已退出的 EPROCESS 与物理页表无法被用户态强行抹除，需排查上方高危进程钩子驱动并择机重启清理" + privTip + "。"));

        cards.push([
          '<div class="alert-box spot-surface spot-sm ' + boxCls + '">',
          '  <div class="alert-title">',
          '    <span class="alert-title-l">' + SVG.alert + '<span>' + titleTxt + '</span></span>',
          '    <span class="pill ' + pillCls + '">' + fmtBytes(bd.zombie_leak_bytes) + '</span>',
          '  </div>',
          '  <div class="alert-body">',
          procLine + '<br/>',
          descLine + '<br/>',
          extraDiag.join("<br/>"),
          '  </div>',
          '  <div class="alert-actions">',
          actionBtns.join(""),
          '  </div>',
          '</div>'
        ].join(""));
      }

      if ((extras.has_vid && extras.vid_bytes > 256 * 1048576) || bd.vid_bytes > 256 * 1048576) {
        alertCount++;
        const vBytes = extras.vid_bytes || bd.vid_bytes || 0;
        cards.push([
          '<div class="alert-box spot-surface spot-sm alert-violet">',
          '  <div class="alert-title">',
          '    <span class="alert-title-l">' + SVG.box + '<span>' + (isEn ? 'Virtualization / WSL2 Locked Physical Pages (Vid)' : '虚拟化 / WSL2 容器物理锁页 (Vid)') + '</span></span>',
          '    <span class="pill pill-violet">' + fmtBytes(vBytes) + '</span>',
          '  </div>',
          '  <div class="alert-body">',
          isEn
            ? ('    <code>vmmemWSL</code> currently locks <b>' + fmtBytes(vBytes) + '</b> in physical RAM. Reclaim Linux caches or shut down WSL2 below without rebooting.')
            : ('    <code>vmmemWSL</code> 当前在物理内存中硬性锁定 <b>' + fmtBytes(vBytes) + '</b>。若当前未使用 Linux 子系统或 Docker 容器，点击下方按钮可<b>免重启</b>立即归还全部虚机内存。'),
          '  </div>',
          '  <div class="alert-actions">',
          '    <button class="btn-sm" onclick="doWSLReclaim()">' + SVG.zap + '<span>' + (isEn ? 'Drop Linux Page Cache (Keep Containers)' : '温和释放 Linux 页缓存 (不停容器)') + '</span></button>',
          '    <button class="btn-sm btn-violet" onclick="doWSLShutdown()">' + SVG.zap + '<span>' + (isEn ? 'Shutdown WSL2 & Reclaim All' : '关闭 WSL2 归还全部锁页') + '</span></button>',
          '  </div>',
          '</div>'
        ].join(""));
      }

      // Universal Multi-Process / Electron / WebView2 Cluster Sprawl Check
      const multiClusters = (deep.proc_groups || []).filter(g => g.count >= 4 && g.private_ws_bytes >= 300 * 1048576);
      const multiTotal = multiClusters.reduce((acc, g) => acc + (g.private_ws_bytes || 0), 0);
      if (multiClusters.length > 0 && (multiTotal >= 1536 * 1048576 || (a.in_use_pct || 0) >= 72)) {
        const isHighMulti = (a.in_use_pct || 0) >= 72 || multiTotal >= 4096 * 1048576;
        if (isHighMulti) alertCount++;
        const topClusters = multiClusters.slice(0, 4)
          .map(g => '<span class="mini-proc-cell">' + miniProcIconHTML(0, g.name) + '<b>' + esc(g.name) + '</b></span>×' + g.count + " (" + fmtBytes(g.private_ws_bytes) + ")")
          .join(isEn ? ", " : "、");
        cards.push([
          '<div class="alert-box spot-surface spot-sm ' + (isHighMulti ? 'alert-amber' : '') + '" style="' + (isHighMulti ? '' : 'border-color:#bfdbfe;background:#f8fafc') + '">',
          '  <div class="alert-title">',
          '    <span class="alert-title-l">' + SVG.box + '<span>' + (isEn ? 'Multi-Process Cluster Footprint (Browser / Electron / WebView2)' : '多进程簇驻留分析（浏览器 / Electron / WebView2）') + '</span></span>',
          '    <span class="pill ' + (isHighMulti ? 'pill-amber' : 'pill-blue') + '">' + fmtBytes(multiTotal) + '</span>',
          '  </div>',
          '  <div class="alert-body">',
          isEn
            ? ('    Detected <b>' + multiClusters.length + '</b> multi-process clusters occupying <b>' + fmtBytes(multiTotal) + '</b> exclusive physical working set:<br/>' + topClusters + '.<br/>MEMORA shields active foreground tabs/IDEs and gently trims only long-idle background shards.')
            : ('    检测到本机共有 <b>' + multiClusters.length + '</b> 类多进程应用簇共占据 <b>' + fmtBytes(multiTotal) + '</b> 独占物理工作集：<br/>' + topClusters + '。<br/>MEMORA 会主动避让正在操作的前沿标签页/IDE，仅对后台长期闲置分片施加温和压缩。'),
          '  </div>',
          '  <div class="alert-actions">',
          '    <button class="btn-sm" onclick="doOptimize()">' + SVG.zap + '<span>' + (isEn ? 'Trim Idle Background Shards Now' : '立即收敛闲置后台分片') + '</span></button>',
          '  </div>',
          '</div>'
        ].join(""));
      }

      // Universal Virtual Memory Commit Pressure Check (Crucial for preventing OOM crashes)
      const commitRatio = (a.total_commit_bytes > 0) ? ((a.commit_bytes || 0) / a.total_commit_bytes) : 0;
      if (commitRatio >= 0.78) {
        alertCount++;
        const isCrit = commitRatio >= 0.92;
        const cBoxCls = isCrit ? "alert-red" : "alert-amber";
        const cPillCls = isCrit ? "pill-red" : "pill-amber";
        const topCommit = (deep.proc_groups || []).slice(0, 3)
          .map(g => esc(g.name) + " (" + fmtBytes(g.private_bytes) + ")")
          .join(isEn ? ", " : "、");
        const residualNote = (a.residual_bytes > 4 * 1073741824)
          ? (isEn
            ? (' Unaccounted kernel/zombie commit: <b>' + fmtBytes(a.residual_bytes) + '</b>.')
            : (' 其中内核/僵尸未归因提交高达 <b>' + fmtBytes(a.residual_bytes) + '</b>。'))
          : "";
        cards.push([
          '<div class="alert-box spot-surface spot-sm ' + cBoxCls + '">',
          '  <div class="alert-title">',
          '    <span class="alert-title-l">' + SVG.alert + '<span>' + (isCrit
            ? (isEn ? 'CRITICAL: Virtual Memory Commit Near 100% OOM Ceiling' : '紧急预警：虚拟内存提交额度 (Commit) 即将爆表')
            : (isEn ? 'Virtual Memory Commit Limit Approaching Ceiling' : '虚拟内存提交额度 (Commit Limit) 逼近上限')) + '</span></span>',
          '    <span class="pill ' + cPillCls + '">' + (commitRatio * 100).toFixed(1) + '%</span>',
          '  </div>',
          '  <div class="alert-body">',
          isEn
            ? ('    Committed memory is <b>' + fmtBytes(a.commit_bytes) + '</b> / <b>' + fmtBytes(a.total_commit_bytes) + '</b>.' + residualNote + ' Reaching 100% triggers immediate OOM app crashes even with free physical RAM.<br/>' + (topCommit ? ('Top private commit: ' + topCommit + '.') : 'Consider closing idle heavy apps or expanding system pagefile.'))
            : ('    系统已提交虚拟内存 <b>' + fmtBytes(a.commit_bytes) + '</b> / 上限 <b>' + fmtBytes(a.total_commit_bytes) + '</b>。' + residualNote + ' 当 Commit 达到 100% 时，即便仍有可用物理内存，IDE 或浏览器也会直接触发内存不足闪退。<br/>' + (topCommit ? ('最高私有提交应用：' + topCommit + '。') : '建议关闭闲置大型应用或调大 Windows 页面文件上限。')),
          '  </div>',
          '</div>'
        ].join(""));
      }

      // Long-Uptime Windows Explorer Shell Leak Recovery Card
      const expGroup = (deep.proc_groups || []).find(g => String(g.name || "").toLowerCase() === "explorer.exe");
      if (expGroup && (expGroup.private_bytes >= 800 * 1048576 || expGroup.handles >= 10000)) {
        alertCount++;
        cards.push([
          '<div class="alert-box spot-surface spot-sm alert-amber">',
          '  <div class="alert-title">',
          '    <span class="alert-title-l">' + SVG.wrench + '<span>' + (isEn ? 'Windows Explorer Long-Uptime Shell Leak' : '资源管理器 (explorer.exe) 长开机内存/句柄膨胀') + '</span></span>',
          '    <span class="pill pill-amber">' + fmtBytes(expGroup.private_bytes) + ' · ' + (expGroup.handles || 0) + (isEn ? ' Handles' : ' 句柄') + '</span>',
          '  </div>',
          '  <div class="alert-body">',
          isEn
            ? 'Windows Explorer accumulated high private commit or handle count over long uptime. A clean Shell restart reclaims this immediately without closing your open apps.'
            : '资源管理器在连续多天开机后已累积较高私有提交或句柄数，可能导致右键菜单/任务栏变慢。一键无损重启可立即回收内存，不会关闭已打开的任何应用窗口。',
          '  </div>',
          '  <div class="alert-actions">',
          '    <button class="btn-sm" id="btn-restart-explorer" onclick="doRestartExplorer()">' + SVG.wrench + '<span>' + (isEn ? 'Restart Explorer Safely (Zero App Loss)' : '一键无损重启资源管理器 (explorer.exe)') + '</span></button>',
          '  </div>',
          '</div>'
        ].join(""));
      }

      const nodes = extras.numa_nodes || [];
      if (nodes.length > 0) {
        const tight = nodes.find(n => n.available_mb < 512);
        const listStr = nodes.map(n => "Node" + esc(n.id) + (isEn ? ": Avail " : ": 可用 ") + n.available_mb + "/" + n.total_mb + " MB").join(" | ");
        if (tight) {
          alertCount++;
          cards.push([
            '<div class="alert-box spot-surface spot-sm alert-amber">',
            '  <div class="alert-title"><span class="alert-title-l">' + SVG.scale + '<span>' + (isEn ? 'NUMA Node Memory Imbalance Alert' : 'NUMA 节点内存失衡预警') + '</span></span><span class="pill pill-amber">Node' + esc(tight.id) + (isEn ? ' Tight' : ' 吃紧') + '</span></div>',
            '  <div class="alert-body">' + listStr + (isEn ? '. Physical pages on one NUMA node are nearly exhausted — click "Deep Pressure Relief Now" on the left.' : '。单节点物理页已见底，建议点击左侧「立即深度释压」。') + '</div>',
            '</div>'
          ].join(""));
        }
      }

      if (cards.length === 0) {
        cards.push([
          '<div class="alert-box spot-surface spot-sm" style="border-color:#a7f3d0;background:#ecfdf5">',
          '  <div class="alert-title"><span class="alert-title-l">' + SVG.check + '<span>' + (isEn ? 'Kernel Objects, VM Locks & Commit Headroom Healthy' : '内核对象、虚机锁页与提交水位均健康') + '</span></span><span class="pill pill-green">' + (isEn ? 'Healthy' : '全机健康') + '</span></div>',
          '  <div class="alert-body">' + (isEn ? 'No zombie kernel objects, abnormal driver leaks, or commit saturation detected. MEMORA is quietly protecting your idle baseline while tracking spawn storms and background bloat.' : '当前未检测到僵尸内核对象、异常驱动泄漏或虚拟内存提交过载。MEMORA 正在后台以完全自适应的方式守卫本机空载基线，并实时追踪高频子进程派生与闲置多进程膨胀。') + '</div>',
          '</div>'
        ].join(""));
      }
      setHTMLIfChanged(box, cards.join(""));
      return alertCount;
    }

    function setHTMLIfChanged(el, html) {
      if (!el) return;
      if (el.__lastHTML === html) return;
      el.__lastHTML = html;
      el.innerHTML = html;
    }

    function renderStormChips(list) {
      const box = document.getElementById("storm-chips");
      const isEn = currentLang === "en-US";
      if (!list || list.length === 0) {
        setHTMLIfChanged(box, '<span class="card-sub">' + (isEn ? 'Suppression list is empty (auto-learn adds repeat storm hosts automatically)' : '当前压制名单为空（开启自动学习后将自动捕获并加入）') + '</span>');
        return;
      }
      setHTMLIfChanged(box, list.map(name =>
        '<span class="chip">' + esc(name) +
        '<button class="chip-x" title="' + (isEn ? 'Remove from list' : '移出压制名单') + '" onclick="removeStormName(\'' + esc(name).replace(/'/g, "\\'") + '\')">×</button></span>'
      ).join(""));
    }

    function renderBurstSpawners(list, frozenNames, gitOpt, etwActive) {
      const bar = document.getElementById("burst-spawners-bar");
      if (!bar) return;
      const isEn = currentLang === "en-US";
      const frozenSet = {};
      (frozenNames || []).forEach(n => { frozenSet[String(n).toLowerCase()] = true; });
      if ((!list || list.length === 0) && (!frozenNames || frozenNames.length === 0) && !etwActive) {
        bar.style.display = "none";
        return;
      }
      bar.style.display = "block";
      const hdr = isEn
        ? '<b style="color:#1d4ed8">Real-Time Spawns (&lt;100ms):</b> '
        : '<b style="color:#1d4ed8">实时短命派生追踪（&lt;100ms）:</b> ';
      const etwPill = etwActive
        ? (' <span class="pill pill-blue" style="padding:0 5px;font-size:10px">' + (isEn ? 'ETW Live Stream' : 'ETW 实时零漏抓') + '</span>')
        : '';
      const gitPill = gitOpt
        ? (' <span class="pill pill-green" style="padding:0 5px;font-size:10px">' + (isEn ? 'Git Direct-Path (-50%)' : 'Git 直连减半已生效') + '</span>')
        : '';
      const items = (list || []).slice(0, 4).map(b => {
        const rate = Math.round(b.est_rate_per_hour || 0);
        const lowP = String(b.parent_name || "").toLowerCase();
        const isGated = !!frozenSet[lowP];
        const statusPill = isGated
          ? (' <span class="pill pill-violet" style="padding:0 5px;font-size:10px">' + (isEn ? 'Pulse-Gated' : '已脉冲门控') + '</span>')
          : ((b.est_leak_mb_per_hour >= 10)
            ? (' <span class="pill pill-red" style="padding:0 5px;font-size:10px">≈+' + Math.round(b.est_leak_mb_per_hour) + ' MB/' + (isEn ? 'h' : '时') + '</span>')
            : "");
        return '<code>' + esc(b.parent_name || "?") + '(' + (b.parent_pid || 0) + ') → ' + esc(b.child_name) + '</code> ×' + b.captured_count + ' (~' + rate + '/' + (isEn ? 'h' : '时') + ')' + statusPill;
      }).join(" · ");
      const fallbackTxt = (frozenNames && frozenNames.length > 0)
        ? (isEn ? ('Pulse-gated: ' + esc(frozenNames.join(', '))) : ('当前脉冲门控拦截: ' + esc(frozenNames.join('、'))))
        : (isEn ? 'Listening for short-lived child spawns...' : '内核事件流监听中，暂无异常高频派生');
      setHTMLIfChanged(bar, hdr + (items || fallbackTxt) + etwPill + gitPill);
    }

    function procIconURL(pid, name) {
      return "/api/proc-icon?v=2&pid=" + encodeURIComponent(pid || 0) + "&name=" + encodeURIComponent(name || "") + "&token=" + encodeURIComponent(TOKEN);
    }

    function miniProcIconHTML(pid, name) {
      if (!name || name === "已退出") return "";
      return '<img class="mini-proc-ico" loading="lazy" decoding="async" src="' + procIconURL(pid, name) + '" alt="" onerror="this.style.display=\'none\'" />';
    }

    function renderSpawners(list, stormList, frozenNames) {
      const tb = document.getElementById("tbl-spawners");
      const isEn = currentLang === "en-US";
      const inRoster = {};
      (stormList || []).forEach(n => { inRoster[String(n).toLowerCase()] = true; });
      const frozenSet = {};
      (frozenNames || []).forEach(n => { frozenSet[String(n).toLowerCase()] = true; });
      if (!list || list.length === 0) {
        tb.innerHTML = '<tr><td colspan="5" style="color:var(--muted)">' + (isEn ? 'No high-frequency spawners observed in the last 5 mins' : '近 5 分钟暂无高频子进程派生宿主') + '</td></tr>';
        return;
      }
      tb.innerHTML = list.map(sp => {
        const lowName = String(sp.name || "").toLowerCase();
        const badge = frozenSet[lowName]
          ? '<span class="pill pill-violet">' + (isEn ? 'Pulse-Gated' : '脉冲门控中') + '</span>'
          : (sp.throttled
            ? '<span class="pill pill-red">' + (isEn ? 'Suppressed' : '已压制') + '</span>'
            : '<span class="pill pill-slate">' + (isEn ? 'Observing' : '正常观测') + '</span>');
        const opBtn = inRoster[lowName]
          ? '<span class="card-sub">' + (isEn ? 'In List' : '已在名单') + '</span>'
          : '<button class="btn-sm" style="padding:2px 7px;font-size:11px" onclick="addStormName(\'' + esc(sp.name).replace(/'/g, "\\'") + '\')">' + (isEn ? '+ List' : '+ 名单') + '</button>';
        const ico = miniProcIconHTML(sp.pid, sp.name);
        return '<tr class="hover-row"><td>' + sp.pid + '</td><td><span class="mini-proc-cell">' + ico + '<b>' + esc(sp.name || (isEn ? "Exited" : "已退出")) + '</b></span></td><td class="num">' + sp.child_count + (isEn ? '' : ' 次') + '</td><td>' + badge + '</td><td class="num">' + opBtn + '</td></tr>';
      }).join("");
    }

    function setProcFilter(f) {
      procFilter = f;
      document.querySelectorAll(".filter-pill").forEach(el => {
        el.classList.toggle("active", el.dataset.filter === f);
      });
      requestAnimationFrame(syncFilterSlider);
      renderManagedFiltered();
    }

    function renderManagedFiltered() {
      const list = (latestState && latestState.managed_processes) || [];
      const stormList = (latestState && latestState.config && latestState.config.suppressed_spawners) || [];
      const wlList = (latestState && latestState.config && latestState.config.whitelist) || [];
      const runningNames = (latestState && latestState.running_process_names) || [];
      const inRoster = {};
      stormList.forEach(n => { inRoster[String(n).toLowerCase()] = true; });
      const inWL = {};
      wlList.forEach(n => { inWL[String(n).toLowerCase()] = true; });
      syncWhitelistDatalist(runningNames);
      renderWhitelistChips(wlList, runningNames);

      const q = (document.getElementById("proc-search").value || "").trim().toLowerCase();
      const filtered = list.filter(p => {
        if (procFilter === "storm" && !p.storm_throttled) return false;
        if (procFilter === "verylow" && p.memory_priority !== "VeryLow") return false;
        if (procFilter === "low" && p.memory_priority !== "Low") return false;
        if (q) {
          const hitName = String(p.name || "").toLowerCase().indexOf(q) >= 0;
          const hitPid = String(p.pid || "").indexOf(q) >= 0;
          if (!hitName && !hitPid) return false;
        }
        return true;
      });

      const isEn = currentLang === "en-US";
      document.getElementById("managed-summary").textContent = isEn
        ? (" · " + list.length + " managed · showing " + filtered.length)
        : (" · 共 " + list.length + " 个受管 · 显示 " + filtered.length + " 个");
      const rowsEl = document.getElementById("proc-custom-rows");
      if (filtered.length === 0) {
        setHTMLIfChanged(rowsEl, '<div style="padding:18px;text-align:center;color:var(--muted)">' + (isEn ? 'No managed background processes under current filter' : '当前筛选条件下无受管后台进程（全屏免打扰、调度关闭或尚未出现久置进程）') + '</div>');
        return;
      }

      const maxWS = Math.max(80, ...filtered.map(p => p.working_set_mb || 0));
      setHTMLIfChanged(rowsEl, filtered.map(p => {
        const initial = esc((p.name || "?").slice(0, 2).toUpperCase());
        const prioPill = p.memory_priority === "VeryLow"
          ? '<span class="pill pill-blue" style="padding:1px 6px;font-size:11px">VeryLow</span>'
          : (p.memory_priority === "Low" ? '<span class="pill pill-slate" style="padding:1px 6px;font-size:11px">Low</span>' : "");
        const ecoPill = p.eco_qos ? '<span class="pill pill-green" style="padding:1px 6px;font-size:11px">EcoQoS</span>' : "";
        const cpuPill = p.below_normal_cpu ? '<span class="pill pill-amber" style="padding:1px 6px;font-size:11px">BelowNormal</span>' : "";
        const stormPill = p.storm_throttled ? '<span class="pill pill-red" style="padding:1px 6px;font-size:11px">' + SVG.zap + '<span>' + (isEn ? 'Storm Throttled' : '风暴压制中') + '</span></span>' : "";
        const adaptPill = p.adaptive_cooldown ? '<span class="pill pill-violet" style="padding:1px 6px;font-size:11px">' + (isEn ? 'Anti-Rebound' : '防反扑自校准') + '</span>' : "";
        const capPill = p.soft_ws_capped ? '<span class="pill pill-blue" style="padding:1px 6px;font-size:11px">' + (isEn ? 'Soft WS Cap' : '软配额控温') + '</span>' : "";
        const barPct = Math.max(4, Math.min(100, ((p.working_set_mb || 0) * 100) / maxWS)).toFixed(1);
        const lowName = String(p.name || "").toLowerCase();
        const escapedName = esc(p.name).replace(/'/g, "\\'");
        const wlBtn = inWL[lowName]
          ? '<span class="pill pill-green" style="padding:1px 6px;font-size:11px">' + (isEn ? 'Whitelisted' : '白名单中') + '</span>'
          : '<button class="btn-sm" style="padding:2px 6px;font-size:11px;color:#047857;border-color:#a7f3d0;background:#ecfdf5" onclick="addWhitelistName(\'' + escapedName + '\')">' + (isEn ? '+ Whitelist' : '+ 白名单') + '</button>';
        const addBtn = inRoster[lowName]
          ? '<span class="pill pill-violet" style="padding:1px 6px;font-size:11px">' + (isEn ? 'In Roster' : '自动名单内') + '</span>'
          : '<button class="btn-sm" style="padding:2px 6px;font-size:11px" onclick="addStormName(\'' + escapedName + '\')">' + (isEn ? '+ Suppress' : '+ 压制') + '</button>';
        const iconSrc = procIconURL(p.pid, p.name);

        return [
          '<div class="proc-row' + (p.storm_throttled ? ' is-storm' : '') + '">',
          '  <div class="proc-avatar"><img decoding="async" src="' + iconSrc + '" alt="" onerror="this.style.display=\'none\';if(this.nextElementSibling)this.nextElementSibling.style.display=\'flex\'" /><span class="proc-avatar-fallback">' + initial + '</span></div>',
          '  <div class="proc-main">',
          '    <div class="proc-name-line">',
          '      <span class="proc-name" title="' + esc(p.name) + '">' + esc(p.name) + '</span>',
          '      <span class="proc-pid">PID ' + p.pid + '</span>',
          '      <span class="card-sub">' + (isEn ? 'Managed ' : '已托管 ') + p.managed_seconds + 's</span>',
          '    </div>',
          '    <div class="proc-tags">' + stormPill + capPill + adaptPill + prioPill + ecoPill + cpuPill + '</div>',
          '  </div>',
          '  <div class="proc-metrics">',
          '    <div class="proc-mem-txt">' + fmtMB(p.working_set_mb) + (isEn ? ' WS' : ' 工作集') + '</div>',
          '    <div class="proc-mem-sub">' + (isEn ? 'Private ' : '私有提交 ') + fmtMB(p.private_mb) + '</div>',
          '    <div class="proc-bar-bg"><div class="proc-bar-fg" style="width:' + barPct + '%"></div></div>',
          '  </div>',
          '  <div style="display:flex;gap:4px;align-items:center">' + wlBtn + addBtn + '</div>',
          '</div>'
        ].join("");
      }).join(""));
    }

    function renderJournal(list) {
      const isEn = currentLang === "en-US";
      const rowsEl = document.getElementById("journal-rows");
      if (!list || list.length === 0) {
        setHTMLIfChanged(rowsEl, '<div style="padding:18px;text-align:center;color:var(--muted)">' + (isEn ? 'No dispatch logs yet (MEMORA is holding restraint)' : '暂无调度日志记录（MEMORA 保持克制待命中）') + '</div>');
        return;
      }
      setHTMLIfChanged(rowsEl, list.map(j => {
        const t = j.time ? new Date(j.time).toLocaleTimeString() : "";
        const targets = (j.targets || []).slice(0, 4).map(x => esc(x.name) + "(" + Math.round(x.working_set_mb) + "MB)").join(isEn ? ", " : "、");
        const rec = j.reclaimed_mb ? ((isEn ? " · Freed " : " · 释放 ") + fmtMB(j.reclaimed_mb)) : "";
        return [
          '<div class="j-item">',
          '  <div class="j-top"><span>' + esc(j.action || j.kind) + rec + '</span><span>' + t + '</span></div>',
          '  <div class="j-reason">' + esc(j.reason) + '</div>',
          targets ? ('  <div class="j-targets">' + (isEn ? 'Targets: ' : '目标: ') + targets + '</div>') : '',
          '</div>'
        ].join("");
      }).join(""));
    }

    function renderBaselines(list, cmp) {
      const tb = document.getElementById("tbl-baselines");
      const badge = document.getElementById("baseline-drift-badge");
      const isEn = currentLang === "en-US";
      if (badge) {
        if (!cmp || !cmp.days_tracked) {
          badge.textContent = isEn ? "Awaiting multi-day baseline" : "待累积跨天基线";
          badge.className = "pill pill-slate";
        } else if (cmp.days_tracked === 1) {
          badge.textContent = (isEn ? "Day 1 Baseline " : "首日基准 ") + fmtMB(cmp.first_min_in_use_mb || 0);
          badge.className = "pill pill-blue";
        } else {
          const sign = cmp.drift_mb >= 0 ? "+" : "-";
          const absTxt = fmtMB(Math.abs(cmp.drift_mb || 0));
          const daysLbl = isEn ? (cmp.days_tracked + "d ") : (cmp.days_tracked + "天");
          if (cmp.stable) {
            badge.textContent = daysLbl + (isEn ? "Stable: " : "稳态: ") + fmtMB(cmp.first_min_in_use_mb) + " → " + fmtMB(cmp.latest_min_in_use_mb) + " (" + sign + absTxt + ")";
            badge.className = "pill pill-green";
          } else {
            badge.textContent = daysLbl + (isEn ? "Drift: " : "偏移: ") + fmtMB(cmp.first_min_in_use_mb) + " → " + fmtMB(cmp.latest_min_in_use_mb) + " (" + sign + absTxt + ")";
            badge.className = "pill pill-amber";
          }
        }
      }
      if (!list || list.length === 0) {
        setHTMLIfChanged(tb, '<tr><td colspan="5" style="color:var(--muted)">' + (isEn ? "No multi-day records available yet" : "暂无跨天记录") + '</td></tr>');
        return;
      }
      const allDesc = list.slice().sort((a, b) => String(b.date || "").localeCompare(String(a.date || "")));
      setHTMLIfChanged(tb, allDesc.map(b =>
        '<tr class="hover-row"><td><b>' + esc(b.date) + '</b></td><td class="num">' + fmtMB(b.min_in_use_mb) + '</td><td class="num">' + fmtMB(b.min_private_mb) + '</td><td class="num">' + fmtMB(b.vid_mb) + '</td><td class="num">' + (b.process_objects || 0) + '</td></tr>'
      ).join(""));
    }

    function renderBloatCulprits(list) {
      const tb = document.getElementById("tbl-culprits");
      if (!tb) return;
      const isEn = currentLang === "en-US";
      if (!list || list.length === 0) {
        tb.innerHTML = '<tr><td colspan="5" style="color:var(--muted)">' + (isEn ? "No bloat attribution records yet (restrained and stable)" : "暂未记录后台膨胀与虚高收敛目标（系统表现克制平稳）") + '</td></tr>';
        return;
      }
      tb.innerHTML = list.map(c => {
        const strat = c.adaptive_cooldown
          ? '<span class="pill pill-violet" style="padding:1px 6px;font-size:11px">' + t("strat_rebound") + '</span>'
          : '<span class="pill pill-blue" style="padding:1px 6px;font-size:11px">' + t("strat_trim") + '</span>';
        const hitsUnit = isEn ? " hits" : " 次";
        return '<tr class="hover-row"><td><span class="mini-proc-cell">' + miniProcIconHTML(0, c.name) + '<b>' + esc(c.name) + '</b></span></td><td class="num">' + (c.hits || 0) + hitsUnit + '</td><td class="num">' + fmtMB(c.max_ws_mb || 0) + '</td><td class="num">' + fmtMB(c.reclaimed_mb || 0) + '</td><td>' + strat + '</td></tr>';
      }).join("");
    }

    async function refreshState() {
      try {
        const s = await api("/api/state", "GET");
        renderState(s);
      } catch (e) {
        document.getElementById("sync-note").textContent = "等待守护服务响应: " + e.message;
      }
    }

    async function toggleOpt(key, enabled) {
      const isEn = currentLang === "en-US";
      try {
        const s = await api("/api/toggle", "POST", { key, enabled });
        renderState(s);
        if (key === "startup") {
          showToast(enabled
            ? (isEn ? "Launch at startup enabled (silent tray mode)" : "已开启开机自启动（下次开机静默进入系统托盘）")
            : (isEn ? "Launch at startup disabled (all startup entries removed)" : "已关闭开机自启动（已清除所有开机自启项）"));
        } else {
          showToast(enabled
            ? (isEn ? "Setting enabled and applied immediately" : "已开启设置并实时生效")
            : (isEn ? "Setting disabled (restored OS defaults for affected processes)" : "已关闭设置（已恢复对应受管进程默认状态）"));
        }
      } catch (e) {
        showToast((isEn ? "Update failed: " : "更新失败: ") + e.message);
        refreshState();
      }
    }

    async function toggleAutoLearn() {
      const cur = !!(latestState && latestState.config && latestState.config.actions && latestState.config.actions.auto_learn_storm_list);
      await toggleOpt("auto_learn_storm_list", !cur);
    }

    async function addStormName(name) {
      try {
        const data = await api("/api/storm-list", "POST", { action: "add", name: name });
        renderState(data.state);
        showToast(data.ok ? ("已将 " + name + " 加入自动压制名单并实时压制") : ("未能加入（可能属于核心系统或前台保护应用）"));
      } catch (e) {
        showToast("添加名单失败: " + e.message);
      }
    }

    function addStormNameFromInput() {
      const inp = document.getElementById("inp-storm-name");
      const val = (inp.value || "").trim();
      if (!val) return;
      addStormName(val);
      inp.value = "";
    }

    async function removeStormName(name) {
      try {
        const data = await api("/api/storm-list", "POST", { action: "remove", name: name });
        renderState(data.state);
        showToast("已将 " + name + " 移出自动压制名单并释放压制");
      } catch (e) {
        showToast("移除名单失败: " + e.message);
      }
    }

    function matchesWhitelistRule(procName, rule) {
      const p = String(procName || "").trim().toLowerCase();
      const r = String(rule || "").trim().toLowerCase();
      if (!p || !r) return false;
      if (p === r) return true;
      if (r.endsWith("*")) {
        const prefix = r.slice(0, -1);
        return !!prefix && p.startsWith(prefix);
      }
      if (!r.includes(".")) return p === (r + ".exe");
      return false;
    }

    function syncWhitelistDatalist(runningNames) {
      const dl = document.getElementById("wl-proc-datalist");
      if (!dl) return;
      const list = Array.isArray(runningNames) ? runningNames : [];
      const sig = list.join("|");
      if (dl.dataset.sig === sig) return;
      dl.dataset.sig = sig;
      dl.innerHTML = list.map(n => '<option value="' + esc(n) + '"></option>').join("");
    }

    let whitelistExpanded = false;
    let lastWhitelistCount = 0;

    function toggleWhitelistExpanded() {
      whitelistExpanded = !whitelistExpanded;
      const el = document.getElementById("whitelist-chips");
      if (el) applyWhitelistToggleState(el);
    }

    function applyWhitelistToggleState(el) {
      const btn = document.getElementById("btn-wl-toggle");
      if (!btn || !el) return;
      const isEn = currentLang === "en-US";
      const n = lastWhitelistCount;
      if (n <= 0) {
        btn.style.display = "none";
        el.classList.remove("is-expanded");
        return;
      }
      el.classList.toggle("is-expanded", whitelistExpanded);
      const overflow = el.scrollHeight > el.clientHeight + 2;
      if (!whitelistExpanded && !overflow) {
        btn.style.display = "none";
        return;
      }
      btn.style.display = "inline-flex";
      btn.textContent = whitelistExpanded
        ? (isEn ? ("Collapse · " + n + " rules") : ("收起白名单 · 共 " + n + " 项"))
        : (isEn ? ("Show all " + n + " rules") : ("展开全部 · 共 " + n + " 项"));
    }

    function renderWhitelistChips(list, runningNames) {
      const el = document.getElementById("whitelist-chips");
      if (!el) return;
      const isEn = currentLang === "en-US";
      if (!list || list.length === 0) {
        lastWhitelistCount = 0;
        const sig0 = "empty|" + currentLang;
        if (el.dataset.wlSig !== sig0) {
          el.dataset.wlSig = sig0;
          el.innerHTML = '<span class="card-sub">' + (isEn ? 'No custom whitelist entries yet' : '暂无手动白名单（点击下方进程行「+ 白名单」或上方输入/选择任意进程即可永久保护）') + '</span>';
        }
        applyWhitelistToggleState(el);
        return;
      }
      const running = Array.isArray(runningNames) ? runningNames : [];
      const parts = [];
      list.forEach(n => {
        const isDir = String(n).toLowerCase().startsWith("dir:");
        if (isDir) {
          const dirPath = String(n).slice(4);
          const segs = dirPath.split(/[\\/]+/).filter(Boolean);
          const shortName = segs.length ? segs[segs.length - 1] : dirPath;
          const label = (isEn ? "Dir: " : "目录: ") + shortName;
          const tip = (isEn ? "Directory suite rule: " : "目录连坐规则：") + dirPath;
          parts.push({
            sig: "d|" + n,
            html: '<span class="wl-chip is-dir" title="' + esc(tip) + '"><span class="wl-dot active"></span>' + esc(label) +
              '<button title="' + (isEn ? 'Remove from whitelist' : '移出白名单') + '" onclick="removeWhitelistName(\'' + esc(n).replace(/\\/g, "\\\\").replace(/'/g, "\\'") + '\')">×</button></span>',
          });
          return;
        }
        const matchedCount = running.filter(rn => matchesWhitelistRule(rn, n)).length;
        const dotCls = matchedCount > 0 ? "wl-dot active" : "wl-dot";
        const dotTitle = matchedCount > 0
          ? (isEn ? ("Active: matches " + matchedCount + " running process name(s)") : ("生效中：已匹配当前 " + matchedCount + " 类运行中进程"))
          : (isEn ? "Saved: will protect automatically when started" : "已保存：进程启动后将自动永久保护");
        parts.push({
          sig: "p|" + n + "|" + matchedCount,
          html: '<span class="wl-chip" title="' + esc(dotTitle) + '"><span class="' + dotCls + '"></span>' + esc(n) +
            '<button title="' + (isEn ? 'Remove from whitelist' : '移出白名单') + '" onclick="removeWhitelistName(\'' + esc(n).replace(/'/g, "\\'") + '\')">×</button></span>',
        });
      });
      const sig = currentLang + "||" + parts.map(p => p.sig).join("\u0001");
      if (el.dataset.wlSig !== sig) {
        el.dataset.wlSig = sig;
        el.innerHTML = parts.map(p => p.html).join("");
      }
      lastWhitelistCount = list.length;
      applyWhitelistToggleState(el);
    }

    let lastConsumedPickID = 0;
    let activePickResult = null;
    let activePickScope = "family";

    async function startWindowPick() {
      const btn = document.getElementById("btn-pick-wl");
      const isEn = currentLang === "en-US";
      if (btn) btn.disabled = true;
      try {
        const data = await api("/api/pick-window", "POST", {});
        if (data && !data.cancelled && data.result) {
          openPickModal(data.result);
        }
      } catch (e) {
        showToast((isEn ? "Window pick failed: " : "拾取窗口失败: ") + e.message, 4000);
      } finally {
        if (btn) btn.disabled = false;
      }
    }

    function openPickModal(res) {
      activePickResult = res;
      const isEn = currentLang === "en-US";
      const modal = document.getElementById("pick-modal");
      if (!modal) return;

      const banner = document.getElementById("pick-target-banner");
      let badge = "";
      if (res.is_system_core) {
        badge = '<span class="pill pill-amber">' + (isEn ? "System Core" : "系统默认保护") + '</span>';
      } else if (res.already_whitelisted) {
        badge = '<span class="pill pill-blue">' + (isEn ? "Whitelisted" : "已在白名单") + '</span>';
      } else if (res.currently_managed) {
        badge = '<span class="pill pill-green">' + (isEn ? "Managed" : "当前受管中") + '</span>';
      } else {
        badge = '<span class="pill pill-slate">' + (isEn ? "Unprotected" : "未保护") + '</span>';
      }
      const subParts = [];
      if (res.window_title) subParts.push(res.window_title);
      subParts.push("PID " + res.target_pid);
      subParts.push(fmtMB(res.target_ws_mb || 0));
      if (res.root_name && res.root_name.toLowerCase() !== String(res.target_name || "").toLowerCase()) {
        subParts.push((isEn ? "Root: " : "母进程: ") + res.root_name);
      }
      banner.innerHTML =
        '<img src="' + procIconURL(res.target_pid, res.target_name) + '" alt="" onerror="this.style.visibility=\'hidden\'" />' +
        '<div class="pick-target-meta">' +
        '  <div class="pick-target-name">' + esc(res.target_name || ("PID " + res.target_pid)) + '</div>' +
        '  <div class="pick-target-sub" title="' + esc(res.exe_path || "") + '">' + esc(subParts.join(" · ")) + '</div>' +
        '</div>' + badge;

      const dirRow = document.getElementById("pick-dir-row");
      const dirChk = document.getElementById("pick-dir-chk");
      const dirTitle = document.getElementById("pick-dir-title");
      if (res.app_dir) {
        dirRow.style.display = "flex";
        dirChk.checked = false;
        dirTitle.textContent = (isEn ? "Also protect install folder: dir:" : "同时连坐安装目录：dir:") + res.app_dir;
      } else {
        dirRow.style.display = "none";
        dirChk.checked = false;
      }

      const cands = Array.isArray(res.candidates) ? res.candidates : [];
      setPickScope(cands.length > 1 ? "family" : "single");
      renderPickCandidates();
      modal.style.display = "flex";
    }

    function closePickModal() {
      const modal = document.getElementById("pick-modal");
      if (modal) modal.style.display = "none";
      activePickResult = null;
    }

    function setPickScope(scope) {
      activePickScope = scope === "single" ? "single" : "family";
      const sCard = document.getElementById("pick-scope-single");
      const fCard = document.getElementById("pick-scope-family");
      const sec = document.getElementById("pick-cand-section");
      if (sCard) sCard.classList.toggle("active", activePickScope === "single");
      if (fCard) fCard.classList.toggle("active", activePickScope === "family");
      if (sec) sec.style.display = activePickScope === "family" ? "flex" : "none";
      updatePickCountLabel();
    }

    function pickRoleLabel(role) {
      const isEn = currentLang === "en-US";
      switch (role) {
        case "target": return isEn ? "Target" : "目标";
        case "root": return isEn ? "Parent" : "母进程";
        case "tree": return isEn ? "Child" : "子进程";
        default: return isEn ? "Suite" : "同目录";
      }
    }

    function renderPickCandidates() {
      const box = document.getElementById("pick-candidates");
      if (!box || !activePickResult) return;
      const cands = Array.isArray(activePickResult.candidates) ? activePickResult.candidates : [];
      box.innerHTML = cands.map((c, idx) => {
        const inst = (c.instance_count || 1) > 1 ? (" ×" + c.instance_count) : "";
        const pillCls = c.role === "target" ? "pill-green" : (c.role === "root" ? "pill-blue" : (c.role === "tree" ? "pill-violet" : "pill-slate"));
        return '<label class="pick-cand-row">' +
          '<input type="checkbox" data-pick-idx="' + idx + '"' + (c.selected ? ' checked' : '') + ' onchange="togglePickCand(' + idx + ', this.checked)" />' +
          '<img src="' + procIconURL(c.pid, c.name) + '" alt="" onerror="this.style.visibility=\'hidden\'" />' +
          '<span class="pick-cand-name" title="' + esc(c.exe_path || c.name) + '">' + esc(c.name) + esc(inst) + '</span>' +
          '<span class="pill ' + pillCls + '" style="padding:0 5px;font-size:10px">' + pickRoleLabel(c.role) + '</span>' +
          '<span class="pick-cand-ws">' + fmtMB(c.working_set_mb || 0) + '</span>' +
          '</label>';
      }).join("");
      updatePickCountLabel();
    }

    function togglePickCand(idx, checked) {
      if (!activePickResult || !Array.isArray(activePickResult.candidates)) return;
      if (activePickResult.candidates[idx]) {
        activePickResult.candidates[idx].selected = !!checked;
      }
      updatePickCountLabel();
    }

    function updatePickCountLabel() {
      const el = document.getElementById("pick-cand-count");
      const btn = document.getElementById("pick-btn-confirm");
      const isEn = currentLang === "en-US";
      if (!activePickResult) return;
      const cands = Array.isArray(activePickResult.candidates) ? activePickResult.candidates : [];
      const selCount = cands.filter(c => c.selected).length;
      if (el) el.textContent = selCount + " / " + cands.length + (isEn ? " selected" : " 已选");
      if (btn) btn.disabled = activePickScope === "family" && selCount === 0 && !(document.getElementById("pick-dir-chk") || {}).checked;
    }

    async function confirmWindowPick() {
      if (!activePickResult) return;
      const isEn = currentLang === "en-US";
      const rules = [];
      if (activePickScope === "single") {
        if (activePickResult.target_name) rules.push(activePickResult.target_name);
      } else {
        (activePickResult.candidates || []).forEach(c => {
          if (c.selected && c.name) rules.push(c.name);
        });
      }
      const dirChk = document.getElementById("pick-dir-chk");
      if (dirChk && dirChk.checked && activePickResult.app_dir) {
        rules.push("dir:" + activePickResult.app_dir);
      }
      if (rules.length === 0) {
        closePickModal();
        return;
      }
      const btn = document.getElementById("pick-btn-confirm");
      if (btn) btn.disabled = true;
      try {
        const data = await api("/api/whitelist", "POST", { action: "add_batch", names: rules });
        if (data && data.state) renderState(data.state);
        const added = (data && data.added_rules) ? data.added_rules.length : 0;
        const matched = (data && data.matched_running) || 0;
        const restored = (data && data.restored_count) || 0;
        closePickModal();
        showToast(isEn
          ? ("Added " + added + " whitelist rule(s) (matched " + matched + " running, restored " + restored + ")")
          : ("已新增 " + added + " 条白名单规则（命中 " + matched + " 个运行中实例" + (restored > 0 ? "，并即时释放 " + restored + " 个受管项）" : "）")), 5000);
      } catch (e) {
        showToast((isEn ? "Failed to apply whitelist: " : "批量加入白名单失败: ") + e.message, 4500);
      } finally {
        if (btn) btn.disabled = false;
      }
    }

    async function addWhitelistName(name) {
      const isEn = currentLang === "en-US";
      try {
        const data = await api("/api/whitelist", "POST", { action: "add", name: name });
        if (data && data.state) renderState(data.state);
        const canon = (data && data.canonical_name) || name;
        const matched = (data && data.matched_running) || 0;
        const restored = (data && data.restored_count) || 0;
        if (data && data.ok) {
          if (matched > 0) {
            showToast(isEn
              ? ("Whitelisted " + canon + " (matched " + matched + " running, restored " + restored + ")")
              : ("已加入白名单：" + canon + "（已命中 " + matched + " 个运行中进程" + (restored > 0 ? "，并立即恢复正常优先级" : "，已受永久保护") + "）"), 4500);
          } else {
            showToast(isEn
              ? ("Whitelisted " + canon + " (currently not running; will protect on launch)")
              : ("已加入白名单：" + canon + "（当前未运行，启动后将自动永久保护）"), 4500);
          }
        } else {
          showToast(isEn
            ? (canon + " is already whitelisted" + (matched > 0 ? " (matched " + matched + " running)" : ""))
            : (canon + " 已在白名单中" + (matched > 0 ? "（当前已命中 " + matched + " 个运行中进程，已同步解除托管）" : "")), 4000);
        }
      } catch (e) {
        showToast((isEn ? "Failed to add whitelist: " : "添加白名单失败: ") + e.message, 4500);
      }
    }

    function addWhitelistFromInput() {
      const inp = document.getElementById("inp-wl-name");
      const val = (inp.value || "").trim();
      if (!val) return;
      addWhitelistName(val);
      inp.value = "";
    }

    async function removeWhitelistName(name) {
      try {
        const data = await api("/api/whitelist", "POST", { action: "remove", name: name });
        renderState(data.state);
        showToast("已将 " + name + " 移出白名单");
      } catch (e) {
        showToast("移出白名单失败: " + e.message);
      }
    }

    async function setMode(guard) {
      syncModeSwitchUI(guard);
      try {
        const s = await api("/api/toggle", "POST", { key: "mode", enabled: guard });
        renderState(s);
        showToast(guard ? "已开启「智能调度」并立即重新接管后台基线" : "已切换至「关闭」并归还全部受管进程默认优先级");
      } catch (e) {
        showToast("切换失败: " + e.message);
        refreshState();
      }
    }

    let extremeConfirmTimer = null;
    let extremeArmed = false;

    function formatOptimizeToast(r, isExtreme) {
      const top = (r.targets || []).slice(0, 3).map(t => t.name + "(" + Math.round(t.reclaimed_mb) + "MB)").join("、");
      const svcNote = (r.service_trimmed_count > 0) ? ("（含系统服务 " + r.service_trimmed_count + " 个）") : "";
      const extNotes = [];
      if (r.all_working_sets_emptied) extNotes.push("已全域清空 WS");
      if (r.cache_trimmed) extNotes.push("已收敛文件缓存");
      if (r.standby_purged) extNotes.push("已排空待机页");
      const prefix = isExtreme ? "强力全域释压完成：" : "深度释压完成：";
      return prefix +
        "收紧 " + (r.trimmed_count || 0) + " 个工作集" + svcNote + " " + fmtMB(r.ws_shrunk_mb) +
        "，可用物理内存净增 " + fmtMB(r.avail_gain_mb) +
        "（耗时 " + (r.duration_ms || 0) + "ms" + (extNotes.length ? " · " + extNotes.join("、") : "") + "）" +
        (top ? " · " + top : "");
    }

    async function doOptimize() {
      const btn = document.getElementById("btn-optimize");
      const txt = document.getElementById("btn-opt-text");
      btn.disabled = true;
      if (txt) txt.textContent = "正在深度释压...";
      try {
        const data = await api("/api/optimize", "POST", { extreme: false });
        renderState(data.state);
        showToast(formatOptimizeToast(data.result || {}, false), 6500);
      } catch (e) {
        showToast("深度释压失败: " + e.message);
      } finally {
        btn.disabled = false;
        if (txt) txt.textContent = "立即深度释压";
      }
    }

    const EXT_ICONS = {
      idle: '<svg class="ico ico-sm" style="color:#2563eb" viewBox="0 0 24 24"><polygon points="11 2 3 13 10 13 9 22 17 11 10 11 11 2"/><path d="M18 5l-3 5h4l-3 5"/></svg>',
      confirm: '<svg class="ico ico-sm" style="color:#d97706" viewBox="0 0 24 24"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
      running: '<svg class="ico ico-sm ico-spin" viewBox="0 0 24 24"><path d="M21 12a9 9 0 1 1-6.219-8.56"/></svg>'
    };

    async function doOptimizeExtreme() {
      const btn = document.getElementById("btn-optimize-extreme");
      const ico = document.getElementById("btn-opt-ext-ico");
      const txt = document.getElementById("btn-opt-ext-text");
      if (!extremeArmed) {
        extremeArmed = true;
        if (btn) btn.classList.add("btn-confirm");
        if (ico) ico.innerHTML = EXT_ICONS.confirm;
        if (txt) txt.textContent = "再次点击确认全域清空（短暂换页）";
        clearTimeout(extremeConfirmTimer);
        extremeConfirmTimer = setTimeout(() => {
          extremeArmed = false;
          if (btn) btn.classList.remove("btn-confirm");
          if (ico) ico.innerHTML = EXT_ICONS.idle;
          if (txt) txt.textContent = "强力全域释压（含服务与缓存）";
        }, 4000);
        return;
      }
      extremeArmed = false;
      clearTimeout(extremeConfirmTimer);
      if (btn) {
        btn.classList.remove("btn-confirm");
        btn.disabled = true;
      }
      if (ico) ico.innerHTML = EXT_ICONS.running;
      if (txt) txt.textContent = "正在全域深度清空...";
      try {
        const data = await api("/api/optimize", "POST", { extreme: true });
        renderState(data.state);
        showToast(formatOptimizeToast(data.result || {}, true), 7500);
      } catch (e) {
        showToast("强力全域释压失败: " + e.message);
      } finally {
        if (btn) btn.disabled = false;
        if (ico) ico.innerHTML = EXT_ICONS.idle;
        if (txt) txt.textContent = "强力全域释压（含服务与缓存）";
      }
    }

    async function doRestore() {
      try {
        const data = await api("/api/restore", "POST", {});
        renderState(data.state);
        showToast("已归还所有被 MEMORA 软调度进程的默认 OS 优先级与 EcoQoS 状态");
      } catch (e) {
        showToast("恢复失败: " + e.message);
      }
    }

    async function doDeepScan() {
      showToast("正在扫描系统已加载驱动并匹配内核池标签...", 3000);
      try {
        const s = await api("/api/deep", "POST", {});
        renderState(s);
        showToast("深度驱动池扫描完成");
      } catch (e) {
        showToast("深度扫描失败: " + e.message);
      }
    }

    async function doSuppressStorms() {
      try {
        const data = await api("/api/suppress-storms", "POST", {});
        renderState(data.state);
        const total = data.total_throttled || data.throttled_count || 0;
        const newly = data.throttled_count || 0;
        showToast("已压制 " + total + " 个后台派生/高句柄宿主（本次新增 " + newly + " 个，已排除浏览器与代码工具链）", 5500);
      } catch (e) {
        showToast("压制失败: " + e.message);
      }
    }

    async function doFixKernelLeak() {
      const btn = document.getElementById("btn-fix-kernel-leak");
      if (btn) {
        btn.disabled = true;
        const span = btn.querySelector("span");
        if (span) span.textContent = "正在停止宿主与卸载冲突驱动...";
      }
      showToast("正在停止关联宿主并卸载冲突驱动、写入重启防护（若弹出 UAC 请允许）...", 5000);
      try {
        const data = await api("/api/fix-kernel-leak", "POST", {});
        renderState(data.state);
        showToast(data.message || (data.ok ? "已完成冲突驱动卸载与持久防护" : "修复未完全完成"), 8500);
      } catch (e) {
        showToast("冲突修复请求失败: " + e.message, 6000);
      } finally {
        const b2 = document.getElementById("btn-fix-kernel-leak");
        if (b2) b2.disabled = false;
      }
    }

    async function doBurstSpawners() {
      const isEn = currentLang === "en-US";
      const btn = document.getElementById("btn-burst-spawners");
      const txt = document.getElementById("btn-burst-spawners-txt");
      if (btn) btn.disabled = true;
      if (txt) txt.textContent = isEn ? "Capturing (2.5s)..." : "高频抓捕中 (2.5s)...";
      try {
        const data = await api("/api/burst-spawners", "POST", {});
        if (data.state) renderState(data.state);
        const list = data.burst_spawners || [];
        if (list.length > 0) {
          const top = list[0];
          showToast(isEn
            ? ("Captured " + list.length + " short-lived spawn source(s): top " + (top.parent_name || "?") + " -> " + top.child_name + " (~" + Math.round(top.est_rate_per_hour || 0) + "/hr)")
            : ("脉冲抓捕完成：发现 " + list.length + " 组短命子进程源，首位 " + (top.parent_name || "?") + " → " + top.child_name + "（折算约 " + Math.round(top.est_rate_per_hour || 0) + " 次/时）"), 6000);
        } else {
          showToast(isEn ? "Burst capture finished: no short-lived child spawns detected in 2.5s" : "脉冲抓捕完成：2.5 秒窗口内未捕获到短命子进程派生", 4000);
        }
      } catch (e) {
        showToast((isEn ? "Burst capture failed: " : "脉冲抓捕失败: ") + e.message, 5000);
      } finally {
        if (btn) btn.disabled = false;
        if (txt) txt.textContent = t("btn_burst_capture");
      }
    }

    async function doProbeKernelLeak() {
      const isEn = currentLang === "en-US";
      const btn = document.getElementById("btn-probe-kernel-leak");
      if (btn) btn.disabled = true;
      showToast(isEn ? "Running 5s kernel EPROCESS release probe (15 test processes)..." : "正在执行 5 秒内核回收率实测（派生 15 个空进程校验 Proc 池释放）...", 5000);
      try {
        const data = await api("/api/probe-kernel-leak", "POST", {});
        if (data && data.probe) {
          window.__lastKernelProbe = data.probe;
          if (latestState) renderState(latestState);
          showToast(data.probe.verdict || (isEn ? "Kernel probe completed" : "内核回收率实测完成"), 7000);
        }
      } catch (e) {
        showToast((isEn ? "Kernel probe failed: " : "内核实测失败: ") + e.message, 5000);
      } finally {
        const b2 = document.getElementById("btn-probe-kernel-leak");
        if (b2) b2.disabled = false;
      }
    }

    async function doRestartExplorer() {
      const isEn = currentLang === "en-US";
      const btn = document.getElementById("btn-restart-explorer");
      if (btn) btn.disabled = true;
      showToast(isEn ? "Restarting Windows Explorer cleanly (your apps stay open)..." : "正在无损重启资源管理器 explorer.exe（不会关闭已打开的应用）...", 4000);
      try {
        const data = await api("/api/restart-explorer", "POST", {});
        if (data && data.state) renderState(data.state);
        showToast((data && data.output) || (isEn ? "Explorer restarted cleanly" : "资源管理器重启完成"), 6000);
      } catch (e) {
        showToast((isEn ? "Explorer restart failed: " : "重启资源管理器失败: ") + e.message, 5000);
      } finally {
        const b2 = document.getElementById("btn-restart-explorer");
        if (b2) b2.disabled = false;
      }
    }

    async function doResetLeaker(svc) {
      const isEn = currentLang === "en-US";
      showToast(isEn ? ("Resetting high-handle service " + svc + "...") : ("正在安全重置高句柄服务 " + svc + "（若弹出 UAC 请允许）..."), 4500);
      try {
        const data = await api("/api/reset-leaker", "POST", { service: svc });
        if (data.state) renderState(data.state);
        showToast(data.output || (isEn ? ("Service " + svc + " reset completed") : ("服务 " + svc + " 重置完成")), 6500);
      } catch (e) {
        showToast((isEn ? "Service reset failed: " : "服务重置失败: ") + e.message, 5500);
      }
    }

    async function doWSLReclaim() {
      showToast("正在温和释放 WSL2 Linux 页缓存（不关闭容器）...", 4000);
      try {
        const data = await api("/api/wsl-reclaim", "POST", {});
        renderState(data.state);
        if (data.ok) {
          showToast("WSL2 页缓存清理完成：Vid 释放 " + fmtMB(data.vid_released_mb) + "，可用内存净增 " + fmtMB(data.avail_gain_mb), 6000);
        } else {
          showToast("温和清理返回: " + (data.error || data.output || "未检测到运行中的 WSL 实例"), 5000);
        }
      } catch (e) {
        showToast("WSL 页缓存清理失败: " + e.message);
      }
    }

    async function doWSLShutdown() {
      showToast("正在执行 wsl --shutdown 释放虚拟化锁页，请稍候...", 5000);
      try {
        const data = await api("/api/wsl-shutdown", "POST", {});
        renderState(data.state);
        if (data.ok) {
          const cfgNote = data.wslconfig_updated ? "；已同步在 .wslconfig 开启自动内存回收" : "";
          showToast("WSL2 已安全关停：Vid 锁页释放 " + fmtMB(data.vid_released_mb) + "，系统可用物理内存净增 " + fmtMB(data.avail_gain_mb) + cfgNote, 6500);
        } else {
          showToast("执行 wsl --shutdown 返回: " + (data.error || data.output || "未知错误"), 5500);
        }
      } catch (e) {
        showToast("WSL 释放请求失败: " + e.message);
      }
    }

    let exportToastTimer = null;
    let lastExportPath = "";
    function showExportToast(filename, fullPath, sizeBytes) {
      const el = document.getElementById("export-toast");
      if (!el) return;
      lastExportPath = fullPath || "";
      const kb = Math.max(1, Math.round((sizeBytes || 0) / 1024));
      el.innerHTML =
        '<svg class="ico ico-sm" style="color:#34d399;flex-shrink:0" viewBox="0 0 24 24"><polyline points="20 6 9 17 4 12"/></svg>' +
        '<div style="flex:1;min-width:0">' +
        '  <div style="font-weight:700;color:#fff;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">' + esc(filename) + '</div>' +
        '  <div style="font-size:11px;color:#94a3b8">已保存至下载目录 · ' + kb + ' KB</div>' +
        '</div>' +
        '<button class="export-toast-btn" onclick="openExportedFolder()">打开目录</button>' +
        '<button class="export-toast-btn" onclick="hideExportToast()">关闭</button>';
      el.classList.add("show");
      clearTimeout(exportToastTimer);
      exportToastTimer = setTimeout(hideExportToast, 7000);
    }

    function hideExportToast() {
      const el = document.getElementById("export-toast");
      if (el) el.classList.remove("show");
    }

    async function openExportedFolder() {
      if (!lastExportPath) return;
      try {
        await api("/api/export-report?mode=open&path=" + encodeURIComponent(lastExportPath), "POST", {});
        hideExportToast();
      } catch (e) {
        showToast("打开目录失败: " + e.message, 4000);
      }
    }

    async function doExportReport() {
      try {
        const data = await api("/api/export-report?mode=save", "POST", {});
        if (data && data.ok) {
          showExportToast(data.filename, data.path, data.size_bytes);
        } else {
          showToast("导出报告失败", 4500);
        }
      } catch (e) {
        showToast("导出报告失败: " + e.message, 5000);
      }
    }

    applyStaticI18N();
    refreshState();
    setInterval(() => {
      if (!document.hidden) {
        refreshState();
      }
    }, 2500);
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) {
        refreshState();
      }
    });
