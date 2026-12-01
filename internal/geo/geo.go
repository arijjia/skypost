// Package geo — геометрия для fusion: перевод координат постов в локальную
// метрическую систему, луч по азимуту и углу места, триангуляция цели по
// лучам с нескольких постов.
//
// Локальная система — «восток — север — верх» (ENU) с началом в опорной
// точке. Для района размером в десятки километров достаточно
// равнопромежуточной проекции: ошибка из-за кривизны Земли на 10 км — порядка
// метра, что меньше ошибки угла визирования.
package geo

import (
	"errors"
	"math"
)

// EarthRadius — средний радиус Земли, м.
const EarthRadius = 6371008.8

// Vec3 — вектор в локальной системе ENU, метры.
type Vec3 struct{ E, N, U float64 }

// Add возвращает a + b.
func (a Vec3) Add(b Vec3) Vec3 { return Vec3{a.E + b.E, a.N + b.N, a.U + b.U} }

// Sub возвращает a − b.
func (a Vec3) Sub(b Vec3) Vec3 { return Vec3{a.E - b.E, a.N - b.N, a.U - b.U} }

// Scale возвращает k·a.
func (a Vec3) Scale(k float64) Vec3 { return Vec3{a.E * k, a.N * k, a.U * k} }

// Dot — скалярное произведение.
func (a Vec3) Dot(b Vec3) float64 { return a.E*b.E + a.N*b.N + a.U*b.U }

// Norm — длина вектора.
func (a Vec3) Norm() float64 { return math.Sqrt(a.Dot(a)) }

// LatLon — географические координаты: градусы и высота над уровнем моря, м.
type LatLon struct{ Lat, Lon, Alt float64 }

// Frame — локальная система ENU с началом в опорной точке.
type Frame struct{ Origin LatLon }

// ToENU переводит географические координаты в локальные.
func (f Frame) ToENU(p LatLon) Vec3 {
	lat0 := rad(f.Origin.Lat)
	return Vec3{
		E: rad(p.Lon-f.Origin.Lon) * math.Cos(lat0) * EarthRadius,
		N: rad(p.Lat-f.Origin.Lat) * EarthRadius,
		U: p.Alt - f.Origin.Alt,
	}
}

// ToLatLon — обратное преобразование.
func (f Frame) ToLatLon(v Vec3) LatLon {
	lat0 := rad(f.Origin.Lat)
	return LatLon{
		Lat: f.Origin.Lat + deg(v.N/EarthRadius),
		Lon: f.Origin.Lon + deg(v.E/(EarthRadius*math.Cos(lat0))),
		Alt: f.Origin.Alt + v.U,
	}
}

// Direction — единичный вектор направления по азимуту (от севера по часовой
// стрелке) и углу места (вверх от горизонта), градусы.
func Direction(azimuthDeg, elevationDeg float64) Vec3 {
	az, el := rad(azimuthDeg), rad(elevationDeg)
	return Vec3{
		E: math.Cos(el) * math.Sin(az),
		N: math.Cos(el) * math.Cos(az),
		U: math.Sin(el),
	}
}

// Bearing — обратное к Direction: азимут [0, 360) и угол места вектора.
func Bearing(v Vec3) (azimuthDeg, elevationDeg float64) {
	az := deg(math.Atan2(v.E, v.N))
	if az < 0 {
		az += 360
	}
	return az, deg(math.Atan2(v.U, math.Hypot(v.E, v.N)))
}

// Ray — луч визирования: из точки поста в направлении цели.
type Ray struct {
	Origin Vec3
	Dir    Vec3 // единичный
}

// NewRay строит луч из точки по азимуту и углу места.
func NewRay(origin Vec3, azimuthDeg, elevationDeg float64) Ray {
	return Ray{Origin: origin, Dir: Direction(azimuthDeg, elevationDeg)}
}

// At — точка луча на расстоянии t от начала.
func (r Ray) At(t float64) Vec3 { return r.Origin.Add(r.Dir.Scale(t)) }

// Distance — расстояние от точки до луча (до прямой, если точка позади).
func (r Ray) Distance(p Vec3) float64 {
	d := p.Sub(r.Origin)
	return d.Sub(r.Dir.Scale(d.Dot(r.Dir))).Norm()
}

// Ошибки триангуляции.
var (
	ErrTooFewRays = errors.New("geo: нужно не меньше двух лучей")
	ErrParallel   = errors.New("geo: лучи почти параллельны, точка не определена")
	ErrBehind     = errors.New("geo: точка лежит позади одного из постов")
)

// MinAngleDeg — меньший угол между лучами не даёт устойчивой засечки:
// ошибка по дальности растёт как 1/sin угла.
const MinAngleDeg = 1.0

// Fix — результат триангуляции.
type Fix struct {
	Point    Vec3
	Residual float64 // СКО расстояний от точки до лучей, м
}

// Triangulate находит точку, ближайшую ко всем лучам в смысле наименьших
// квадратов.
//
// Квадрат расстояния от точки p до прямой (o, d) равен |(I − ddᵀ)(p − o)|².
// Сумма по лучам минимальна, когда Σ(I − dᵢdᵢᵀ)·p = Σ(I − dᵢdᵢᵀ)·oᵢ —
// система 3×3, решаем по правилу Крамера.
func Triangulate(rays []Ray) (Fix, error) {
	if len(rays) < 2 {
		return Fix{}, ErrTooFewRays
	}
	if !spread(rays) {
		return Fix{}, ErrParallel
	}
	var a [3][3]float64
	var b [3]float64
	for _, r := range rays {
		d := [3]float64{r.Dir.E, r.Dir.N, r.Dir.U}
		o := [3]float64{r.Origin.E, r.Origin.N, r.Origin.U}
		for i := range 3 {
			for j := range 3 {
				m := -d[i] * d[j]
				if i == j {
					m++
				}
				a[i][j] += m
				b[i] += m * o[j]
			}
		}
	}
	x, ok := solve3(a, b)
	if !ok {
		return Fix{}, ErrParallel
	}
	p := Vec3{x[0], x[1], x[2]}
	var sum float64
	for _, r := range rays {
		if p.Sub(r.Origin).Dot(r.Dir) <= 0 {
			return Fix{}, ErrBehind
		}
		dist := r.Distance(p)
		sum += dist * dist
	}
	return Fix{Point: p, Residual: math.Sqrt(sum / float64(len(rays)))}, nil
}

// spread — есть ли пара лучей с углом между ними не меньше MinAngleDeg.
func spread(rays []Ray) bool {
	limit := math.Cos(rad(MinAngleDeg))
	for i := range rays {
		for j := i + 1; j < len(rays); j++ {
			if math.Abs(rays[i].Dir.Dot(rays[j].Dir)) < limit {
				return true
			}
		}
	}
	return false
}

// solve3 решает систему 3×3 правилом Крамера.
func solve3(a [3][3]float64, b [3]float64) ([3]float64, bool) {
	det := det3(a)
	if math.Abs(det) < 1e-12 {
		return [3]float64{}, false
	}
	var x [3]float64
	for col := range 3 {
		m := a
		for row := range 3 {
			m[row][col] = b[row]
		}
		x[col] = det3(m) / det
	}
	return x, true
}

func det3(m [3][3]float64) float64 {
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) -
		m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) +
		m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
}

func rad(d float64) float64 { return d * math.Pi / 180 }
func deg(r float64) float64 { return r * 180 / math.Pi }
