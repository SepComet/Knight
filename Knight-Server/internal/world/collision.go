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
	if radius < 0 {
		radius = 0
	}
	if circleHitsAnyWall(start, radius, m) {
		return start, true
	}

	dx := float64(end.X - start.X)
	dy := float64(end.Y - start.Y)
	if dx*dx+dy*dy < 1e-12 {
		return end, false
	}

	bestT := 2.0
	hit := false

	// 1. 房间四边界（向内收缩 radius）
	minBoundX := float64(radius)
	maxBoundX := float64(m.Width - radius)
	minBoundY := float64(radius)
	maxBoundY := float64(m.Height - radius)
	if dx < -1e-9 && float64(end.X) < minBoundX {
		t := (minBoundX - float64(start.X)) / dx
		if t >= 0 && t < bestT {
			bestT = t
			hit = true
		}
	} else if dx > 1e-9 && float64(end.X) > maxBoundX {
		t := (maxBoundX - float64(start.X)) / dx
		if t >= 0 && t < bestT {
			bestT = t
			hit = true
		}
	}
	if dy < -1e-9 && float64(end.Y) < minBoundY {
		t := (minBoundY - float64(start.Y)) / dy
		if t >= 0 && t < bestT {
			bestT = t
			hit = true
		}
	} else if dy > 1e-9 && float64(end.Y) > maxBoundY {
		t := (maxBoundY - float64(start.Y)) / dy
		if t >= 0 && t < bestT {
			bestT = t
			hit = true
		}
	}

	// 2. 所有生效墙体（按 radius 膨胀后的 AABB 做 Slab 射线求交）
	r64 := float64(radius)
	for _, wall := range m.Walls {
		t, ok := raycastExpandedAABB(
			float64(start.X), float64(start.Y), dx, dy,
			float64(wall.MinX)-r64, float64(wall.MinY)-r64,
			float64(wall.MaxX)+r64, float64(wall.MaxY)+r64,
		)
		if ok && t < bestT {
			bestT = t
			hit = true
		}
	}

	if !hit || bestT > 1.0 {
		return end, false
	}
	if bestT < 0 {
		bestT = 0
	}
	return Vec2{
		X: start.X + float32(dx*bestT),
		Y: start.Y + float32(dy*bestT),
	}, true
}

// raycastExpandedAABB 计算线段 (sx,sy) + t*(dx,dy), t∈[0,1] 与轴对齐矩形 [minX,maxX]×[minY,maxY] 的首次命中参数。
func raycastExpandedAABB(sx, sy, dx, dy, minX, minY, maxX, maxY float64) (float64, bool) {
	tMin := 0.0
	tMax := 1.0

	if math.Abs(dx) < 1e-12 {
		if sx <= minX || sx >= maxX {
			return 0, false
		}
	} else {
		invD := 1.0 / dx
		t1 := (minX - sx) * invD
		t2 := (maxX - sx) * invD
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tMin {
			tMin = t1
		}
		if t2 < tMax {
			tMax = t2
		}
		if tMin > tMax {
			return 0, false
		}
	}

	if math.Abs(dy) < 1e-12 {
		if sy <= minY || sy >= maxY {
			return 0, false
		}
	} else {
		invD := 1.0 / dy
		t1 := (minY - sy) * invD
		t2 := (maxY - sy) * invD
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tMin {
			tMin = t1
		}
		if t2 < tMax {
			tMax = t2
		}
		if tMin > tMax {
			return 0, false
		}
	}

	if tMax < 0 || tMin > 1.0 {
		return 0, false
	}
	if tMin < 0 {
		return 0, true
	}
	return tMin, true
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
