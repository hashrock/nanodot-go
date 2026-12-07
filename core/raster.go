package core

// ドット単位の図形ラスタライズ

// Line はブレゼンハムの直線（両端を含む）
func Line(a, b Point) []Point {
	var pts []Point
	x, y := a.X, a.Y
	dx, dy := absInt(b.X-a.X), -absInt(b.Y-a.Y)
	sx, sy := -1, -1
	if a.X < b.X {
		sx = 1
	}
	if a.Y < b.Y {
		sy = 1
	}
	err := dx + dy
	for {
		pts = append(pts, Point{x, y})
		if x == b.X && y == b.Y {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x += sx
		}
		if e2 <= dx {
			err += dx
			y += sy
		}
	}
	return pts
}

// RectPoints は 2 点を対角とする矩形の輪郭（filled なら中も）
func RectPoints(a, b Point, filled bool) []Point {
	r := RectCorner(a, b)
	var pts []Point
	for y := r.Y; y < r.MaxY(); y++ {
		for x := r.X; x < r.MaxX(); x++ {
			if filled || x == r.X || y == r.Y || x == r.MaxX()-1 || y == r.MaxY()-1 {
				pts = append(pts, Point{x, y})
			}
		}
	}
	return pts
}

// EllipsePoints は 2 点を対角とする矩形に内接する楕円。輪郭は 4 近傍のどれかが外側になる画素（8 連結の細線）
func EllipsePoints(a, b Point, filled bool) []Point {
	r := RectCorner(a, b)
	rx, ry := float64(r.W)/2, float64(r.H)/2
	cx, cy := float64(r.X)+rx, float64(r.Y)+ry
	inside := func(x, y int) bool {
		if !r.Contains(Point{x, y}) {
			return false
		}
		nx, ny := (float64(x)+0.5-cx)/rx, (float64(y)+0.5-cy)/ry
		return nx*nx+ny*ny <= 1.0
	}
	var pts []Point
	for y := r.Y; y < r.MaxY(); y++ {
		for x := r.X; x < r.MaxX(); x++ {
			if !inside(x, y) {
				continue
			}
			if filled || !inside(x-1, y) || !inside(x+1, y) || !inside(x, y-1) || !inside(x, y+1) {
				pts = append(pts, Point{x, y})
			}
		}
	}
	return pts
}

// Constrain は Shift 押下時の制約: 直線は 45° 単位（diagonalSnap）、矩形・楕円は正方形
func Constrain(a, b Point, diagonalSnap bool) Point {
	dx, dy := b.X-a.X, b.Y-a.Y
	if diagonalSnap {
		adx, ady := absInt(dx), absInt(dy)
		if adx > ady*2 {
			return Point{b.X, a.Y}
		}
		if ady > adx*2 {
			return Point{a.X, b.Y}
		}
	}
	m := max(absInt(dx), absInt(dy))
	x, y := a.X+m, a.Y+m
	if dx < 0 {
		x = a.X - m
	}
	if dy < 0 {
		y = a.Y - m
	}
	return Point{x, y}
}

// FloodRegion は 4 近傍で同じ色がつながる領域（clip 内）
func FloodRegion(buf *Buffer, p Point, clip Rect) []Point {
	area := clip.Intersect(buf.Bounds())
	if !area.Contains(p) {
		return nil
	}
	target := buf.At(p.X, p.Y)
	visited := make([]bool, area.W*area.H)
	idx := func(q Point) int { return (q.Y-area.Y)*area.W + (q.X - area.X) }
	stack := []Point{p}
	visited[idx(p)] = true
	var out []Point
	for len(stack) > 0 {
		q := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		out = append(out, q)
		for _, n := range [4]Point{{q.X - 1, q.Y}, {q.X + 1, q.Y}, {q.X, q.Y - 1}, {q.X, q.Y + 1}} {
			if area.Contains(n) && !visited[idx(n)] && buf.At(n.X, n.Y) == target {
				visited[idx(n)] = true
				stack = append(stack, n)
			}
		}
	}
	return out
}
