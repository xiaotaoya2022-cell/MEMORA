package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"

	"memora/internal/config"
	"memora/internal/engine"
	"memora/internal/journal"
	"memora/internal/ledger"
	"memora/internal/proc"
	"memora/internal/winmem"
)

const maxHistoryPoints = 60

//go:embed memora.ico
var embeddedAppICO []byte

//go:embed memora_logo.png
var embeddedLogoPNG []byte

type historyPoint struct {
	Time        string  `json:"time"`
	InUsePct    float64 `json:"in_use_pct"`
	AvailGB     float64 `json:"avail_gb"`
	PrivateWSGB float64 `json:"private_ws_gb"`
	SpawnRate   float64 `json:"spawn_rate"`
	VidGB       float64 `json:"vid_gb"`
	ZombieGB    float64 `json:"zombie_gb"`
}

type assessmentDTO struct {
	At              time.Time              `json:"at"`
	TotalPhysBytes  uint64                 `json:"total_phys_bytes"`
	InUseBytes      uint64                 `json:"in_use_bytes"`
	AvailPhysBytes  uint64                 `json:"avail_phys_bytes"`
	InUsePct        float64                `json:"in_use_pct"`
	AvailPct        float64                `json:"avail_pct"`
	CommitBytes     uint64                 `json:"commit_bytes"`
	TotalCommit     uint64                 `json:"total_commit_bytes"`
	CommitPct       float64                `json:"commit_pct"`
	CommitWarning   bool                   `json:"commit_warning,omitempty"`
	CommitCritical  bool                   `json:"commit_critical,omitempty"`
	KernelTotal     uint64                 `json:"kernel_total_bytes"`
	KernelPaged     uint64                 `json:"kernel_paged_bytes"`
	KernelNonpaged  uint64                 `json:"kernel_nonpaged_bytes"`
	StandbyBytes    uint64                 `json:"standby_bytes"`
	ModifiedBytes   uint64                 `json:"modified_bytes"`
	FreeBytes       uint64                 `json:"free_bytes"`
	HasPages        bool                   `json:"has_pages"`
	WSBytes         uint64                 `json:"ws_bytes"`
	PrivateWSBytes  uint64                 `json:"private_ws_bytes"`
	PrivateBytes    uint64                 `json:"private_bytes"`
	ProcessCount    int                    `json:"process_count"`
	ProcessComplete bool                   `json:"process_complete"`
	ResidualBytes   int64                  `json:"residual_bytes"`
	InUseSlope      float64                `json:"in_use_slope"`
	CommitSlope     float64                `json:"commit_slope"`
	StandbySlope    float64                `json:"standby_slope"`
	Kind            string                 `json:"kind"`
	Severity        int                    `json:"severity"`
	FullscreenState uint32                 `json:"fullscreen_state"`
	FullscreenQuiet bool                   `json:"fullscreen_quiet"`
	FullscreenLabel string                 `json:"fullscreen_label"`
	FamilyProtected int                    `json:"family_protected"`
	SoftManaged     int                    `json:"soft_managed"`
	SmartTier             int                    `json:"smart_tier"`
	SmartLabel            string                 `json:"smart_label"`
	SpawnRatePerMin       float64                 `json:"spawn_rate_per_min"`
	TopSpawners           []engine.SpawnerStat    `json:"top_spawners"`
	BurstSpawners         []proc.BurstSpawnerStat `json:"burst_spawners,omitempty"`
	Orphans               []engine.OrphanProcess  `json:"orphans"`
	AdaptiveCooldownProcs []string                `json:"adaptive_cooldown_procs,omitempty"`
	KernelLeakBackoff     bool                    `json:"kernel_leak_backoff,omitempty"`
	AFKFrozenCount        int                     `json:"afk_frozen_count,omitempty"`
	AFKFrozenNames        []string                `json:"afk_frozen_names,omitempty"`
	SoftCappedCount       int                     `json:"soft_capped_count,omitempty"`
	GitDirectOptimized    bool                    `json:"git_direct_optimized,omitempty"`
	ETWActive             bool                    `json:"etw_active,omitempty"`
}

type bloatCulpritDTO struct {
	Name             string  `json:"name"`
	TrimHits         int     `json:"hits"`
	MaxWorkingSetMB  float64 `json:"max_ws_mb"`
	TotalReclaimedMB float64 `json:"reclaimed_mb"`
	AdaptiveCooldown bool    `json:"adaptive_cooldown"`
}

type baselineComparisonDTO struct {
	DaysTracked      int     `json:"days_tracked"`
	FirstDate        string  `json:"first_date"`
	FirstMinInUseMB  float64 `json:"first_min_in_use_mb"`
	LatestDate       string  `json:"latest_date"`
	LatestMinInUseMB float64 `json:"latest_min_in_use_mb"`
	DriftMB          float64 `json:"drift_mb"`
	Stable           bool    `json:"stable"`
}

type ledgerDTO struct {
	Data          ledger.Data `json:"data"`
	RestraintRate float64     `json:"restraint_rate"`
	AvgReclaimMB  float64     `json:"avg_reclaim_mb"`
}

type dashboardState struct {
	Version            string                      `json:"version"`
	Mode               string                      `json:"mode"`
	IsAdmin            bool                        `json:"is_admin"`
	UpdatedAt          time.Time                   `json:"updated_at"`
	SelfWSBytes        uint64                      `json:"self_ws_bytes"`
	SelfHandles        uint32                      `json:"self_handles"`
	Config             config.Config               `json:"config"`
	Assessment         assessmentDTO               `json:"assessment"`
	Breakdown          engine.MemoryBreakdown      `json:"breakdown"`
	Deep               engine.DeepDiagnosis        `json:"deep"`
	LeakForecast       engine.LeakForecast         `json:"leak_forecast"`
	ManagedProcesses   []engine.ManagedProcessInfo `json:"managed_processes"`
	RecentJournal      []journal.Entry             `json:"recent_journal"`
	Ledger             ledgerDTO                   `json:"ledger"`
	BloatCulprits       []bloatCulpritDTO           `json:"bloat_culprits"`
	BaselineComparison  baselineComparisonDTO       `json:"baseline_comparison"`
	History             []historyPoint              `json:"history"`
	RunningProcessNames []string                    `json:"running_process_names,omitempty"`
	StartupEnabled      bool                        `json:"startup_enabled"`
	StartupMode         string                      `json:"startup_mode,omitempty"`
	PendingPick         *proc.WindowPickResult      `json:"pending_pick,omitempty"`
	PendingPickID       uint64                      `json:"pending_pick_id,omitempty"`
}

type toggleRequest struct {
	Key     string `json:"key"`
	Enabled bool   `json:"enabled"`
	Value   string `json:"value,omitempty"`
}

// dashboardServer serves the loopback Control & Truth UI and JSON API.
type dashboardServer struct {
	token          string
	listener       net.Listener
	server         *http.Server
	runOnEngine    func(func(*engine.Engine)) error
	onModeChange   func(string)
	onConfigChange func(config.Config)
	lg             *ledger.Ledger

	mu         sync.RWMutex
	cfg        config.Config
	latest     engine.Assessment
	hasLatest  bool
	lastProcs  []proc.Info
	selfWS     uint64
	selfHandle uint32
	deep           engine.DeepDiagnosis
	hasDeep        bool
	lastDeepAt     time.Time
	breakdown      engine.MemoryBreakdown
	managed        []engine.ManagedProcessInfo
	recentJ        []journal.Entry
	culprits       []bloatCulpritDTO
	lastCulpritsAt time.Time
	lastClientAt     time.Time
	history          []historyPoint
	startupEnabled   bool
	startupMode      string
	lastStartupCheck time.Time
	pendingPick      *proc.WindowPickResult
	pendingPickID    uint64

	optMu          sync.Mutex
	optInFlight    bool
	lastOptAt      time.Time
	lastOptExtreme bool
	lastOptRes     engine.OptimizeResult
	deepRefreshing bool
}

func (d *dashboardServer) isClientActiveLocked() bool {
	if !d.lastClientAt.IsZero() && time.Since(d.lastClientAt) < 15*time.Second {
		return true
	}
	return dashHWND.Load() != 0 && dashHiddenSince.Load() == 0
}

