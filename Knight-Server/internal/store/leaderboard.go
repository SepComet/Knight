package store

import (
	"context"
	"strings"
	"time"

	"knight-server/internal/world"
)

// SpeedrunLeaderboardRow 最快通关榜条目（outcome = 1，按 duration_sec 升序）。
type SpeedrunLeaderboardRow struct {
	MatchID     uint64
	DurationSec uint32
	Seed        uint64
	Players     []string
	FinishedAt  time.Time
}

// KillsLeaderboardRow 总击杀榜条目（按 SUM(kills) 降序）。
type KillsLeaderboardRow struct {
	UID        uint64
	Name       string
	TotalKills uint64
	Matches    uint32
}

// GetSpeedrunLeaderboard 查询最快通关榜（仅统计 Victory，按耗时升序、完成时间升序）。
func (s *Store) GetSpeedrunLeaderboard(ctx context.Context, limit int) ([]SpeedrunLeaderboardRow, error) {
	if limit <= 0 {
		limit = world.Global().LeaderboardDefaultLimit
	}
	if limit > world.Global().LeaderboardMaxLimit {
		limit = world.Global().LeaderboardMaxLimit
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT match_id, duration_sec, seed, finished_at
FROM matches
WHERE outcome = 1
ORDER BY duration_sec ASC, finished_at ASC, match_id ASC
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SpeedrunLeaderboardRow
	var matchIDs []any
	idxByMatch := make(map[uint64]int)
	for rows.Next() {
		var r SpeedrunLeaderboardRow
		if err := rows.Scan(&r.MatchID, &r.DurationSec, &r.Seed, &r.FinishedAt); err != nil {
			return nil, err
		}
		idxByMatch[r.MatchID] = len(out)
		matchIDs = append(matchIDs, r.MatchID)
		r.Players = []string{}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	placeholders := strings.Repeat("?,", len(matchIDs))
	placeholders = placeholders[:len(placeholders)-1]
	pRows, err := s.db.QueryContext(ctx, `
SELECT mp.match_id, u.name
FROM match_players mp
JOIN users u ON u.uid = mp.uid
WHERE mp.match_id IN (`+placeholders+`)
ORDER BY mp.match_id ASC, mp.uid ASC`, matchIDs...)
	if err != nil {
		return nil, err
	}
	defer pRows.Close()

	for pRows.Next() {
		var matchID uint64
		var name string
		if err := pRows.Scan(&matchID, &name); err != nil {
			return nil, err
		}
		if idx, ok := idxByMatch[matchID]; ok {
			out[idx].Players = append(out[idx].Players, name)
		}
	}
	if err := pRows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetKillsLeaderboard 查询总击杀榜（聚合 match_players.kills，按总击杀降序）。
func (s *Store) GetKillsLeaderboard(ctx context.Context, limit int) ([]KillsLeaderboardRow, error) {
	if limit <= 0 {
		limit = world.Global().LeaderboardDefaultLimit
	}
	if limit > world.Global().LeaderboardMaxLimit {
		limit = world.Global().LeaderboardMaxLimit
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT u.uid, u.name, CAST(SUM(mp.kills) AS UNSIGNED) AS total_kills, COUNT(mp.match_id) AS matches
FROM match_players mp
JOIN users u ON u.uid = mp.uid
JOIN matches m ON m.match_id = mp.match_id
GROUP BY u.uid, u.name
ORDER BY total_kills DESC, u.uid ASC
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []KillsLeaderboardRow
	for rows.Next() {
		var r KillsLeaderboardRow
		if err := rows.Scan(&r.UID, &r.Name, &r.TotalKills, &r.Matches); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
