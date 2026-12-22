package admin

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"knight-server/internal/world"
)

const (
	defaultOverviewDays = 7
	maxOverviewDays     = 90
)

func (s *Server) handleDashboardOverview(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}

	days := defaultOverviewDays
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > maxOverviewDays {
			writeError(w, http.StatusBadRequest, "days must be between 1 and 90")
			return
		}
		days = v
	}

	data, err := s.deps.Store.GetDashboardOverview(r.Context(), days)
	if err != nil {
		slog.Error("admin dashboard overview query failed", "days", days, "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	kpi := DashboardKPI{
		TotalUsers: data.TotalUsers,
		Matches24h: data.Matches24h,
		WinRate24h: data.WinRate24h,
	}
	if s.deps.Runtime != nil {
		kpi.OnlineUsers = len(s.deps.Runtime.OnlineSessions())
		ts := s.deps.Runtime.TickStats()
		kpi.TickAvgMs = ts.AvgMs
		kpi.TickP99Ms = ts.P99Ms
	}
	if s.deps.Rooms != nil {
		kpi.WaitingRooms = len(s.deps.Rooms.WaitingRooms())
		kpi.RunningRooms = len(s.deps.Rooms.RunningRooms())
	}

	dailyMatches := data.DailyMatches
	if dailyMatches == nil {
		dailyMatches = []DailyMatchPoint{}
	}
	coinFlow := data.CoinFlow
	if coinFlow == nil {
		coinFlow = []DailyCoinFlowPoint{}
	}

	writeJSON(w, http.StatusOK, DashboardOverviewResponse{
		KPI:          kpi,
		DailyMatches: dailyMatches,
		CoinFlow:     coinFlow,
	})
}

func (s *Server) handleDashboardBalance(w http.ResponseWriter, r *http.Request) {
	if s.deps.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "store not available")
		return
	}

	stats, err := s.deps.Store.GetBalanceStats(r.Context())
	if err != nil {
		slog.Error("admin dashboard balance query failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if stats.Weapons == nil {
		stats.Weapons = []WeaponBalanceStat{}
	} else {
		weaponNames := weaponNameMap()
		for i := range stats.Weapons {
			if stats.Weapons[i].Name == "" {
				if name, ok := weaponNames[stats.Weapons[i].WeaponID]; ok {
					stats.Weapons[i].Name = name
				}
			}
		}
	}

	if stats.Characters == nil {
		stats.Characters = []CharacterBalanceStat{}
	} else {
		for i := range stats.Characters {
			if stats.Characters[i].Name == "" {
				stats.Characters[i].Name = characterDisplayName(stats.Characters[i].CharacterID)
			}
		}
	}

	if stats.Bosses == nil {
		stats.Bosses = []BossBalanceStat{}
	} else {
		for i := range stats.Bosses {
			if stats.Bosses[i].Name == "" {
				stats.Bosses[i].Name = enemyDisplayName(stats.Bosses[i].BossID)
			}
		}
	}

	if stats.StageFunnel == nil {
		stats.StageFunnel = []StageFunnelPoint{}
	}

	writeJSON(w, http.StatusOK, stats)
}

func weaponNameMap() map[uint32]string {
	weapons := world.AllWeapons()
	out := make(map[uint32]string, len(weapons))
	for _, w := range weapons {
		if w.DisplayName != "" {
			out[w.ID] = w.DisplayName
		} else {
			out[w.ID] = w.Name
		}
	}
	return out
}

func characterDisplayName(id uint32) string {
	if cfg, ok := world.GetCharacterConfig(id); ok {
		if cfg.DisplayName != "" {
			return cfg.DisplayName
		}
		return cfg.Name
	}
	return ""
}

func enemyDisplayName(id uint32) string {
	if cfg, ok := world.GetEnemyConfig(id); ok {
		if cfg.DisplayName != "" {
			return cfg.DisplayName
		}
		return cfg.CodeName
	}
	return ""
}