func newDashboardServer(
	cfg config.Config,
	lg *ledger.Ledger,
	runOnEngine func(func(*engine.Engine)) error,
	onModeChange func(string),
) (*dashboardServer, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, fmt.Errorf("generate dashboard token: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen loopback: %w", err)
	}

	d := &dashboardServer{
		token:        hex.EncodeToString(raw[:]),
		listener:     ln,
		runOnEngine:  runOnEngine,
		onModeChange: onModeChange,
		lg:           lg,
		cfg:          cfg,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", d.handleIndex)
	mux.HandleFunc("/ui/styles.css", d.handleUIStyles)
	mux.HandleFunc("/ui/i18n.js", d.handleUII18N)
	mux.HandleFunc("/ui/app.js", d.handleUIApp)
	mux.HandleFunc("/favicon.ico", d.handleFavicon)
	mux.HandleFunc("/logo.png", d.handleLogoPNG)
	mux.HandleFunc("/manifest.json", d.handleManifest)
	mux.HandleFunc("/api/state", d.withAuth(d.handleState))
	mux.HandleFunc("/api/deep", d.withAuth(d.handleDeep))
	mux.HandleFunc("/api/toggle", d.withAuth(d.handleToggle))
	mux.HandleFunc("/api/optimize", d.withAuth(d.handleOptimize))
	mux.HandleFunc("/api/restore", d.withAuth(d.handleRestore))
	mux.HandleFunc("/api/suppress-storms", d.withAuth(d.handleSuppressStorms))
	mux.HandleFunc("/api/storm-list", d.withAuth(d.handleStormList))
	mux.HandleFunc("/api/whitelist", d.withAuth(d.handleWhitelist))
	mux.HandleFunc("/api/pick-window", d.withAuth(d.handlePickWindow))
	mux.HandleFunc("/api/pick-clear", d.withAuth(d.handlePickClear))
	mux.HandleFunc("/api/proc-icon", d.withAuth(d.handleProcIcon))
	mux.HandleFunc("/api/export-report", d.withAuth(d.handleExportReport))
	mux.HandleFunc("/api/window-ctl", d.withAuth(d.handleWindowCtl))
	mux.HandleFunc("/api/wsl-shutdown", d.withAuth(d.handleWSLShutdown))
	mux.HandleFunc("/api/wsl-reclaim", d.withAuth(d.handleWSLReclaim))
	mux.HandleFunc("/api/fix-kernel-leak", d.withAuth(d.handleFixKernelLeak))
	mux.HandleFunc("/api/burst-spawners", d.withAuth(d.handleBurstSpawners))
	mux.HandleFunc("/api/reset-leaker", d.withAuth(d.handleResetLeaker))
	mux.HandleFunc("/api/probe-kernel-leak", d.withAuth(d.handleProbeKernelLeak))
	mux.HandleFunc("/api/restart-explorer", d.withAuth(d.handleRestartExplorer))

	d.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = d.server.Serve(ln)
	}()
	return d, nil
}

func (d *dashboardServer) SetOnConfigChange(fn func(config.Config)) {
	d.mu.Lock()
	d.onConfigChange = fn
	d.mu.Unlock()
}

func (d *dashboardServer) URL() string {
	if d.listener == nil {
		return ""
	}
	return fmt.Sprintf("http://%s/?token=%s", d.listener.Addr().String(), d.token)
}

func (d *dashboardServer) BaseURL() string {
	if d.listener == nil {
		return ""
	}
	return fmt.Sprintf("http://%s", d.listener.Addr().String())
}

func (d *dashboardServer) Close() {
	closeDashboardWindow()
	if d.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = d.server.Shutdown(ctx)
	}
}

func (d *dashboardServer) OpenWindow() {
	u := d.URL()
	if u != "" {
		openDashboardWindow(u)
	}
}

// RecordSample stores raw process snapshot metadata received from Options.OnReading.
func (d *dashboardServer) RecordSample(s engine.Sample, selfWS uint64, selfHandles uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lastProcs = s.Procs
	d.selfWS = selfWS
	d.selfHandle = selfHandles
}

// UpdateFromEngine refreshes the cached dashboard view after an engine step or mutation.
func (d *dashboardServer) UpdateFromEngine(eng *engine.Engine, a engine.Assessment, forceDeep bool, matchDrivers bool) {
	cfg := eng.ConfigSnapshot()
	managed := eng.ManagedProcesses()
	recentJ := eng.RecentJournal(30)

	d.mu.Lock()
	procs := d.lastProcs
	deepInterval := 15 * time.Second
	culpritInterval := 10 * time.Second
	if !d.isClientActiveLocked() {
		deepInterval = 120 * time.Second
		culpritInterval = 120 * time.Second
	}
	shouldDeep := forceDeep || !d.hasDeep || time.Since(d.lastDeepAt) >= deepInterval
	shouldCulprits := forceDeep || d.lastCulpritsAt.IsZero() || time.Since(d.lastCulpritsAt) >= culpritInterval
	d.mu.Unlock()

	if len(procs) == 0 && shouldDeep {
		procs, _, _ = proc.ListAll()
	}

	var deep engine.DeepDiagnosis
	var bd engine.MemoryBreakdown
	if shouldDeep {
		deep = engine.InspectDeep(a.Snap, procs, matchDrivers)
		bd = eng.ComputeAdaptiveBreakdown(a.Snap, a.PrivateWS, procs, deep)
		eng.SetKernelLeakState(deep.Leak.Suspected, bd.ZombieLeakBytes)
	}

	var culprits []bloatCulpritDTO
	if shouldCulprits {
		entries, _ := journal.Tail(filepath.Join(config.Dir(), "journal.jsonl"), 400)
		_, culprits = aggregateJournalTargets(entries, a.AdaptiveCooldownProcs, 5)
	}

	d.mu.Lock()
	d.cfg = cfg
	d.latest = a
	d.hasLatest = true
	d.managed = managed
	d.recentJ = recentJ
	if shouldCulprits {
		d.culprits = culprits
		d.lastCulpritsAt = time.Now()
	}
	if shouldDeep {
		d.deep = deep
		d.hasDeep = true
		d.lastDeepAt = time.Now()
		d.breakdown = bd
	} else {
		d.breakdown = eng.ComputeAdaptiveBreakdown(a.Snap, a.PrivateWS, procs, d.deep)
	}
	finalBD := d.breakdown
	cb := d.onConfigChange
	d.appendHistoryLocked(a, finalBD)
	d.mu.Unlock()

	if cb != nil {
		cb(cfg)
	}
	updateEdgeHorizonState(cfg, a, finalBD, true)
	maybeHibernateHiddenDashboard(a.AvailPct)
}

func (d *dashboardServer) appendHistoryLocked(a engine.Assessment, bd engine.MemoryBreakdown) {
	at := a.At
	if at.IsZero() {
		at = time.Now()
	}
	pt := historyPoint{
		Time:        at.Format("15:04:05"),
		InUsePct:    finiteFloat(100 - a.AvailPct),
		AvailGB:     finiteFloat(float64(a.Snap.AvailPhys) / (1 << 30)),
		PrivateWSGB: finiteFloat(float64(a.PrivateWS) / (1 << 30)),
		SpawnRate:   finiteFloat(a.SpawnRatePerMin),
		VidGB:       finiteFloat(float64(bd.VidBytes) / (1 << 30)),
		ZombieGB:    finiteFloat(float64(bd.ZombieLeakBytes) / (1 << 30)),
	}
	if len(d.history) >= maxHistoryPoints {
		copy(d.history, d.history[1:])
		d.history[maxHistoryPoints-1] = pt
	} else {
		d.history = append(d.history, pt)
	}
}

func (d *dashboardServer) getStartupStatusCached() (bool, string) {
	d.mu.RLock()
	fresh := !d.lastStartupCheck.IsZero() && time.Since(d.lastStartupCheck) < 60*time.Second
	en, md := d.startupEnabled, d.startupMode
	d.mu.RUnlock()
	if fresh {
		return en, md
	}
	st := queryStartupStatus()
	d.mu.Lock()
	d.startupEnabled = st.Enabled
	d.startupMode = st.Mode
	d.lastStartupCheck = time.Now()
	d.mu.Unlock()
	return st.Enabled, st.Mode
}

