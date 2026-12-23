package world

import "math"

// resolveCollisions 将圆心为 pos、半径为 radius 的实体约束在房间范围内且不穿透任何生效墙体 AABB
// （静态墙 + 生效门挡板，见 MapDef.ActiveWalls）。
// 迭代解算多墙拐角接触，沿最短穿透法线推出，天然支持贴墙滑动。
func resolveCollisions(pos Vec2, radius float32, m CollisionGeom) Vec2 {
	pos = clampToRoomBounds(pos, radius, m)
	iterations := globalCfg.CollisionMaxIterations
	if iterations < 1 {
		iterations = 1
	}
	for i := 0; i < iterations; i++ {
		moved := false
		for _, wall := range m.Walls {
			next, hit := resolveCircleAABB(pos, radius, wall)
			if hit {
				pos = next
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	return clampToRoomBounds(pos, radius, m)
}

// circleHitsAnyWall 检测圆是否与房间边界外或任一生效墙体 AABB 相交（子弹碰墙 / 关门挡弹判定）。
func circleHitsAnyWall(pos Vec2, radius float32, m CollisionGeom) bool {
	if pos.X-radius < 0 || pos.X+radius > m.Width || pos.Y-radius < 0 || pos.Y+radius > m.Height {
		return true
	}
	for _, wall := range m.Walls {
		if circleOverlapsAABB(pos, radius, wall) {
			return true
		}
	}
	return false
}

// sweepCircleAgainstWalls 对圆心从 start 到 end 的线段与房间边界及所有生效墙体做扫掠相交检测。
// 命中时返回首次接触点（按膨胀半径后的精确表面接触位置）与 true；未命中返回 (end, false)。
// 既消除高速弹道（如狙击弹 30u/s）的单帧穿墙，也确保碰墙爆炸/销毁坐标紧贴墙面而非提前或深入墙内。
func sweepCircleAgainstWalls(start, end Vec2, radius float32, m CollisionGeom) (Vec2, bool) {
	hitPos, _, hit := sweepCircleAgainstWallsWithNormal(start, end, radius, m)
	return hitPos, hit
}

// sweepCircleAgainstWallsWithNormal 对圆心从 start 到 end 的线段与房间边界及所有生效墙体做扫掠相交检测。
// 命中时返回首次接触点、精确单位外法线（指向可通行区域，贴角时双轴合成并归一化）与 true；
// 未命中时返回 (end, Vec2{}, false)。
func sweepCircleAgainstWallsWithNormal(start, end Vec2, radius float32, m CollisionGeom) (hitPos Vec2, normal Vec2, hit bool) {
	if radius < 0 {
		radius = 0
	}
	dx := float64(end.X - start.X)
	dy := float64(end.Y - start.Y)
	if circleHitsAnyWall(start, radius, m) {
		return start, estimateWallOutNormal(start, dx, dy, radius, m), true
	}

	if dx*dx+dy*dy < 1e-12 {
		return end, Vec2{}, false
	}

	const cornerEps = 1e-6
	bestT := 2.0
	var bestNX, bestNY float64
	updateHit := func(t, nx, ny float64) {
		if t < 0 {
			t = 0
		}
		if !hit || t < bestT-cornerEps {
			bestT = t
			bestNX = nx
			bestNY = ny
			hit = true
		} else if math.Abs(t-bestT) <= cornerEps {
			// 同时命中角点或相邻墙面时合成双轴外法线（例如角落反弹双轴反转）
			bestNX += nx
			bestNY += ny
		}
	}

	// 1. 房间四边界（向内收缩 radius）
	minBoundX := float64(radius)
	maxBoundX := float64(m.Width - radius)
	minBoundY := float64(radius)
	maxBoundY := float64(m.Height - radius)
	if dx < -1e-9 && float64(end.X) < minBoundX {
		t := (minBoundX - float64(start.X)) / dx
		if t >= 0 && t <= 1.0 {
			updateHit(t, 1, 0)
		}
	} else if dx > 1e-9 && float64(end.X) > maxBoundX {
		t := (maxBoundX - float64(start.X)) / dx
		if t >= 0 && t <= 1.0 {
			updateHit(t, -1, 0)
		}
	}
	if dy < -1e-9 && float64(end.Y) < minBoundY {
		t := (minBoundY - float64(start.Y)) / dy
		if t >= 0 && t <= 1.0 {
			updateHit(t, 0, 1)
		}
	} else if dy > 1e-9 && float64(end.Y) > maxBoundY {
		t := (maxBoundY - float64(start.Y)) / dy
		if t >= 0 && t <= 1.0 {
			updateHit(t, 0, -1)
		}
	}

	// 2. 所有生效墙体（按 radius 膨胀后的 AABB 做 Slab 射线求交）
	r64 := float64(radius)
	for _, wall := range m.Walls {
		t, nx, ny, ok := raycastExpandedAABBWithNormal(
			float64(start.X), float64(start.Y), dx, dy,
			float64(wall.MinX)-r64, float64(wall.MinY)-r64,
			float64(wall.MaxX)+r64, float64(wall.MaxY)+r64,
		)
		if ok && t <= 1.0 {
			updateHit(t, nx, ny)
		}
	}

	if !hit || bestT > 1.0 {
		return end, Vec2{}, false
	}
	if bestT < 0 {
		bestT = 0
	}
	norm := normalizeVec2F64(bestNX, bestNY)
	if norm.X == 0 && norm.Y == 0 {
		norm = estimateFallbackNormal(-dx, -dy)
	}
	return Vec2{
		X: start.X + float32(dx*bestT),
		Y: start.Y + float32(dy*bestT),
	}, norm, true
}

func normalizeVec2F64(x, y float64) Vec2 {
	lenSq := x*x + y*y
	if lenSq <= 1e-18 {
		return Vec2{}
	}
	inv := 1.0 / math.Sqrt(lenSq)
	return Vec2{X: float32(x * inv), Y: float32(y * inv)}
}

func estimateFallbackNormal(rx, ry float64) Vec2 {
	n := normalizeVec2F64(rx, ry)
	if n.X == 0 && n.Y == 0 {
		return Vec2{X: 1, Y: 0}
	}
	return n
}

func estimateWallOutNormal(pos Vec2, dx, dy float64, radius float32, m CollisionGeom) Vec2 {
	var nx, ny float64
	if pos.X-radius < 0 {
		nx += 1
	} else if pos.X+radius > m.Width {
		nx -= 1
	}
	if pos.Y-radius < 0 {
		ny += 1
	} else if pos.Y+radius > m.Height {
		ny -= 1
	}
	for _, wall := range m.Walls {
		if circleOverlapsAABB(pos, radius, wall) {
			resolved, moved := resolveCircleAABB(pos, radius, wall)
			if moved {
				pn := normalizeVec2F64(float64(resolved.X-pos.X), float64(resolved.Y-pos.Y))
				nx += float64(pn.X)
				ny += float64(pn.Y)
			}
		}
	}
	if n := normalizeVec2F64(nx, ny); n.X != 0 || n.Y != 0 {
		return n
	}
	return estimateFallbackNormal(-dx, -dy)
}

// raycastExpandedAABB 计算线段 (sx,sy) + t*(dx,dy), t∈[0,1] 与轴对齐矩形 [minX,maxX]×[minY,maxY] 的首次命中参数。
func raycastExpandedAABB(sx, sy, dx, dy, minX, minY, maxX, maxY float64) (float64, bool) {
	t, _, _, ok := raycastExpandedAABBWithNormal(sx, sy, dx, dy, minX, minY, maxX, maxY)
	return t, ok
}

// raycastExpandedAABBWithNormal 计算线段与膨胀 AABB 的首次命中参数及单位外法线（贴角双轴合成并归一化）。
func raycastExpandedAABBWithNormal(sx, sy, dx, dy, minX, minY, maxX, maxY float64) (t float64, nx, ny float64, ok bool) {
	const cornerEps = 1e-6
	tMin := 0.0
	tMax := 1.0
	hasEntry := false

	updateEntry := func(candT, candNX, candNY float64) {
		if !hasEntry || candT > tMin+cornerEps {
			tMin = candT
			nx = candNX
			ny = candNY
			hasEntry = true
		} else if math.Abs(candT-tMin) <= cornerEps {
			nx += candNX
			ny += candNY
		}
	}

	if math.Abs(dx) < 1e-12 {
		if sx <= minX || sx >= maxX {
			return 0, 0, 0, false
		}
	} else {
		invD := 1.0 / dx
		t1 := (minX - sx) * invD
		t2 := (maxX - sx) * invD
		entryNX := -1.0
		if t1 > t2 {
			t1, t2 = t2, t1
			entryNX = 1.0
		}
		if t1 >= 0 {
			updateEntry(t1, entryNX, 0)
		}
		if t2 < tMax {
			tMax = t2
		}
		if tMin > tMax {
			return 0, 0, 0, false
		}
	}

	if math.Abs(dy) < 1e-12 {
		if sy <= minY || sy >= maxY {
			return 0, 0, 0, false
		}
	} else {
		invD := 1.0 / dy
		t1 := (minY - sy) * invD
		t2 := (maxY - sy) * invD
		entryNY := -1.0
		if t1 > t2 {
			t1, t2 = t2, t1
			entryNY = 1.0
		}
		if t1 >= 0 {
			updateEntry(t1, 0, entryNY)
		}
		if t2 < tMax {
			tMax = t2
		}
		if tMin > tMax {
			return 0, 0, 0, false
		}
	}

	if tMax < 0 || tMin > 1.0 {
		return 0, 0, 0, false
	}
	if !hasEntry {
		return 0, 0, 0, true
	}
	norm := normalizeVec2F64(nx, ny)
	return tMin, float64(norm.X), float64(norm.Y), true
}

func circleOverlapsAABB(pos Vec2, radius float32, r Rect) bool {
	cx := clampF32(pos.X, r.MinX, r.MaxX)
	cy := clampF32(pos.Y, r.MinY, r.MaxY)
	dx := float64(pos.X - cx)
	dy := float64(pos.Y - cy)
	return dx*dx+dy*dy < float64(radius)*float64(radius)
}

func circlesOverlap(a Vec2, rA float32, b Vec2, rB float32) bool {
	dx := float64(a.X - b.X)
	dy := float64(a.Y - b.Y)
	sum := float64(rA + rB)
	return dx*dx+dy*dy <= sum*sum
}

func pointInRect(p Vec2, r Rect) bool {
	return p.X >= r.MinX && p.X <= r.MaxX && p.Y >= r.MinY && p.Y <= r.MaxY
}

func distSq(a, b Vec2) float32 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	return dx*dx + dy*dy
}

func angleDeg(from, to Vec2) float32 {
	return float32(math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X)) * 180.0 / math.Pi)
}

