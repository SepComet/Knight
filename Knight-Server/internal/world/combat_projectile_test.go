package world

import (
	"math"
	"slices"
	"testing"
)

func TestSweepCircleAgainstWalls_ExactContactAndNoTunneling(t *testing.T) {
	geom := CollisionGeom{
		Width:  30,
		Height: 20,
		Walls: []Rect{
			{MinX: 15, MinY: 8, MaxX: 20, MaxY: 9}, // 1-tile 水平薄墙（与 Room_001 一致）
		},
	}

	// 1. 步枪子弹以紧凑碰墙半径 (0.06) 垂直向上射向水平墙 [15,8,20,9]
	wallR := projectileWallRadius(0.25)
	if wallR != projectileWallRadiusMax {
		t.Fatalf("projectileWallRadius(0.25) = %v, want %v", wallR, projectileWallRadiusMax)
	}
	hitPos, hit := sweepCircleAgainstWalls(Vec2{X: 17.5, Y: 7.4}, Vec2{X: 17.5, Y: 8.2}, wallR, geom)
	if !hit {
		t.Fatal("expected swept collision against horizontal wall")
	}
	wantY := float32(8.0) - wallR
	if math.Abs(float64(hitPos.Y-wantY)) > 1e-4 || math.Abs(float64(hitPos.X-17.5)) > 1e-4 {
		t.Fatalf("hitPos = %+v, want (17.5, %.4f)", hitPos, wantY)
	}

	// 2. 高速狙击弹单步横穿整堵 1-tile 墙（从 y=7.6 直跳到 y=9.4）也必须被精确截停在墙面，不得穿墙
	sniperHitPos, sniperHit := sweepCircleAgainstWalls(Vec2{X: 17.5, Y: 7.6}, Vec2{X: 17.5, Y: 9.4}, wallR, geom)
	if !sniperHit {
		t.Fatal("high-speed sniper shot tunneled through 1-tile wall")
	}
	if math.Abs(float64(sniperHitPos.Y-wantY)) > 1e-4 {
		t.Fatalf("sniper hitPos = %+v, want Y=%.4f", sniperHitPos, wantY)
	}

	// 3. 擦墙平行射击：离墙 0.15 tile（约 5px 视觉间隙，小于旧 proj.Radius=0.25）不应被墙提前吞噬
	endPos, grazed := sweepCircleAgainstWalls(Vec2{X: 14.0, Y: 7.85}, Vec2{X: 21.0, Y: 7.85}, wallR, geom)
	if grazed {
		t.Fatalf("parallel grazing shot at 0.15 tiles from wall should not hit wall, got hit at %+v", endPos)
	}
}

func TestProjectileWallCollision_PointBlankDoesNotSpawnPastThinWall(t *testing.T) {
	sender := newFakeSender()
	room, _ := newRoomOnMap(roomConfig{
		roomID:             901,
		seed:               42,
		playerUIDs:         []uint64{1001},
		loadedTimeoutTicks: 90,
		snapshotEveryTicks: 2,
		moveSpeed:          DefaultMoveSpeed,
		playerRadius:       DefaultPlayerRadius,
		playerHP:           DefaultPlayerHP,
		uidSender:          sender,
	}, 1) // Room_001 含 1-tile 水平墙 [15,8,20,9]
	room.handleRoomLoaded(1001, 1)

	p := room.byUID[1001]
	// 贴着水平墙下沿站位并垂直朝墙内射击
	p.Pos = Vec2{X: 17.5, Y: 8.0 - DefaultPlayerRadius - 0.01}
	p.Facing = 90

	w := GetWeaponConfig(WeaponConfigRifle)
	proj := room.createProjectileWithPierce(p.EntityID, p.UID, true, w.ProjConfigID, p.Pos, p.Facing, w.ProjSpeed, w.Range, w.ProjRadius, w.Damage, 0, 1)
	if proj.Pos.Y > 8.0 {
		t.Fatalf("point-blank projectile spawned past wall face: pos=%+v", proj.Pos)
	}

	room.tickProjectiles(1.0 / 30.0)
	if slices.Contains(room.projectiles, proj) {
		t.Fatalf("point-blank shot into wall should despawn on first tick, pos=%+v", proj.Pos)
	}
	if proj.Pos.Y > 8.0 {
		t.Fatalf("despawn pos penetrated wall: %+v", proj.Pos)
	}
}