func (d *dashboardServer) snapshotState() dashboardState {
	startupOn, startupMode := d.getStartupStatusCached()
	d.mu.RLock()
	defer d.mu.RUnlock()

	var lData ledger.Data
	if d.lg != nil {
		lData = d.lg.Snapshot()
		lData.ReboundProcs = nil
	}
	deepCopy := d.deep
	deepCopy.ObjectTypes = nil
	if len(deepCopy.ProcGroups) > 20 {
		deepCopy.ProcGroups = deepCopy.ProcGroups[:20]
	}
	histCopy := make([]historyPoint, len(d.history))
	copy(histCopy, d.history)
	culpritCopy := make([]bloatCulpritDTO, len(d.culprits))
	copy(culpritCopy, d.culprits)

	var baseCmp baselineComparisonDTO
	if len(lData.DailyBaselines) > 0 {
		win := lData.DailyBaselines
		first := win[0]
		latest := win[len(win)-1]
		firstVal := first.MinInUseMB
		latestVal := latest.MinInUseMB
		if first.NetMinInUseMB > 0 && latest.NetMinInUseMB > 0 {
			firstVal = first.NetMinInUseMB
			latestVal = latest.NetMinInUseMB
		}
		drift := latestVal - firstVal
		baseCmp = baselineComparisonDTO{
			DaysTracked:      len(win),
			FirstDate:        first.Date,
			FirstMinInUseMB:  finiteFloat(firstVal),
			LatestDate:       latest.Date,
			LatestMinInUseMB: finiteFloat(latestVal),
			DriftMB:          finiteFloat(drift),
			Stable:           drift <= 512,
		}
	}

	fc := engine.ComputeLeakForecast(d.latest.Snap, deepCopy.Leak)
	fc.ProcObjRatePerHour = finiteFloat(fc.ProcObjRatePerHour)
	fc.LeakMBPerHour = finiteFloat(fc.LeakMBPerHour)
	fc.BytesPerZombieKB = finiteFloat(fc.BytesPerZombieKB)
	fc.AvailMB = finiteFloat(fc.AvailMB)
	fc.SampleHours = finiteFloat(fc.SampleHours)
	fc.ETAHours = finiteFloat(fc.ETAHours)

	return dashboardState{
		Version:          version,
		Mode:             d.cfg.Mode,
		IsAdmin:          winmem.IsAdmin(),
		UpdatedAt:        d.latest.At,
		SelfWSBytes:      d.selfWS,
		SelfHandles:      d.selfHandle,
		Config:           d.cfg,
		Assessment:       toAssessmentDTO(d.latest),
		Breakdown:        d.breakdown,
		Deep:             deepCopy,
		LeakForecast:     fc,
		ManagedProcesses: d.managed,
		RecentJournal:    d.recentJ,
		Ledger: ledgerDTO{
			Data:          lData,
			RestraintRate: finiteFloat(lData.RestraintRate()),
			AvgReclaimMB:  finiteFloat(lData.AvgReclaimMB()),
		},
		BloatCulprits:       culpritCopy,
		BaselineComparison:  baseCmp,
		History:             histCopy,
		RunningProcessNames: uniqueRunningProcessNames(d.lastProcs, 200),
		StartupEnabled:      startupOn,
		StartupMode:         startupMode,
		PendingPick:         d.pendingPick,
		PendingPickID:       d.pendingPickID,
	}
}

func uniqueRunningProcessNames(procs []proc.Info, limit int) []string {
	if len(procs) == 0 {
		return nil
	}
	seen := make(map[string]string, len(procs))
	for _, p := range procs {
		if p.SessionID == 0 || p.PID <= 4 {
			continue
		}
		nm := strings.TrimSpace(p.Name)
		if nm == "" {
			continue
		}
		low := strings.ToLower(nm)
		if _, ok := seen[low]; !ok {
			seen[low] = nm
		}
	}
	out := make([]string, 0, len(seen))
	for _, nm := range seen {
		out = append(out, nm)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func finiteFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func toAssessmentDTO(a engine.Assessment) assessmentDTO {
	inUsePct := 0.0
	if a.Snap.TotalPhys > 0 {
		inUsePct = 100 - a.AvailPct
	}
	commitPct := a.CommitPct
	if commitPct == 0 && a.Snap.TotalCommit > 0 {
		commitPct = float64(a.Snap.Commit) / float64(a.Snap.TotalCommit) * 100
	}
	return assessmentDTO{
		At:              a.At,
		TotalPhysBytes:  a.Snap.TotalPhys,
		InUseBytes:      a.Snap.InUse(),
		AvailPhysBytes:  a.Snap.AvailPhys,
		InUsePct:        finiteFloat(inUsePct),
		AvailPct:        finiteFloat(a.AvailPct),
		CommitBytes:     a.Snap.Commit,
		TotalCommit:     a.Snap.TotalCommit,
		CommitPct:       finiteFloat(commitPct),
		CommitWarning:   a.CommitWarning || commitPct >= 85,
		CommitCritical:  a.CommitCritical || commitPct >= 92,
		KernelTotal:     a.Snap.KernelTotal,
		KernelPaged:     a.Snap.KernelPaged,
		KernelNonpaged:  a.Snap.KernelNonpaged,
		StandbyBytes:    a.Snap.Pages.Standby,
		ModifiedBytes:   a.Snap.Pages.Modified,
		FreeBytes:       a.Snap.Pages.Free,
		HasPages:        a.Snap.HasPages,
		WSBytes:         a.WS,
		PrivateWSBytes:  a.PrivateWS,
		PrivateBytes:    a.Private,
		ProcessCount:    a.ProcessCount,
		ProcessComplete: a.ProcessComplete,
		ResidualBytes:   a.Residual,
		InUseSlope:      finiteFloat(a.InUseSlope),
		CommitSlope:     finiteFloat(a.CommitSlope),
		StandbySlope:    finiteFloat(a.StandbySlope),
		Kind:            a.Kind,
		Severity:        a.Severity,
		FullscreenState: a.FullscreenState,
		FullscreenQuiet: a.FullscreenQuiet,
		FullscreenLabel: a.FullscreenLabel,
		FamilyProtected: a.FamilyProtected,
		SoftManaged:     a.SoftManaged,
		SmartTier:             a.SmartTier,
		SmartLabel:            a.SmartLabel,
		SpawnRatePerMin:       finiteFloat(a.SpawnRatePerMin),
		TopSpawners:           a.TopSpawners,
		BurstSpawners:         a.BurstSpawners,
		Orphans:               a.Orphans,
		AdaptiveCooldownProcs: a.AdaptiveCooldownProcs,
		KernelLeakBackoff:     a.KernelLeakBackoff,
		AFKFrozenCount:        a.AFKFrozenCount,
		AFKFrozenNames:        a.AFKFrozenNames,
		SoftCappedCount:       a.SoftCappedCount,
		GitDirectOptimized:    a.GitDirectOptimized,
		ETWActive:             a.ETWActive,
	}
}

func (d *dashboardServer) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Memora-Token")
		if tok == "" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			tok = r.URL.Query().Get("token")
		}
		if tok != d.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (d *dashboardServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("token") != d.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	d.mu.Lock()
	d.lastClientAt = time.Now()
	lang := d.cfg.Language
	d.mu.Unlock()
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "en") {
		lang = "en-US"
	} else {
		lang = "zh-CN"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	html := strings.Replace(dashboardHTML, "__MEMORA_TOKEN__", d.token, 1)
	html = strings.Replace(html, "__MEMORA_LANG__", lang, 1)
	_, _ = w.Write([]byte(html))
}

func (d *dashboardServer) handleUIStyles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(embeddedUIStylesCSS)
}

func (d *dashboardServer) handleUII18N(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(embeddedUII18NJS)
}

func (d *dashboardServer) handleUIApp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(embeddedUIAppJS)
}

func (d *dashboardServer) handleFavicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(embeddedAppICO)
}

func (d *dashboardServer) handleLogoPNG(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(embeddedLogoPNG)
}

func (d *dashboardServer) handleManifest(w http.ResponseWriter, r *http.Request) {
	manifest := map[string]any{
		"name":             "MEMORA · 智能性能调度与内存真相中心",
		"short_name":       "MEMORA",
		"display":          "standalone",
		"background_color": "#0f172a",
		"theme_color":      "#0f172a",
		"icons": []map[string]any{
			{"src": "/logo.png", "sizes": "256x256", "type": "image/png"},
			{"src": "/favicon.ico", "sizes": "any", "type": "image/x-icon"},
		},
	}
	writeJSON(w, http.StatusOK, manifest)
}

func (d *dashboardServer) handleState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	d.mu.Lock()
	d.lastClientAt = time.Now()
	needSyncBootstrap := !d.hasDeep
	needAsyncRefresh := d.hasDeep && time.Since(d.lastDeepAt) >= 15*time.Second && !d.deepRefreshing
	if needAsyncRefresh {
		d.deepRefreshing = true
	}
	d.mu.Unlock()
	if needSyncBootstrap {
		_, _, _ = d.refreshSnapshotNow(false)
	} else if needAsyncRefresh {
		go func() {
			defer func() {
				d.mu.Lock()
				d.deepRefreshing = false
				d.mu.Unlock()
			}()
			_, _, _ = d.refreshSnapshotNow(false)
		}()
	}
	writeJSON(w, http.StatusOK, d.snapshotState())
}

func (d *dashboardServer) handleDeep(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snap, err := winmem.Collect()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	procs, complete, _ := proc.ListAll()
	var privWS, ws, priv uint64
	for _, p := range procs {
		privWS += p.PrivateWS
		ws += p.WorkingSet
		priv += p.Private
	}
	selfWS, selfHandles := selfStats(procs)
	deep := engine.InspectDeep(snap, procs, true)
	bd := d.computeBreakdown(snap, privWS, procs, deep)

	d.mu.Lock()
	d.lastProcs = procs
	d.selfWS = selfWS
	d.selfHandle = selfHandles
	d.deep = deep
	d.hasDeep = true
	d.lastDeepAt = time.Now()
	d.breakdown = bd
	d.latest.Snap = snap
	d.latest.AvailPct = snap.AvailablePercent()
	d.latest.WS = ws
	d.latest.PrivateWS = privWS
	d.latest.Private = priv
	d.latest.ProcessCount = len(procs)
	d.latest.ProcessComplete = complete
	d.mu.Unlock()

	writeJSON(w, http.StatusOK, d.snapshotState())
}