func degToDir(deg float32) Vec2 {
	rad := float64(deg) * math.Pi / 180.0
	return Vec2{X: float32(math.Cos(rad)), Y: float32(math.Sin(rad))}
}

func clampToRoomBounds(pos Vec2, radius float32, m CollisionGeom) Vec2 {
	minX, maxX := radius, m.Width-radius
	minY, maxY := radius, m.Height-radius
	if minX <= maxX {
		if pos.X < minX {
			pos.X = minX
		} else if pos.X > maxX {
			pos.X = maxX
		}
	}
	if minY <= maxY {
		if pos.Y < minY {
			pos.Y = minY
		} else if pos.Y > maxY {
			pos.Y = maxY
		}
	}
	return pos
}

// resolveCircleAABB 检测并解算圆形与 AABB 的重叠；未重叠返回 (pos, false)。
func resolveCircleAABB(pos Vec2, radius float32, r Rect) (Vec2, bool) {
	cx := clampF32(pos.X, r.MinX, r.MaxX)
	cy := clampF32(pos.Y, r.MinY, r.MaxY)

	dx := float64(pos.X - cx)
	dy := float64(pos.Y - cy)
	distSqVal := dx*dx + dy*dy
	rad := float64(radius)

	if distSqVal >= rad*rad {
		return pos, false
	}

	if distSqVal > 1e-12 {
		dist := math.Sqrt(distSqVal)
		push := rad - dist
		return Vec2{
			X: pos.X + float32(dx/dist*push),
			Y: pos.Y + float32(dy/dist*push),
		}, true
	}

	// 圆心落入 AABB 内部：沿穿透最浅的边推出
	penLeft := pos.X - r.MinX
	penRight := r.MaxX - pos.X
	penBottom := pos.Y - r.MinY
	penTop := r.MaxY - pos.Y

	minPen := penLeft
	out := Vec2{X: r.MinX - radius, Y: pos.Y}
	if penRight < minPen {
		minPen = penRight
		out = Vec2{X: r.MaxX + radius, Y: pos.Y}
	}
	if penBottom < minPen {
		minPen = penBottom
		out = Vec2{X: pos.X, Y: r.MinY - radius}
	}
	if penTop < minPen {
		out = Vec2{X: pos.X, Y: r.MaxY + radius}
	}
	return out, true
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
