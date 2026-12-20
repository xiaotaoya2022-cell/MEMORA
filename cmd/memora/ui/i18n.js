const I18N = {
      "zh-CN": {
        topbar_title: "MEMORA · 智能性能调度与内存真相中心",
        admin_ok: "管理员权限就绪",
        admin_std: "标准权限 (提权将触发 UAC)",
        admin_checking: "权限检测中",
        baseline_guarding: "空载基线守护中",
        baseline_managed: "空载基线守护 · 托管 {n} 个",
        baseline_reboot: "待重启释放 {size} 历史内核残留",
        baseline_closed: "调度已关闭 · 仅真实观测",
        export_report: "导出 24h 诊断报告",
        tip_min_title: "收起至任务栏",
        tip_min_sub: "最小化窗口至底部任务栏，保持主界面常驻就绪",
        tip_max_expand: "全屏展开视图",
        tip_max_restore: "还原窗口尺寸",
        tip_max_expand_sub: "最大化展开工作区，获得更充裕的进程与账本视野",
        tip_max_restore_sub: "恢复默认悬浮桌面尺寸",
        tip_lite_title: "轻量模式",
        tip_lite_sub: "收起主窗至托盘与贴边光尺，闲置自动释放界面内存",
        hero_title: "性能调度面板",
        mode_guard_on: "智能调度中",
        mode_guard_off: "已关闭",
        mem_usage_title: "物理内存占用率",
        hero_used_lbl: "已用 / 总量 {tot}",
        avail_phys_mem: "可用物理内存",
        calculating_tier: "计算档位中...",
        detecting_game: "前沿检测中",
        game_quieting: "{label}静音护航中",
        game_ready: "非全屏 · 调度就绪",
        family_protected: "前沿链受保护 {n} 个",
        self_stats: "自身 {ws} · {hd} 句柄",
        btn_opt_text: "立即深度释压",
        btn_opt_hint: "安全收紧闲置后台/服务工作集、文件缓存与低优待机页",
        btn_opt_ext_text: "强力全域释压（含服务与缓存）",
        mode_btn_guard: "智能调度",
        mode_btn_close: "关闭",
        sync_connecting: "正在连接本地真实状态源...",
        sync_note: "最近采样 {time} · 每 2.5 秒实时同步",
        overview_title: "性能概览与物理内存真实拆解",
        overview_sub: "(仅悬停用量彩条查看精细拆解)",
        commit_loading: "提交与页面链表加载中...",
        active_procs: "活跃进程 {n} 个",
        bd_apps_single: "应用独占工作集",
        bd_apps_active: "前台与活跃独占",
        bd_vid_label: "WSL2 / Vid 锁页",
        bd_idle_label: "后台静默驻留",
        bd_zombie_label: "僵尸 / 内核泄漏",
        bd_kernel_label: "常规内核 · 共享与缓存",
        bd_avail_label: "可用内存(含待机)",
        bd_pct_app_single: "% · 程序真实独占",
        bd_pct_app_active: "% · 前沿/系统真实独占",
        bd_pct_vid: "% · 虚机锁定",
        bd_pct_idle: "% · 非前沿后台驻留",
        bd_pct_zombie: "% · 内核对象/PTE",
        bd_pct_kernel: "% · Pool+共享映射",
        bd_pct_avail: "% · 系统随时分配",
        sp_use_title: "物理内存使用率",
        sp_apps_title: "应用独占工作集",
        sp_spawn_title: "子进程派生速率",
        sp_avail_title: "可立即可用内存",
        tab_smart: "智能感知与动态调度",
        tab_truth: "真相归因与派生治理",
        tab_managed: "进程视图与日志",
        tab_ledger: "长期静默账本",
        badge_truth_healthy: "健康",
        badge_truth_alerts: "{n} 项告警",
        smart_hdr_sub: "开关改动立即落盘生效；关闭「智能调度」或任意子开关时自动归还被约束进程的 OS 默认优先级",
        chk_softprio: "低内存优先级 (Low / VeryLow)",
        sw_smart_title: "智能内存分级调度",
        sw_eco_title: "后台进程 CPU / EcoQoS 能效调度",
        sw_storm_title: "子进程派生风暴压制",
        sw_standby_title: "待机缓存与修改页智能清洗",
        sw_full_title: "全屏游戏 / 创作自动静音护航",
        sw_edge_title: "贴边真相光尺 (Edge Horizon)",
        sw_startup_title: "开机自启动",
        pill_autolearn_on: "自动名单学习中",
        pill_autolearn_off: "手动名单模式",
        pill_edge_hidden: "已隐藏",
        pill_edge_left: "左侧贴边",
        pill_edge_right: "右侧贴边",
        baseline_explain: "<b>空载基线守恒原理</b>：MEMORA 绝不触碰前台窗口链（浏览器/编辑器/语言服务/全屏应用），仅约束长期闲置的后台膨大工作集与恶意派生宿主，使日常使用贴近“空载基线 + 正常前台应用”的真实物理占用。",
        truth_storm_title: "自动压制名单与高频派生拦截",
        truth_storm_sub: "开启自动学习后，捕获到反复派生或泄漏宿主会自动记住并在重启后持续压制",
        btn_autolearn_on: "自动拉入压制名单：已开启",
        btn_autolearn_off: "自动拉入压制名单：已关闭",
        btn_suppress_storms: "立即压制高频派生源",
        inp_storm_ph: "输入后台进程名加入压制名单，例如 xxx.exe",
        btn_add_storm: "+ 加入名单",
        spawner_card_title: "高频子进程派生源（近 5 分钟）",
        spawner_card_sub: "点击「+ 名单」可永久加入自动压制",
        btn_burst_capture: "脉冲抓捕短命源",
        th_pid: "PID",
        th_host_proc: "宿主进程",
        th_spawn_count: "派生次数",
        th_status: "状态",
        th_action: "操作",
        spawner_empty: "暂未观察到高频派生子进程宿主",
        managed_title: "受管后台进程视图",
        managed_summary: " · {n} 个受管",
        btn_restore_all: "全部释放",
        inp_search_ph: "搜索进程名或 PID...",
        whitelist_title: "进程白名单（永不收紧/降档/压制）",
        inp_wl_ph: "输入或选择任意运行中进程（支持省略 .exe，如 QuickLook）",
        btn_add_wl: "+ 添加白名单",
        btn_pick_wl: "拾取窗口",
        pick_modal_title: "选择白名单保护范围",
        pick_modal_sub: "已精准命中目标窗口，请选择仅保护当前进程或连坐整个应用家族",
        pick_single_title: "仅保护当前进程",
        pick_single_badge: "精准",
        pick_single_desc: "只将当前命中的可执行文件加入白名单",
        pick_family_title: "连坐整个应用家族",
        pick_family_badge: "推荐",
        pick_family_desc: "一次性保护母进程、子进程及同安装目录套件",
        pick_cand_hdr: "关联进程清单（可按需取消勾选）",
        pick_dir_sub: "未来该软件在此目录下新拉起的任意辅助进程也将自动受保护",
        pick_btn_cancel: "取消",
        pick_btn_confirm: "确认加入白名单",
        filter_all: "全部",
        filter_storm: "风暴压制中",
        filter_verylow: "VeryLow 内存档",
        filter_low: "Low 内存档",
        journal_title: "实时调度与压制动作日志",
        journal_sub: "最近 30 条真实动作（可导出完整 24h JSON）",
        btn_export_json: "导出 JSON",
        lg_hours_k: "累计静默守护",
        lg_hours_s: "后台低调运行总时长",
        lg_restraint_k: "系统克制率",
        lg_restraint_s: "绝不乱杀、按需出手的采样比例",
        lg_dyn_k: "累计动态调度释放",
        lg_dyn_s: "多级工作集收敛累计效益",
        lg_peaks_k: "高压救急 / 工作集收紧",
        lg_peaks_s: "在内存告警边缘救回流畅度",
        lg_full_k: "全屏 / 游戏静音避让",
        lg_full_s: "前台独占娱乐创作零打扰",
        lg_orphan_k: "捕获并收敛孤儿链",
        lg_orphan_s: "父进程已退出却残留后台的进程",
        lg_storm_k: "压制派生风暴宿主",
        lg_storm_s: "已阻断子进程狂刷句柄",
        lg_leak_k: "内核级异常目击次数",
        lg_leak_s: "历史僵尸内核对象追踪",
        lg_leak_recent: "最近内核目击: {desc}",
        baseline_card_title: "全周期本机空载基线守恒对比",
        baseline_card_sub: "验证连续运行后空载真实物理占用是否守恒",
        baseline_drift_calc: "统计中",
        th_date: "日期",
        th_min_used: "最低真实占用",
        th_min_commit: "最低私有提交",
        th_vm_locked: "虚机/容器锁页",
        th_eprocess_peak: "内核 Process 峰值",
        baseline_empty: "暂无跨天记录",
        culprit_card_title: "后台虚高膨胀罪魁榜 Top 5",
        culprit_card_sub: "基于本地调度账本统计虚高膨胀与实测回收归因",
        culprit_badge: "真实归因",
        th_bg_proc: "后台进程",
        th_trim_hits: "收敛",
        th_peak_ws: "峰值工作集",
        th_saved_tot: "累计省下",
        th_strategy: "策略",
        culprit_empty: "暂无后台膨胀收敛归因记录",
        strat_rebound: "防反扑软抑",
        strat_trim: "分级收紧",
        strat_storm: "风暴压制",
        strat_managed: "能效托管"
      },
      "en-US": {
        topbar_title: "MEMORA · Performance & Memory Center",
        admin_ok: "Admin Ready",
        admin_std: "Standard User",
        admin_checking: "Checking...",
        baseline_guarding: "Baseline Guarding",
        baseline_managed: "Baseline Guard · {n}",
        baseline_reboot: "Reboot pending ({size} residues)",
        baseline_closed: "Dispatch Off · Observing",
        export_report: "Export 24h Report",
        tip_min_title: "Minimize to Taskbar",
        tip_min_sub: "Keep window on taskbar, ready for instant access",
        tip_max_expand: "Full Workspace View",
        tip_max_restore: "Restore Window Size",
        tip_max_expand_sub: "Maximize workspace for broad process and ledger visibility",
        tip_max_restore_sub: "Restore floating desktop dimensions",
        tip_lite_title: "Lite Mode",
        tip_lite_sub: "Fold to tray & Edge Horizon, automatically frees UI RAM when idle",
        hero_title: "Performance Dispatch",
        mode_guard_on: "Smart Dispatching",
        mode_guard_off: "Disabled",
        mem_usage_title: "Physical RAM Usage",
        hero_used_lbl: "Used / Total {tot}",
        avail_phys_mem: "Available Physical RAM",
        calculating_tier: "Calculating tier...",
        detecting_game: "Detecting foreground...",
        game_quieting: "{label} Quiet Escort Active",
        game_ready: "Windowed · Dispatch Ready",
        family_protected: "Foreground Chain Protected: {n}",
        self_stats: "Self {ws} · {hd} handles",
        btn_opt_text: "Deep Pressure Relief Now",
        btn_opt_hint: "Safely trims idle background/service working sets, file cache & standby pages",
        btn_opt_ext_text: "Global Relief (Services & Cache)",
        mode_btn_guard: "Smart Dispatch",
        mode_btn_close: "Off",
        sync_connecting: "Connecting to local kernel telemetry...",
        sync_note: "Latest sample {time} · Sync every 2.5s",
        overview_title: "Telemetry Overview & Physical RAM Breakdown",
        overview_sub: "(Hover over the colored bar for detailed analysis)",
        commit_loading: "Loading commit and page lists...",
        active_procs: "Active Processes: {n}",
        bd_apps_single: "App Exclusive WS",
        bd_apps_active: "Foreground & Active",
        bd_vid_label: "WSL2 / Vid Locked",
        bd_idle_label: "Background Idle",
        bd_zombie_label: "Zombie / Kernel Leak",
        bd_kernel_label: "Kernel / Shared / Cache",
        bd_avail_label: "Available (w/ Standby)",
        bd_pct_app_single: "% · Private exclusive",
        bd_pct_app_active: "% · Foreground/System",
        bd_pct_vid: "% · Hyper-V locked",
        bd_pct_idle: "% · Idle non-foreground",
        bd_pct_zombie: "% · Kernel objects/PTE",
        bd_pct_kernel: "% · Pool + shared maps",
        bd_pct_avail: "% · Ready to allocate",
        sp_use_title: "RAM Usage",
        sp_apps_title: "App Exclusive WS",
        sp_spawn_title: "Spawn Storm Rate",
        sp_avail_title: "Instant Avail RAM",
        tab_smart: "Smart Dispatch",
        tab_truth: "Diagnostics & Storms",
        tab_managed: "Processes & Logs",
        tab_ledger: "Quiet Ledger",
        badge_truth_healthy: "Healthy",
        badge_truth_alerts: "{n} Alerts",
        smart_hdr_sub: "Changes take effect immediately; turning off Smart Dispatch restores processes to OS default priority",
        chk_softprio: "Low RAM Priority (Low / VeryLow)",
        sw_smart_title: "Tiered Dynamic Scheduling",
        sw_eco_title: "Background CPU / EcoQoS Efficiency",
        sw_storm_title: "Spawn Storm Suppression",
        sw_standby_title: "Standby Cache & Modified Page Flush",
        sw_full_title: "Fullscreen Game / Work Quiet Escort",
        sw_edge_title: "Edge Horizon (Docked Light Ruler)",
        sw_startup_title: "Launch at Startup",
        pill_autolearn_on: "Auto-Learning Storm List",
        pill_autolearn_off: "Manual List Mode",
        pill_edge_hidden: "Hidden",
        pill_edge_left: "Left Docked",
        pill_edge_right: "Right Docked",
        baseline_explain: "<b>Idle Baseline Conservation</b>: MEMORA strictly avoids foreground chains (browsers, IDEs, language servers, fullscreen apps), managing only long-idle bloat and storm spawners to keep daily usage anchored to true baseline levels.",
        truth_storm_title: "Auto-Suppression List & Storm Interception",
        truth_storm_sub: "With auto-learning enabled, repeatedly spawning or leaking hosts are permanently suppressed across restarts",
        btn_autolearn_on: "Auto-Learn List: Enabled",
        btn_autolearn_off: "Auto-Learn List: Disabled",
        btn_suppress_storms: "Suppress High-Freq Spawners Now",
        inp_storm_ph: "Enter process name to suppress, e.g., xxx.exe",
        btn_add_storm: "+ Add to List",
        spawner_card_title: "High-Frequency Spawners (Last 5 mins)",
        spawner_card_sub: "Click '+ List' to permanently add to suppression list",
        btn_burst_capture: "Burst Capture (2.5s)",
        th_pid: "PID",
        th_host_proc: "Host Process",
        th_spawn_count: "Spawns",
        th_status: "Status",
        th_action: "Action",
        spawner_empty: "No high-frequency child spawners observed",
        managed_title: "Managed Processes",
        managed_summary: " · {n} managed",
        btn_restore_all: "Release All",
        inp_search_ph: "Search process or PID...",
        whitelist_title: "Whitelist (Protected)",
        inp_wl_ph: "Type or pick any running process (e.g. QuickLook or QuickLook.exe)",
        btn_add_wl: "+ Whitelist",
        btn_pick_wl: "Pick Window",
        pick_modal_title: "Choose Whitelist Scope",
        pick_modal_sub: "Window captured. Protect only this process or its entire app family & suite.",
        pick_single_title: "This Process Only",
        pick_single_badge: "Exact",
        pick_single_desc: "Add only the clicked executable to the whitelist",
        pick_family_title: "Entire App Family",
        pick_family_badge: "Recommended",
        pick_family_desc: "Protect parent, child tree, and same-folder suite helpers together",
        pick_cand_hdr: "Related processes (uncheck any to exclude)",
        pick_dir_sub: "Future helper executables launched from this folder will also be protected",
        pick_btn_cancel: "Cancel",
        pick_btn_confirm: "Add to Whitelist",
        filter_all: "All",
        filter_storm: "Storm Suppressed",
        filter_verylow: "VeryLow Tier",
        filter_low: "Low Tier",
        journal_title: "Dispatch & Storm Journal",
        journal_sub: "Recent 30 actions (24h JSON export)",
        btn_export_json: "Export JSON",
        lg_hours_k: "Quiet Stewardship",
        lg_hours_s: "Total silent runtime in background",
        lg_restraint_k: "System Restraint Rate",
        lg_restraint_s: "Sampling ratio with zero intrusion or kill",
        lg_dyn_k: "Dynamic Scheduled Reclaim",
        lg_dyn_s: "Cumulative multi-tier working set savings",
        lg_peaks_k: "Pressure Saves / Trim Actions",
        lg_peaks_s: "Safely relieved under tight memory thresholds",
        lg_full_k: "Fullscreen Quiet Skips",
        lg_full_s: "Zero-interference during games & creation",
        lg_orphan_k: "Orphan Chains Converged",
        lg_orphan_s: "Remnants whose parent processes exited",
        lg_storm_k: "Storm Spawners Suppressed",
        lg_storm_s: "Blocked recursive handle-flooding hosts",
        lg_leak_k: "Kernel Anomalies Witnessed",
        lg_leak_s: "Historical zombie kernel object observations",
        lg_leak_recent: "Recent kernel sighting: {desc}",
        baseline_card_title: "All-Time Idle Baseline Conservation",
        baseline_card_sub: "Verifying whether idle physical footprint remains conserved over time",
        baseline_drift_calc: "Calculating",
        th_date: "Date",
        th_min_used: "Min Used",
        th_min_commit: "Min Commit",
        th_vm_locked: "VM Locked",
        th_eprocess_peak: "Proc Peak",
        baseline_empty: "No multi-day records available yet",
        culprit_card_title: "Top 5 Background Bloat Culprits",
        culprit_card_sub: "Real attribution based on local dispatch ledger and verified savings",
        culprit_badge: "Real Attribution",
        th_bg_proc: "Process",
        th_trim_hits: "Hits",
        th_peak_ws: "Peak WS",
        th_saved_tot: "Total Saved",
        th_strategy: "Strategy",
        culprit_empty: "No bloat attribution records yet",
        strat_rebound: "Soft Anti-Rebound",
        strat_trim: "Tiered Trim",
        strat_storm: "Storm Throttled",
        strat_managed: "EcoQoS Managed"
      }
    };

    function t(key, params) {
      const dict = I18N[currentLang] || I18N["zh-CN"];
      let str = dict[key] != null ? dict[key] : (I18N["zh-CN"][key] != null ? I18N["zh-CN"][key] : key);
      if (params) {
        for (const k in params) {
          str = str.replace(new RegExp("{" + k + "}", "g"), params[k]);
        }
      }
      return str;
    }

    function translateSmartLabel(lbl) {
      if (!lbl) return t("calculating_tier");
      if (currentLang === "en-US") {
        if (lbl.indexOf("四级") >= 0 || lbl.indexOf("紧急") >= 0) return "Tier 4 · Critical Rescue";
        if (lbl.indexOf("三级") >= 0 || lbl.indexOf("高压") >= 0) return "Tier 3 · High Pressure Relief";
        if (lbl.indexOf("二级") >= 0 || lbl.indexOf("平衡") >= 0) return "Tier 2 · Balanced Schedule";
        if (lbl.indexOf("一级") >= 0 || lbl.indexOf("巡航") >= 0) return "Tier 1 · Light Cruise";
      }
      return lbl;
    }

    function translateFullscreenLabel(lbl) {
      if (!lbl) return "Fullscreen";
      if (currentLang === "en-US") {
        if (lbl.indexOf("全屏") >= 0) return "Fullscreen";
        if (lbl.indexOf("游戏") >= 0) return "Game";
      }
      return lbl;
    }

    function translateStrategy(st) {
      if (!st) return "";
      if (currentLang === "en-US") {
        if (st.indexOf("防反扑") >= 0) return t("strat_rebound");
        if (st.indexOf("分级") >= 0) return t("strat_trim");
        if (st.indexOf("风暴") >= 0) return t("strat_storm");
        if (st.indexOf("托管") >= 0) return t("strat_managed");
      }
      return st;
    }

    function applyStaticI18N() {
      document.documentElement.lang = currentLang;
      const setTxt = (id, val) => { const el = document.getElementById(id); if (el) el.textContent = val; };
      const setHTML = (id, val) => { const el = document.getElementById(id); if (el) el.innerHTML = val; };

      setTxt("lang-label", currentLang === "zh-CN" ? "EN" : "中文");
      setTxt("topbar-title", t("topbar_title"));
      setTxt("topbar-export-text", t("export_report"));
      setTxt("hero-title-text", t("hero_title"));
      setTxt("gauge-sub-text", t("mem_usage_title"));
      setTxt("hero-avail-lbl", t("avail_phys_mem"));
      setTxt("btn-opt-text", t("btn_opt_text"));
      setTxt("btn-primary-hint-text", t("btn_opt_hint"));
      setTxt("btn-opt-ext-text", t("btn_opt_ext_text"));
      setTxt("mode-guard", t("mode_btn_guard"));
      setTxt("mode-observe", t("mode_btn_close"));
      setTxt("overview-title-text", t("overview_title"));
      setTxt("overview-sub-text", t("overview_sub"));
      setTxt("bd-zombie-label", t("bd_zombie_label"));
      setTxt("bd-kernel-label", t("bd_kernel_label"));
      setTxt("bd-avail-label", t("bd_avail_label"));

      setTxt("sp-use-lbl", t("sp_use_title"));
      setTxt("sp-apps-lbl", t("sp_apps_title"));
      setTxt("sp-spawn-lbl", t("sp_spawn_title"));
      setTxt("sp-avail-lbl", t("sp_avail_title"));

      setTxt("tab-title-smart", t("tab_smart"));
      setTxt("tab-title-truth", t("tab_truth"));
      setTxt("tab-title-managed", t("tab_managed"));
      setTxt("tab-title-ledger", t("tab_ledger"));

      setTxt("smart-hdr-sub", t("smart_hdr_sub"));
      setTxt("chk-softprio-lbl", t("chk_softprio"));
      setTxt("sw-smart-lbl", t("sw_smart_title"));
      setTxt("sw-eco-lbl", t("sw_eco_title"));
      setTxt("sw-storm-lbl", t("sw_storm_title"));
      setTxt("sw-standby-lbl", t("sw_standby_title"));
      setTxt("sw-full-lbl", t("sw_full_title"));
      setTxt("sw-edge-lbl", t("sw_edge_title"));
      setTxt("sw-startup-lbl", t("sw_startup_title"));
      setHTML("baseline-explain-content", t("baseline_explain"));

      setTxt("truth-storm-title-text", t("truth_storm_title"));
      setTxt("truth-storm-sub-text", t("truth_storm_sub"));
      setTxt("btn-suppress-storm-text", t("btn_suppress_storms"));
      const inpStorm = document.getElementById("inp-storm-name");
      if (inpStorm) inpStorm.placeholder = t("inp_storm_ph");
      setTxt("btn-add-storm-btn", t("btn_add_storm"));
      setTxt("spawner-card-title-text", t("spawner_card_title"));
      setTxt("spawner-card-sub-text", t("spawner_card_sub"));
      setTxt("btn-burst-spawners-txt", t("btn_burst_capture"));

      const thSpawners = document.getElementById("th-row-spawners");
      if (thSpawners) {
        thSpawners.innerHTML = "<th>" + t("th_pid") + "</th><th>" + t("th_host_proc") + "</th><th class=\"num\">" + t("th_spawn_count") + "</th><th>" + t("th_status") + "</th><th class=\"num\">" + t("th_action") + "</th>";
      }

      setTxt("managed-title-text", t("managed_title"));
      setTxt("btn-restore-all-btn", t("btn_restore_all"));
      const procSearch = document.getElementById("proc-search");
      if (procSearch) procSearch.placeholder = t("inp_search_ph");
      setTxt("whitelist-title-text", t("whitelist_title"));
      const inpWl = document.getElementById("inp-wl-name");
      if (inpWl) inpWl.placeholder = t("inp_wl_ph");
      setTxt("btn-add-wl-btn", t("btn_add_wl"));
      setTxt("btn-pick-wl-txt", t("btn_pick_wl"));
      setTxt("pick-modal-title", t("pick_modal_title"));
      setTxt("pick-modal-sub", t("pick_modal_sub"));
      setTxt("pick-single-title", t("pick_single_title"));
      setTxt("pick-single-badge", t("pick_single_badge"));
      setTxt("pick-single-desc", t("pick_single_desc"));
      setTxt("pick-family-title", t("pick_family_title"));
      setTxt("pick-family-badge", t("pick_family_badge"));
      setTxt("pick-family-desc", t("pick_family_desc"));
      setTxt("pick-cand-hdr-txt", t("pick_cand_hdr"));
      setTxt("pick-dir-sub", t("pick_dir_sub"));
      setTxt("pick-btn-cancel", t("pick_btn_cancel"));
      setTxt("pick-btn-confirm", t("pick_btn_confirm"));

      setTxt("flt-lbl-all", t("filter_all"));
      setTxt("flt-lbl-storm", t("filter_storm"));
      setTxt("flt-lbl-verylow", t("filter_verylow"));
      setTxt("flt-lbl-low", t("filter_low"));

      setTxt("journal-title-text", t("journal_title"));
      setTxt("journal-sub-text", t("journal_sub"));
      setTxt("btn-export-json-text", t("btn_export_json"));

      setTxt("lg-k-hours", t("lg_hours_k"));
      setTxt("lg-s-hours", t("lg_hours_s"));
      setTxt("lg-k-restraint", t("lg_restraint_k"));
      setTxt("lg-s-restraint", t("lg_restraint_s"));
      setTxt("lg-k-dyn", t("lg_dyn_k"));
      setTxt("lg-s-dyn", t("lg_dyn_s"));
      setTxt("lg-k-peaks", t("lg_peaks_k"));
      setTxt("lg-s-peaks", t("lg_peaks_s"));
      setTxt("lg-k-full", t("lg_full_k"));
      setTxt("lg-s-full", t("lg_full_s"));
      setTxt("lg-k-orphan", t("lg_orphan_k"));
      setTxt("lg-s-orphan", t("lg_orphan_s"));
      setTxt("lg-k-storm", t("lg_storm_k"));
      setTxt("lg-s-storm", t("lg_storm_s"));
      setTxt("lg-k-leak", t("lg_leak_k"));
      setTxt("lg-leak-desc", t("lg_leak_s"));

      setTxt("baseline-card-title-text", t("baseline_card_title"));
      setTxt("baseline-card-sub-text", t("baseline_card_sub"));
      const thBaselines = document.getElementById("th-row-baselines");
      if (thBaselines) {
        thBaselines.innerHTML = "<th>" + t("th_date") + "</th><th class=\"num\">" + t("th_min_used") + "</th><th class=\"num\">" + t("th_min_commit") + "</th><th class=\"num\">" + t("th_vm_locked") + "</th><th class=\"num\">" + t("th_eprocess_peak") + "</th>";
      }

      setTxt("culprit-card-title-text", t("culprit_card_title"));
      setTxt("culprit-card-sub-text", t("culprit_card_sub"));
      setTxt("culprit-badge-text", t("culprit_badge"));
      const thCulprits = document.getElementById("th-row-culprits");
      if (thCulprits) {
        thCulprits.innerHTML = "<th>" + t("th_bg_proc") + "</th><th class=\"num\">" + t("th_trim_hits") + "</th><th class=\"num\">" + t("th_peak_ws") + "</th><th class=\"num\">" + t("th_saved_tot") + "</th><th>" + t("th_strategy") + "</th>";
      }
    }

    function toggleLanguage() {
      currentLang = (currentLang === "zh-CN" ? "en-US" : "zh-CN");
      langSyncPendingUntil = Date.now() + 3000;
      localStorage.setItem("memora_lang", currentLang);
      applyStaticI18N();
      api("/api/toggle", "POST", { key: "language", value: currentLang }).then(s => {
        if (s && s.assessment) renderState(s);
      }).catch(() => {});
      if (latestState) {
        if (latestState.config) latestState.config.language = currentLang;
        renderState(latestState);
      }
      requestAnimationFrame(() => {
        syncTabSlider();
        syncFilterSlider();
      });
      showToast(currentLang === "en-US" ? "Switched to English" : "已切换为简体中文", 2000);
    }