func (d *dashboardServer) handleToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req toggleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if req.Key == "startup" {
		st, err := setStartupEnabled(req.Enabled)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		d.mu.Lock()
		d.startupEnabled = st.Enabled
		d.startupMode = st.Mode
		d.lastStartupCheck = time.Now()
		d.mu.Unlock()
		writeJSON(w, http.StatusOK, d.snapshotState())
		return
	}

	var valid = true
	var nextMode string
	var saveErr error
	err := d.runOnEngine(func(eng *engine.Engine) {
		saveErr = eng.UpdateConfig(func(c *config.Config) {
			switch req.Key {
			case "mode":
				if req.Enabled {
					c.Mode = "guard"
				} else {
					c.Mode = "observe"
				}
				nextMode = c.Mode
			case "smart_memory_schedule":
				c.Actions.SmartMemorySchedule = req.Enabled
			case "soft_memory_priority":
				c.Actions.SoftMemoryPriority = req.Enabled
			case "eco_qos_background":
				c.Actions.EcoQoSBackground = req.Enabled
			case "suppress_spawn_storm":
				c.Actions.SuppressSpawnStorm = req.Enabled
			case "auto_learn_storm_list":
				c.Actions.AutoLearnStormList = req.Enabled
			case "purge_standby":
				c.Actions.PurgeStandby = req.Enabled
			case "quiet_on_fullscreen":
				c.Thresholds.QuietOnFullscreen = req.Enabled
			case "edge_horizon":
				c.Actions.EdgeHorizon = req.Enabled
			case "language":
				val := strings.TrimSpace(req.Value)
				if val == "" {
					if req.Enabled {
						val = "zh-CN"
					} else {
						val = "en-US"
					}
				}
				if strings.HasPrefix(strings.ToLower(val), "en") {
					c.Language = "en-US"
				} else {
					c.Language = "zh-CN"
				}
			default:
				valid = false
			}
		})
		if valid && saveErr == nil {
			if req.Key == "mode" && req.Enabled {
				if a, stepErr := eng.Step(engine.Options{Act: true}); stepErr == nil {
					a.SoftManaged = len(eng.ManagedProcesses())
					d.UpdateFromEngine(eng, a, false, false)
					return
				}
			}
			d.mu.RLock()
			a := d.latest
			hasL := d.hasLatest
			d.mu.RUnlock()
			if hasL {
				a.SoftManaged = len(eng.ManagedProcesses())
				d.UpdateFromEngine(eng, a, false, false)
			} else {
				cfgSnap := eng.ConfigSnapshot()
				d.mu.Lock()
				d.cfg = cfgSnap
				cb := d.onConfigChange
				d.mu.Unlock()
				if cb != nil {
					cb(cfgSnap)
				}
				updateEdgeHorizonState(cfgSnap, engine.Assessment{}, engine.MemoryBreakdown{}, false)
			}
		}
	})
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	if !valid {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown toggle key"})
		return
	}
	if saveErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": saveErr.Error()})
		return
	}
	if req.Key == "mode" && d.onModeChange != nil {
		d.onModeChange(nextMode)
	}
	writeJSON(w, http.StatusOK, d.snapshotState())
}

func (d *dashboardServer) handleOptimize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Extreme bool   `json:"extreme"`
		Mode    string `json:"mode"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	extreme := req.Extreme || strings.EqualFold(strings.TrimSpace(req.Mode), "extreme") || strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "extreme")

	d.optMu.Lock()
	if d.optInFlight || (!d.lastOptAt.IsZero() && time.Since(d.lastOptAt) < 3*time.Second && d.lastOptExtreme == extreme) {
		cached := d.lastOptRes
		d.optMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"deduped": true,
			"result":  cached,
			"state":   d.snapshotState(),
		})
		return
	}
	d.optInFlight = true
	d.optMu.Unlock()
	defer func() {
		d.optMu.Lock()
		d.optInFlight = false
		d.optMu.Unlock()
	}()

	var res engine.OptimizeResult
	var opErr error
	err := d.runOnEngine(func(eng *engine.Engine) {
		res, opErr = eng.OptimizeWithMode(extreme)
		if opErr != nil {
			return
		}
		if a, stepErr := eng.Step(engine.Options{Act: false}); stepErr == nil {
			d.UpdateFromEngine(eng, a, true, false)
		}
	})
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	if opErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": opErr.Error()})
		return
	}
	if extreme && winmem.ReadSystemExtras(4096).VidBytes >= 64<<20 {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		cmd := exec.CommandContext(ctx, "wsl.exe", "--user", "root", "sh", "-c", "sync; echo 3 > /proc/sys/vm/drop_caches")
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: 0x08000000,
		}
		if runErr := cmd.Run(); runErr == nil {
			res.CacheTrimmed = true
			_, _, _ = d.refreshSnapshotNow(false)
		}
		cancel()
	}
	d.optMu.Lock()
	d.lastOptAt = time.Now()
	d.lastOptExtreme = extreme
	d.lastOptRes = res
	d.optMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"result": res,
		"state":  d.snapshotState(),
	})
}

func (d *dashboardServer) handleBurstSpawners(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	d.mu.RLock()
	leakSuspected := d.deep.Leak.Suspected
	d.mu.RUnlock()
	leakKB := 0.0
	if leakSuspected {
		leakKB = 150.0
	}

	var captured []proc.BurstSpawnerStat
	if d.runOnEngine != nil {
		// Capture off the engine loop so we don't block 10s ticks, then publish onto latest state.
		captured = proc.CaptureBurstSpawners(ctx, 2500*time.Millisecond, 30*time.Millisecond, leakKB)
		d.mu.Lock()
		d.latest.BurstSpawners = append([]proc.BurstSpawnerStat(nil), captured...)
		d.mu.Unlock()
	} else {
		captured = proc.CaptureBurstSpawners(ctx, 2500*time.Millisecond, 30*time.Millisecond, leakKB)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"burst_spawners": captured,
		"state":          d.snapshotState(),
	})
}

func (d *dashboardServer) handleResetLeaker(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Service string `json:"service"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	svc, ok := allowedLeakerService(req.Service)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported service target"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	out, cmdErr := resetLeakerService(ctx, svc, !winmem.IsAdmin())
	_, _, _ = d.refreshSnapshotNow(false)

	res := map[string]any{
		"ok":      cmdErr == nil,
		"service": svc,
		"output":  strings.TrimSpace(out),
		"state":   d.snapshotState(),
	}
	if cmdErr != nil {
		res["error"] = cmdErr.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

func allowedLeakerService(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "esurfingsvr", "esurfingsvr.exe":
		return "ESurfingSvr", true
	case "lenovosmartservice", "lenovosmartservice.exe":
		return "LenovoSmartService", true
	case "lenovoutilityservice", "lenovoutilityservice.exe":
		return "LenovoUtilityService", true
	default:
		return "", false
	}
}

func resetLeakerService(ctx context.Context, svc string, elevateIfNeeded bool) (string, error) {
	restart := strings.EqualFold(svc, "ESurfingSvr")
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Continue'
$svc = '%s'
$restart = $%t
$q = & sc.exe query $svc 2>$null
if ($LASTEXITCODE -ne 0) {
  Write-Output "服务 $svc 不存在或未安装"
  exit 0
}
& sc.exe stop $svc *> $null
$stopped = $false
for ($i = 0; $i -lt 25; $i++) {
  Start-Sleep -Milliseconds 200
  $st = (& sc.exe query $svc 2>$null) -join ' '
  if ($st -match 'STOPPED') { $stopped = $true; break }
}
if (-not $stopped) {
  Get-Process -Name $svc -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
  Start-Sleep -Milliseconds 400
}
if ($restart) {
  & sc.exe start $svc *> $null
  Write-Output "已安全重启高句柄泄漏服务 $svc，句柄计数已归零"
} else {
  & sc.exe config $svc start= demand *> $null
  Write-Output "已停止服务 $svc 并保持按需启动(demand)"
}
`, svc, restart)
	out, err := runHiddenPowerShell(ctx, script, elevateIfNeeded)
	return string(out), err
}

func (d *dashboardServer) handleRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	err := d.runOnEngine(func(eng *engine.Engine) {
		eng.RestoreAll()
		d.mu.RLock()
		a := d.latest
		d.mu.RUnlock()
		a.SoftManaged = 0
		d.UpdateFromEngine(eng, a, false, false)
	})
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"state": d.snapshotState(),
	})
}

func (d *dashboardServer) handleSuppressStorms(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var newly, total int
	err := d.runOnEngine(func(eng *engine.Engine) {
		_ = eng.UpdateConfig(func(c *config.Config) {
			c.Actions.SuppressSpawnStorm = true
			c.Actions.EcoQoSBackground = true
		})
		newly, total = eng.SuppressActiveSpawnersNow()
		d.mu.RLock()
		a := d.latest
		d.mu.RUnlock()
		a.SoftManaged = len(eng.ManagedProcesses())
		d.UpdateFromEngine(eng, a, false, false)
	})
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"throttled_count": newly,
		"total_throttled": total,
		"state":           d.snapshotState(),
	})
}

func (d *dashboardServer) computeBreakdown(snap winmem.Snapshot, privWS uint64, procs []proc.Info, deep engine.DeepDiagnosis) engine.MemoryBreakdown {
	bd := engine.ComputeBreakdown(snap, privWS, deep)
	if d.runOnEngine != nil {
		_ = d.runOnEngine(func(eng *engine.Engine) {
			bd = eng.ComputeAdaptiveBreakdown(snap, privWS, procs, deep)
		})
	}
	return bd
}

func (d *dashboardServer) refreshSnapshotNow(matchDrivers bool) (winmem.Snapshot, winmem.SystemExtras, bool) {
	snap, err := winmem.Collect()
	if err != nil {
		return snap, winmem.SystemExtras{}, false
	}
	procs, complete, _ := proc.ListAll()
	var privWS, ws, priv uint64
	for _, p := range procs {
		privWS += p.PrivateWS
		ws += p.WorkingSet
		priv += p.Private
	}
	selfWS, selfHandles := selfStats(procs)
	deep := engine.InspectDeep(snap, procs, matchDrivers)
	bd := d.computeBreakdown(snap, privWS, procs, deep)

	d.mu.Lock()
	d.lastProcs = procs
	d.selfWS = selfWS
	d.selfHandle = selfHandles
	d.deep = deep
	d.hasDeep = true
	d.lastDeepAt = time.Now()
	d.breakdown = bd
	d.latest.Snap = snap
	d.latest.AvailPct = snap.AvailablePercent()
	d.latest.WS = ws
	d.latest.PrivateWS = privWS
	d.latest.Private = priv
	d.latest.ProcessCount = len(procs)
	d.latest.ProcessComplete = complete
	d.appendHistoryLocked(d.latest, bd)
	d.mu.Unlock()

	return snap, winmem.ReadSystemExtras(snap.PageSize), true
}

func (d *dashboardServer) handleWSLShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	beforeSnap, _ := winmem.Collect()
	beforeExtras := winmem.ReadSystemExtras(beforeSnap.PageSize)

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", "--shutdown")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	out, cmdErr := cmd.CombinedOutput()
	if cmdErr == nil {
		time.Sleep(1200 * time.Millisecond)
	}

	afterSnap, afterExtras, ok := d.refreshSnapshotNow(false)
	// Fallback via elevated UAC when non-admin execution cannot terminate Hyper-V/WSL2 Vid.
	if !winmem.IsAdmin() && (cmdErr != nil || (ok && afterExtras.VidBytes > 512<<20)) {
		elevCmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command",
			"$p = Start-Process -FilePath 'wsl.exe' -ArgumentList '--shutdown' -Verb RunAs -WindowStyle Hidden -Wait -PassThru; exit $p.ExitCode")
		elevCmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: 0x08000000,
		}
		elevOut, elevErr := elevCmd.CombinedOutput()
		if len(elevOut) > 0 {
			out = elevOut
		}
		cmdErr = elevErr
		if cmdErr == nil {
			time.Sleep(1200 * time.Millisecond)
			afterSnap, afterExtras, _ = d.refreshSnapshotNow(false)
		}
	}

	wslConfigUpdated := ensureWSLAutoReclaimGradual()

	availGainMB := 0.0
	if afterSnap.AvailPhys > beforeSnap.AvailPhys {
		availGainMB = float64(afterSnap.AvailPhys-beforeSnap.AvailPhys) / (1 << 20)
	}
	vidReleasedMB := 0.0
	if beforeExtras.VidBytes > afterExtras.VidBytes {
		vidReleasedMB = float64(beforeExtras.VidBytes-afterExtras.VidBytes) / (1 << 20)
	}

	res := map[string]any{
		"ok":                cmdErr == nil,
		"output":            strings.TrimSpace(string(out)),
		"wslconfig_updated": wslConfigUpdated,
		"before_avail_mb":   float64(beforeSnap.AvailPhys) / (1 << 20),
		"after_avail_mb":    float64(afterSnap.AvailPhys) / (1 << 20),
		"avail_gain_mb":     availGainMB,
		"vid_released_mb":   vidReleasedMB,
		"state":             d.snapshotState(),
	}
	if cmdErr != nil {
		res["error"] = cmdErr.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *dashboardServer) handleWSLReclaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	beforeSnap, _ := winmem.Collect()
	beforeExtras := winmem.ReadSystemExtras(beforeSnap.PageSize)

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wsl.exe", "--user", "root", "sh", "-c", "sync; echo 3 > /proc/sys/vm/drop_caches")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	out, cmdErr := cmd.CombinedOutput()
	if cmdErr == nil {
		time.Sleep(800 * time.Millisecond)
	}
	afterSnap, afterExtras, _ := d.refreshSnapshotNow(false)
	vidReleasedMB := 0.0
	if beforeExtras.VidBytes > afterExtras.VidBytes {
		vidReleasedMB = float64(beforeExtras.VidBytes-afterExtras.VidBytes) / (1 << 20)
	}
	availGainMB := 0.0
	if afterSnap.AvailPhys > beforeSnap.AvailPhys {
		availGainMB = float64(afterSnap.AvailPhys-beforeSnap.AvailPhys) / (1 << 20)
	}
	res := map[string]any{
		"ok":              cmdErr == nil,
		"output":          strings.TrimSpace(string(out)),
		"vid_released_mb": vidReleasedMB,
		"avail_gain_mb":   availGainMB,
		"state":           d.snapshotState(),
	}
	if cmdErr != nil {
		res["error"] = cmdErr.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

func mitigateConflictDrivers(ctx context.Context, elevateIfNeeded bool) (string, error) {
	// Stop user-mode Lenovo host services and processes FIRST so FltMgr ports and
	// self-protection watchdogs release before unloading kernel minifilters (lnvscenter, lrtp, netrtp).
	const script = `
$ErrorActionPreference = 'Continue'
$actions = New-Object System.Collections.Generic.List[string]
$notes = New-Object System.Collections.Generic.List[string]

foreach ($svc in @('LenovoPcManagerService', 'LnvSvcFdn', 'LenovoSmartService', 'LenovoUtilityService')) {
  $q = & sc.exe query $svc 2>$null
  if ($LASTEXITCODE -eq 0) {
    $qText = $q -join ' '
    if ($qText -match 'RUNNING|START_PENDING|PAUSED') {
      & sc.exe stop $svc *> $null
      $stopped = $false
      for ($i = 0; $i -lt 15; $i++) {
        Start-Sleep -Milliseconds 200
        $st = (& sc.exe query $svc 2>$null) -join ' '
        if ($st -match 'STOPPED') { $stopped = $true; break }
      }
      if ($stopped) {
        $actions.Add("已停止宿主服务 $svc")
      } else {
        $notes.Add("$svc 停止超时")
      }
    }
    if ($svc -in @('LenovoPcManagerService', 'LnvSvcFdn')) {
      & sc.exe config $svc start= disabled *> $null
      if ($LASTEXITCODE -eq 0) {
        $actions.Add("$svc 已彻底禁用自启(disabled)")
      }
    } else {
      & sc.exe config $svc start= demand *> $null
      if ($LASTEXITCODE -eq 0) {
        $actions.Add("$svc 已改为按需(demand)")
      }
    }
  }
}

foreach ($pname in @('LenovoPcManagerService', 'LenovoPcManager', 'LnvSvcFdn', 'LenovoSmartService', 'LenovoUtilityService')) {
  $ps = Get-Process -Name $pname -ErrorAction SilentlyContinue
  if ($null -ne $ps) {
    $ps | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 250
    $left = Get-Process -Name $pname -ErrorAction SilentlyContinue
    if ($null -eq $left) {
      $actions.Add("已结束宿主进程 $pname")
    } else {
      $notes.Add("进程 $pname 受保护未能强制结束")
    }
  }
}

foreach ($svc in @('lnvscenter', 'lrtp', 'netrtp')) {
  $q = & sc.exe query $svc 2>$null
  if ($LASTEXITCODE -eq 0) {
    $qText = $q -join ' '
    if ($qText -match 'RUNNING') {
      $fltOut = (& fltmc.exe unload $svc 2>&1) -join ' '
      $unloaded = ($LASTEXITCODE -eq 0)
      if (-not $unloaded) {
        $scOut = (& sc.exe stop $svc 2>&1) -join ' '
        Start-Sleep -Milliseconds 300
        $recheck = (& sc.exe query $svc 2>$null) -join ' '
        if ($recheck -match 'STOPPED') {
          $unloaded = $true
        } else {
          $notes.Add("$svc 运行时卸载被内核保护拦截($($fltOut.Trim()))，已尝试禁用自启")
        }
      }
      if ($unloaded) {
        $actions.Add("已卸载冲突过滤驱动 $svc")
      }
    }
    & sc.exe config $svc start= disabled *> $null
    $regPath = "HKLM\SYSTEM\CurrentControlSet\Services\$svc"
    & reg.exe add $regPath /v Start /t REG_DWORD /d 4 /f *> $null
    $curStart = (Get-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Services\$svc" -ErrorAction SilentlyContinue).Start
    if ($curStart -eq 4) {
      $actions.Add("$svc 已彻底禁用自启(Start=4)")
    } elseif ($null -ne $curStart) {
      $notes.Add("$svc 注册表仍为 Start=$curStart（请先在联想电脑管家关闭「自我保护」或卸载后再重试）")
    }
  }
}

$esProcs = Get-Process -Name 'ESurfingSvr' -ErrorAction SilentlyContinue
$maxHandles = 0
if ($null -ne $esProcs) {
  $maxHandles = ($esProcs | Measure-Object -Property Handles -Maximum).Maximum
}
if ($maxHandles -gt 5000) {
  & sc.exe query 'ESurfingSvr' *> $null
  if ($LASTEXITCODE -eq 0) {
    & sc.exe stop 'ESurfingSvr' *> $null
    for ($i = 0; $i -lt 20; $i++) {
      Start-Sleep -Milliseconds 200
      $st = (& sc.exe query 'ESurfingSvr' 2>$null) -join ' '
      if ($st -match 'STOPPED') { break }
    }
    & sc.exe start 'ESurfingSvr' *> $null
    $actions.Add("已重启高句柄宿主 ESurfingSvr (原 ${maxHandles} 句柄)")
  }
}

if ($null -eq (Get-Process -Name 'vmware','vmware-vmx' -ErrorAction SilentlyContinue)) {
  foreach ($vmsvc in @('VMnetDHCP', 'VMware NAT Service', 'VMUSBArbService', 'VMAuthdService')) {
    Stop-Service -Name $vmsvc -Force -ErrorAction SilentlyContinue
  }
}
Stop-Service -Name 'AMD Crash Defender Service' -Force -ErrorAction SilentlyContinue

$idleDrvRules = @(
  @{ Drv = 'nfwfp'; Apps = @('leigod', 'nn', 'golink') },
  @{ Drv = 'netfilter2'; Apps = @('leigod', 'nn', 'golink') },
  @{ Drv = 'XLWFP'; Apps = @('Thunder', 'DownloadSDKServer') },
  @{ Drv = 'VBoxUSBMon'; Apps = @('VirtualBox', 'VirtualBoxVM', 'VBoxSVC') },
  @{ Drv = 'VBoxNetLwf'; Apps = @('VirtualBox', 'VirtualBoxVM', 'VBoxSVC') },
  @{ Drv = 'VBoxSup'; Apps = @('VirtualBox', 'VirtualBoxVM', 'VBoxSVC') },
  @{ Drv = 'MuMuVMMNetLwf'; Apps = @('MuMuPlayer', 'MuMuVMMHeadless', 'NemuPlayer') },
  @{ Drv = 'MuMuVMMDrv'; Apps = @('MuMuPlayer', 'MuMuVMMHeadless', 'NemuPlayer') },
  @{ Drv = 'NeSigVerify'; Apps = @('MuMuPlayer', 'MuMuVMMHeadless', 'NemuPlayer') },
  @{ Drv = 'ISODrive'; Apps = @('UltraISO') },
  @{ Drv = 'AMDRyzenMasterDriverV19'; Apps = @('AMD Ryzen Master') },
  @{ Drv = 'amdfendr'; Apps = @('AMDBugReportTool') },
  @{ Drv = 'npcap'; Apps = @('Wireshark', 'nmap', 'dumpcap') },
  @{ Drv = 'hcmon'; Apps = @('vmware', 'vmware-vmx') },
  @{ Drv = 'VMnetBridge'; Apps = @('vmware', 'vmware-vmx') },
  @{ Drv = 'VMnetuserif'; Apps = @('vmware', 'vmware-vmx') },
  @{ Drv = 'vmx86'; Apps = @('vmware', 'vmware-vmx') }
)
$unloadedIdleDrvs = New-Object System.Collections.Generic.List[string]
foreach ($rule in $idleDrvRules) {
  $drv = $rule.Drv
  $q = (& sc.exe query $drv 2>$null) -join ' '
  if ($LASTEXITCODE -eq 0 -and $q -match 'RUNNING') {
    $appAlive = $false
    foreach ($app in $rule.Apps) {
      if ($null -ne (Get-Process -Name $app -ErrorAction SilentlyContinue)) {
        $appAlive = $true
        break
      }
    }
    if (-not $appAlive) {
      & sc.exe stop $drv *> $null
      & sc.exe config $drv start= demand *> $null
      Start-Sleep -Milliseconds 120
      $afterQ = (& sc.exe query $drv 2>$null) -join ' '
      if ($afterQ -match 'STOPPED') {
        $unloadedIdleDrvs.Add($drv)
      }
    }
  }
}
if ($unloadedIdleDrvs.Count -gt 0) {
  $actions.Add("已免重启热卸载 $($unloadedIdleDrvs.Count) 个闲置第三方内核钩子驱动 (" + ($unloadedIdleDrvs -join ', ') + ") 并设为按需加载")
}

# Safely place Git\mingw64\bin ahead of Git\bin/Git\cmd in both Machine and User PATH,
# deduplicate repeated PATH entries, and remove broken drive-less Git fragments (e.g. "Files\Git\cmd").
$mingwBin = Join-Path $env:ProgramFiles 'Git\mingw64\bin'
$gitBin = Join-Path $env:ProgramFiles 'Git\bin'
$gitCmd = Join-Path $env:ProgramFiles 'Git\cmd'
if ((Test-Path (Join-Path $mingwBin 'git.exe')) -and (Test-Path (Join-Path $gitBin 'git.exe'))) {
  $optScopes = New-Object System.Collections.Generic.List[string]
  foreach ($scope in @('Machine', 'User')) {
    $rawPath = [Environment]::GetEnvironmentVariable('Path', $scope)
    if ($rawPath) {
      $origParts = @($rawPath -split ';' | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
      $dedup = New-Object System.Collections.Generic.List[string]
      $seen = New-Object 'System.Collections.Generic.HashSet[string]' ([System.StringComparer]::OrdinalIgnoreCase)
      $changed = $false
      foreach ($p in $origParts) {
        if ($p -imatch '^Files\\Git\\') {
          $changed = $true
          continue
        }
        $norm = $p.TrimEnd('\')
        if ($seen.Add($norm)) {
          $dedup.Add($p)
        } else {
          $changed = $true
        }
      }
      $mingwIdx = -1; $shimIdx = -1
      for ($i = 0; $i -lt $dedup.Count; $i++) {
        $c = $dedup[$i].TrimEnd('\')
        if ($c -ieq $mingwBin -and $mingwIdx -lt 0) { $mingwIdx = $i }
        if (($c -ieq $gitBin -or $c -ieq $gitCmd) -and $shimIdx -lt 0) { $shimIdx = $i }
      }
      if ($shimIdx -ge 0 -and ($mingwIdx -lt 0 -or $mingwIdx -gt $shimIdx)) {
        $newParts = New-Object System.Collections.Generic.List[string]
        for ($i = 0; $i -lt $dedup.Count; $i++) {
          if ($i -eq $shimIdx) { $newParts.Add($mingwBin) }
          if ($mingwIdx -ge 0 -and $i -eq $mingwIdx) { continue }
          $newParts.Add($dedup[$i])
        }
        $dedup = $newParts
        $changed = $true
      }
      if ($changed) {
        try {
          [Environment]::SetEnvironmentVariable('Path', ($dedup -join ';'), $scope)
          $optScopes.Add($scope)
        } catch {}
      }
    }
  }
  if ($optScopes.Count -gt 0) {
    $actions.Add("已整理并优化 " + ($optScopes -join '+') + " PATH（去重并直连 Git\mingw64\bin，减半子进程派生）")
  }
}

if ($actions.Count -eq 0 -and $notes.Count -eq 0) {
  Write-Output "已完成闲置内核驱动与宿主服务热清理校验"
} else {
  $parts = @()
  if ($actions.Count -gt 0) { $parts += ($actions -join '；') }
  if ($notes.Count -gt 0) { $parts += ("提示：" + ($notes -join '；')) }
  Write-Output ($parts -join ' | ')
}
`
	out, cmdErr := runHiddenPowerShell(ctx, script, elevateIfNeeded)
	engine.ResetDriverScanCache()
	clean := stripPowerShellCLIXML(string(out))
	return clean, cmdErr
}

func stripPowerShellCLIXML(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\xef\xbb\xbf"))
	s = strings.ReplaceAll(s, "#< CLIXML\r\n", "")
	s = strings.ReplaceAll(s, "#< CLIXML\n", "")
	s = strings.ReplaceAll(s, "#< CLIXML", "")
	for {
		start := strings.Index(s, "<Objs ")
		if start < 0 {
			start = strings.Index(s, "<Objs>")
		}
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], "</Objs>")
		if end < 0 {
			s = s[:start]
			break
		}
		s = s[:start] + s[start+end+len("</Objs>"):]
	}
	return strings.TrimSpace(s)
}

func (d *dashboardServer) handleFixKernelLeak(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()

	var beforeMetrics *engine.ProbeMetrics
	_ = d.runOnEngine(func(eng *engine.Engine) {
		_ = eng.UpdateConfig(func(c *config.Config) {
			c.Actions.MitigateConflictDrivers = true
		})
	})
	if snap, err := winmem.Collect(); err == nil {
		if procs, pErr := proc.List(); pErr == nil {
			m := engine.CaptureProbeMetrics(engine.Sample{At: time.Now(), Snap: snap, Procs: procs}, true)
			beforeMetrics = &m
		}
	}

	msg, cmdErr := mitigateConflictDrivers(ctx, !winmem.IsAdmin())

	// Immediately execute a foreground-safe deep sweep (extreme=false preserves active
	// foreground windows) and throttle active background spawners.
	var optRes engine.OptimizeResult
	var newlyThrottled int
	_ = d.runOnEngine(func(eng *engine.Engine) {
		newlyThrottled, _ = eng.SuppressActiveSpawnersNow()
		optRes, _ = eng.OptimizeWithMode(false)
	})

	afterSnap, _, _ := d.refreshSnapshotNow(true)
	state := d.snapshotState()

	availDeltaMB := optRes.AvailGainMB
	if beforeMetrics != nil && afterSnap.AvailPhys > beforeMetrics.AvailBytes {
		delta := float64(afterSnap.AvailPhys-beforeMetrics.AvailBytes) / (1 << 20)
		if delta > availDeltaMB {
			availDeltaMB = delta
		}
	}

	if snapProcs, pErr := proc.List(); pErr == nil {
		afterM := engine.CaptureProbeMetrics(engine.Sample{At: time.Now(), Snap: afterSnap, Procs: snapProcs}, true)
		engine.RecordProbeEvent(engine.ProbeRecord{
			At:           time.Now(),
			Kind:         "conflict_mitigation",
			Note:         msg,
			Before:       beforeMetrics,
			After:        &afterM,
			AvailDeltaMB: availDeltaMB,
			Extra: map[string]any{
				"ok":                 cmdErr == nil,
				"conflict_mitigated": state.Deep.ConflictMitigated,
				"opt_avail_gain_mb":  optRes.AvailGainMB,
				"opt_ws_shrunk_mb":   optRes.WSShrunkMB,
				"newly_throttled":    newlyThrottled,
			},
		})
	}

	if cmdErr != nil {
		if msg == "" {
			msg = "冲突服务修复未能完成（若弹出 UAC 请选择允许）: " + cmdErr.Error()
		}
	} else if msg == "" {
		msg = fmt.Sprintf("已完成免重启驱动热清理与后台服务收紧（压制/脉冲门控 %d 个高频派生源，可用物理内存净增 %.0f MB，前台零干扰）", newlyThrottled+state.Assessment.AFKFrozenCount, availDeltaMB)
	} else {
		msg = fmt.Sprintf("%s；并已同步启用后台派生脉冲门控（拦截 %d 个高频源）与非前沿工作集收紧（净增可用 %.0f MB，前台零干扰）", msg, newlyThrottled+state.Assessment.AFKFrozenCount, availDeltaMB)
	}

	res := map[string]any{
		"ok":                 cmdErr == nil,
		"conflict_mitigated": state.Deep.ConflictMitigated,
		"message":            msg,
		"output":             msg,
		"state":              state,
	}
	if cmdErr != nil {
		res["error"] = cmdErr.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

func runHiddenPowerShell(ctx context.Context, script string, elevate bool) ([]byte, error) {
	utf8Header := "$ProgressPreference = 'SilentlyContinue'; [Console]::InputEncoding = [System.Text.UTF8Encoding]::new($false); [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); $OutputEncoding = [System.Text.UTF8Encoding]::new($false);\n"
	if !elevate {
		encoded := encodePowerShellCommand(utf8Header + script)
		cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: 0x08000000,
		}
		return cmd.CombinedOutput()
	}

	tmpFile, err := os.CreateTemp("", "memora-ps-out-*.txt")
	if err != nil {
		return nil, err
	}
	outPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(outPath) }()

	escapedOut := strings.ReplaceAll(outPath, "'", "''")
	wrappedScript := fmt.Sprintf("%s$__memoraOut = & { %s } 2>&1 | Out-String; [System.IO.File]::WriteAllText('%s', $__memoraOut, [System.Text.UTF8Encoding]::new($false))", utf8Header, script, escapedOut)
	encoded := encodePowerShellCommand(wrappedScript)
	wrapper := fmt.Sprintf("$p = Start-Process -FilePath 'powershell.exe' -ArgumentList @('-NoProfile','-NonInteractive','-WindowStyle','Hidden','-EncodedCommand','%s') -Verb RunAs -Wait -PassThru; exit $p.ExitCode", encoded)
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", wrapper)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	cmdOut, cmdErr := cmd.CombinedOutput()
	if data, readErr := os.ReadFile(outPath); readErr == nil && len(data) > 0 {
		return data, cmdErr
	}
	return cmdOut, cmdErr
}

func encodePowerShellCommand(script string) string {
	u16 := utf16.Encode([]rune(script))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func ensureWSLAutoReclaimGradual() bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	cfgPath := filepath.Join(home, ".wslconfig")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return false
	}
	text := string(raw)
	lines := strings.Split(text, "\n")
	changed := false
	for i, line := range lines {
		clean := strings.TrimRight(line, "\r")
		trimmed := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(clean)), " ", "")
		if trimmed == "automemoryreclaim=disabled" {
			suffix := ""
			if strings.HasSuffix(line, "\r") {
				suffix = "\r"
			}
			lines[i] = "autoMemoryReclaim=gradual" + suffix
			changed = true
		}
	}
	if !changed {
		return false
	}
	return os.WriteFile(cfgPath, []byte(strings.Join(lines, "\n")), 0o644) == nil
}

type stormListRequest struct {
	Action string `json:"action"`
	Name   string `json:"name"`
}

func (d *dashboardServer) handleStormList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req stormListRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ok := false
	err := d.runOnEngine(func(eng *engine.Engine) {
		switch strings.ToLower(strings.TrimSpace(req.Action)) {
		case "add":
			ok = eng.AddSuppressedSpawner(req.Name)
		case "remove":
			ok = eng.RemoveSuppressedSpawner(req.Name)
		}
		d.mu.RLock()
		a := d.latest
		d.mu.RUnlock()
		a.SoftManaged = len(eng.ManagedProcesses())
		d.UpdateFromEngine(eng, a, false, false)
	})
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    ok,
		"state": d.snapshotState(),
	})
}

func (d *dashboardServer) handleProbeKernelLeak(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	res, err := engine.RunKernelReleaseProbe(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	res.ReleaseRatePct = finiteFloat(res.ReleaseRatePct)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    true,
		"probe": res,
	})
}

func (d *dashboardServer) handleRestartExplorer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	out, cmdErr := engine.RestartExplorer(ctx)
	_, _, _ = d.refreshSnapshotNow(false)
	resp := map[string]any{
		"ok":     cmdErr == nil,
		"output": out,
		"state":  d.snapshotState(),
	}
	if cmdErr != nil {
		resp["error"] = cmdErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

type whitelistRequest struct {
	Action string   `json:"action"`
	Name   string   `json:"name"`
	Names  []string `json:"names,omitempty"`
}

func (d *dashboardServer) SetPendingPick(res proc.WindowPickResult) {
	cp := res
	d.mu.Lock()
	d.pendingPickID++
	d.pendingPick = &cp
	d.mu.Unlock()
}

func (d *dashboardServer) executeWindowPicker() (proc.WindowPickResult, bool) {
	d.mu.RLock()
	lang := d.cfg.Language
	managedSlice := d.managed
	wlCopy := append([]string(nil), d.cfg.Whitelist...)
	d.mu.RUnlock()

	// Best-effort refresh of the whitelist from the live engine. The picker overlay must
	// appear immediately even if the engine loop is busy or wedged on a frozen target,
	// so the round-trip is bounded to 200ms and falls back to the cached snapshot.
	if d.runOnEngine != nil {
		fresh := make(chan []string, 1)
		go func() {
			_ = d.runOnEngine(func(eng *engine.Engine) {
				fresh <- eng.Whitelist()
			})
		}()
		select {
		case w := <-fresh:
			wlCopy = w
		case <-time.After(200 * time.Millisecond):
		}
	}

	managedSet := make(map[uint32]bool, len(managedSlice))
	for _, m := range managedSlice {
		managedSet[m.PID] = true
	}

	isWL := func(pid uint32, name string) bool {
		if len(wlCopy) == 0 {
			return false
		}
		lowName := strings.ToLower(strings.TrimSpace(name))
		var exeLow string
		exeLoaded := false
		for _, r := range wlCopy {
			rl := strings.ToLower(strings.TrimSpace(r))
			if strings.HasPrefix(rl, "dir:") {
				if pid <= 4 {
					continue
				}
				if !exeLoaded {
					exeLow = strings.ToLower(strings.TrimRight(filepath.Clean(proc.ProcessExePath(pid)), `\/`))
					exeLoaded = true
				}
				dir := strings.TrimRight(filepath.Clean(strings.TrimSpace(rl[4:])), `\/`)
				if exeLow != "" && dir != "" && (exeLow == dir || strings.HasPrefix(exeLow, dir+`\`)) {
					return true
				}
				continue
			}
			if lowName == rl {
				return true
			}
			if strings.HasSuffix(rl, "*") {
				pref := strings.TrimSuffix(rl, "*")
				if pref != "" && strings.HasPrefix(lowName, pref) {
					return true
				}
			} else if !strings.Contains(rl, ".") && lowName == rl+".exe" {
				return true
			}
		}
		return false
	}
	isMgd := func(pid uint32) bool {
		return managedSet[pid]
	}

	return RunWindowPicker(lang, isWL, isMgd)
}

// RunPickerAndOpenConfirm triggers the spotlight window picker from the tray menu;
// when a window is picked, it stores the pending result and opens/focuses the UI.
func (d *dashboardServer) RunPickerAndOpenConfirm() {
	res, ok := d.executeWindowPicker()
	if !ok {
		return
	}
	d.SetPendingPick(res)
	d.OpenWindow()
}

func (d *dashboardServer) handlePickWindow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	hwnd := dashHWND.Load()
	wasVisible := false
	if hwnd != 0 {
		if v, _, _ := procIsWindowVisible.Call(hwnd); v != 0 {
			wasVisible = true
			// Hide through the dashboard's own UI thread (non-blocking) so a busy or
			// wedged window procedure can never hold up the pick request.
			_, _, _ = procPostMessage.Call(hwnd, wmDashAction, dashActHide, 0)
			time.Sleep(120 * time.Millisecond)
		}
	}

	res, ok := d.executeWindowPicker()

	if wasVisible && hwnd != 0 {
		_, _, _ = procPostMessage.Call(hwnd, wmDashAction, dashActShowFocus, 0)
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cancelled": false,
		"result":    res,
	})
}

func (d *dashboardServer) handlePickClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID uint64 `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	d.mu.Lock()
	if req.ID == 0 || req.ID == d.pendingPickID {
		d.pendingPick = nil
	}
	d.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (d *dashboardServer) handleWhitelist(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req whitelistRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	var addRes engine.WhitelistAddResult
	var batchRes engine.WhitelistBatchResult
	ok := false
	isAdd := action == "add"
	isBatch := action == "add_batch"
	err := d.runOnEngine(func(eng *engine.Engine) {
		switch action {
		case "add":
			addRes = eng.AddWhitelistDetailed(req.Name)
			ok = addRes.Added
		case "add_batch":
			batchRes = eng.AddWhitelistBatch(req.Names)
			ok = len(batchRes.AddedRules) > 0
		case "remove":
			ok = eng.RemoveWhitelist(req.Name)
		}
		d.mu.RLock()
		a := d.latest
		d.mu.RUnlock()
		a.SoftManaged = len(eng.ManagedProcesses())
		d.UpdateFromEngine(eng, a, false, false)
	})
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	resp := map[string]any{
		"ok":    ok,
		"state": d.snapshotState(),
	}
	if isAdd {
		resp["canonical_name"] = addRes.CanonicalName
		resp["matched_running"] = addRes.MatchedRunning
		resp["restored_count"] = addRes.RestoredCount
	}
	if isBatch {
		resp["added_rules"] = batchRes.AddedRules
		resp["already_rules"] = batchRes.AlreadyRules
		resp["matched_running"] = batchRes.MatchedRunning
		resp["restored_count"] = batchRes.RestoredCount
	}
	writeJSON(w, http.StatusOK, resp)
}

func aggregateJournalTargets(entries []journal.Entry, adaptiveProcs []string, topN int) (map[string]*bloatCulpritDTO, []bloatCulpritDTO) {
	adaptiveSet := make(map[string]bool, len(adaptiveProcs))
	for _, n := range adaptiveProcs {
		adaptiveSet[strings.ToLower(strings.TrimSpace(n))] = true
	}
	procMap := map[string]*bloatCulpritDTO{}
	for _, e := range entries {
		if e.Kind == "storm_throttle" {
			continue
		}
		for _, tgt := range e.Targets {
			if config.ShouldPruneSuppressedSpawner(tgt.Name) {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(tgt.Name))
			if k == "" {
				continue
			}
			ps, exists := procMap[k]
			if !exists {
				ps = &bloatCulpritDTO{
					Name:             tgt.Name,
					AdaptiveCooldown: adaptiveSet[k],
				}
				procMap[k] = ps
			}
			ps.TrimHits++
			if tgt.WorkingSetMB > ps.MaxWorkingSetMB {
				ps.MaxWorkingSetMB = tgt.WorkingSetMB
			}
			if len(e.Targets) > 0 && e.ReclaimedMB > 0 {
				ps.TotalReclaimedMB += e.ReclaimedMB / float64(len(e.Targets))
			}
		}
	}
	list := make([]bloatCulpritDTO, 0, len(procMap))
	for _, ps := range procMap {
		list = append(list, *ps)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].TotalReclaimedMB != list[j].TotalReclaimedMB {
			return list[i].TotalReclaimedMB > list[j].TotalReclaimedMB
		}
		if list[i].TrimHits != list[j].TrimHits {
			return list[i].TrimHits > list[j].TrimHits
		}
		return list[i].MaxWorkingSetMB > list[j].MaxWorkingSetMB
	})
	if topN > 0 && len(list) > topN {
		list = list[:topN]
	}
	return procMap, list
}

func reportExportDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dl := filepath.Join(home, "Downloads")
		if info, err := os.Stat(dl); err == nil && info.IsDir() {
			return dl
		}
	}
	dir := filepath.Join(config.Dir(), "reports")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func (d *dashboardServer) handleExportReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "open" {
		target := filepath.Clean(strings.TrimSpace(r.URL.Query().Get("path")))
		expDir := filepath.Clean(reportExportDir())
		if target == "" || !strings.HasPrefix(strings.ToLower(target), strings.ToLower(expDir)) || !strings.HasSuffix(strings.ToLower(target), ".json") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid report path"})
			return
		}
		cmd := exec.Command("explorer.exe", "/select,"+target)
		_ = cmd.Start()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}

	state := d.snapshotState()
	entries, _ := journal.Tail(filepath.Join(config.Dir(), "journal.jsonl"), 500)
	byAction := map[string]int{}
	for _, e := range entries {
		key := e.Kind
		if e.Action != "" {
			key += ":" + e.Action
		}
		byAction[key]++
	}
	procMap, _ := aggregateJournalTargets(entries, state.Assessment.AdaptiveCooldownProcs, 0)

	probes := engine.LoadTelemetryProbes(250)
	report := map[string]any{
		"exported_at":      time.Now(),
		"version":          version,
		"config_dir":       config.Dir(),
		"current_state":    state,
		"action_counts":    byAction,
		"target_summary":   procMap,
		"journal_count":    len(entries),
		"journal":          entries,
		"probe_count":      len(probes),
		"telemetry_probes": probes,
	}
	fname := fmt.Sprintf("memora-diagnostic-report-%s.json", time.Now().Format("20060102-150405"))
	if mode == "save" || r.Method == http.MethodPost {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		fullPath := filepath.Join(reportExportDir(), fname)
		if err := os.WriteFile(fullPath, raw, 0o644); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"filename":   fname,
			"path":       fullPath,
			"size_bytes": len(raw),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)
}

func (d *dashboardServer) handleWindowCtl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ok := controlDashboardWindow(req.Action)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        ok,
		"maximized": isDashboardWindowMaximized(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		fallback, _ := json.Marshal(map[string]string{"error": "json marshal failed: " + err.Error()})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(fallback)))
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(fallback)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
