package geo

import (
	"errors"
	"math"
	"testing"
)

const eps = 1e-6

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func nearVec(a, b Vec3, tol float64) bool { return a.Sub(b).Norm() <= tol }

func TestVectorOps(t *testing.T) {
	a, b := Vec3{1, 2, 3}, Vec3{4, 5, 6}
	if got := a.Add(b); got != (Vec3{5, 7, 9}) {
		t.Fatalf("Add = %v", got)
	}
	if got := b.Sub(a); got != (Vec3{3, 3, 3}) {
		t.Fatalf("Sub = %v", got)
	}
	if got := a.Scale(2); got != (Vec3{2, 4, 6}) {
		t.Fatalf("Scale = %v", got)
	}
	if got := a.Dot(b); got != 32 {
		t.Fatalf("Dot = %v", got)
	}
	if got := (Vec3{3, 4, 0}).Norm(); got != 5 {
		t.Fatalf("Norm = %v", got)
	}
}

func TestFrameRoundTrip(t *testing.T) {
	f := Frame{Origin: LatLon{Lat: 56.67, Lon: 12.86, Alt: 20}}
	cases := []struct {
		name string
		p    LatLon
		want Vec3
	}{
		{"начало", LatLon{56.67, 12.86, 20}, Vec3{}},
		{"на север 1 км", LatLon{56.67 + 1000/EarthRadius*180/math.Pi, 12.86, 20}, Vec3{0, 1000, 0}},
		{"выше на 100 м", LatLon{56.67, 12.86, 120}, Vec3{0, 0, 100}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := f.ToENU(c.p)
			if !nearVec(got, c.want, 1e-6) {
				t.Fatalf("ToENU = %v, want %v", got, c.want)
			}
			back := f.ToLatLon(got)
			if !near(back.Lat, c.p.Lat, 1e-9) || !near(back.Lon, c.p.Lon, 1e-9) || !near(back.Alt, c.p.Alt, 1e-9) {
				t.Fatalf("ToLatLon = %v, want %v", back, c.p)
			}
		})
	}
	// На восток градус долготы короче в cos(широты) раз.
	east := f.ToENU(LatLon{56.67, 12.87, 20})
	want := 0.01 * math.Pi / 180 * EarthRadius * math.Cos(56.67*math.Pi/180)
	if !near(east.E, want, 1e-6) {
		t.Fatalf("east = %v, want %v", east.E, want)
	}
}

func TestDirectionAndBearing(t *testing.T) {
	cases := []struct {
		az, el float64
		want   Vec3
	}{
		{0, 0, Vec3{0, 1, 0}},
		{90, 0, Vec3{1, 0, 0}},
		{180, 0, Vec3{0, -1, 0}},
		{270, 0, Vec3{-1, 0, 0}},
		{0, 90, Vec3{0, 0, 1}},
		{45, 30, Vec3{math.Cos(math.Pi/6) * math.Sqrt2 / 2, math.Cos(math.Pi/6) * math.Sqrt2 / 2, 0.5}},
	}
	for _, c := range cases {
		got := Direction(c.az, c.el)
		if !nearVec(got, c.want, eps) {
			t.Errorf("Direction(%v, %v) = %v, want %v", c.az, c.el, got, c.want)
		}
		if !near(got.Norm(), 1, eps) {
			t.Errorf("не единичный: %v", got.Norm())
		}
		if c.el == 90 {
			continue // в зените азимут не определён
		}
		az, el := Bearing(got)
		if !near(az, c.az, eps) || !near(el, c.el, eps) {
			t.Errorf("Bearing = (%v, %v), want (%v, %v)", az, el, c.az, c.el)
		}
	}
}

func TestRay(t *testing.T) {
	r := NewRay(Vec3{0, 0, 10}, 90, 0)
	if got := r.At(5); !nearVec(got, Vec3{5, 0, 10}, eps) {
		t.Fatalf("At = %v", got)
	}
	if got := r.Distance(Vec3{100, 3, 14}); !near(got, 5, eps) {
		t.Fatalf("Distance = %v", got)
	}
}

// bearingTo — азимут и угол места с поста на точку: так их видел бы пост.
func bearingTo(from, to Vec3) (float64, float64) { return Bearing(to.Sub(from)) }

func TestTriangulate(t *testing.T) {
	target := Vec3{300, 800, 120}
	posts := []Vec3{{0, 0, 0}, {1000, 0, 5}, {500, -400, 2}, {-200, 900, 0}}
	rays := func(ps []Vec3, noise float64) []Ray {
		out := make([]Ray, 0, len(ps))
		for i, p := range ps {
			az, el := bearingTo(p, target)
			// Чередуем знак шума, чтобы лучи не сходились в точку.
			sign := float64(1 - 2*(i%2))
			out = append(out, NewRay(p, az+sign*noise, el-sign*noise))
		}
		return out
	}

	cases := []struct {
		name   string
		rays   []Ray
		tol    float64
		maxRes float64
	}{
		{"два поста точно", rays(posts[:2], 0), 1e-6, 1e-6},
		{"четыре поста точно", rays(posts, 0), 1e-6, 1e-6},
		{"четыре поста, шум 0.2°", rays(posts, 0.2), 10, 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fix, err := Triangulate(c.rays)
			if err != nil {
				t.Fatal(err)
			}
			if !nearVec(fix.Point, target, c.tol) {
				t.Fatalf("точка %v, ждали %v", fix.Point, target)
			}
			if fix.Residual > c.maxRes {
				t.Fatalf("невязка %v", fix.Residual)
			}
		})
	}
}

func TestTriangulateDegenerate(t *testing.T) {
	cases := []struct {
		name string
		rays []Ray
		want error
	}{
		{"один луч", []Ray{NewRay(Vec3{}, 0, 10)}, ErrTooFewRays},
		{"параллельные", []Ray{NewRay(Vec3{}, 0, 10), NewRay(Vec3{100, 0, 0}, 0, 10)}, ErrParallel},
		{"почти параллельные", []Ray{NewRay(Vec3{}, 0, 10), NewRay(Vec3{100, 0, 0}, 0.5, 10)}, ErrParallel},
		{"встречные", []Ray{NewRay(Vec3{}, 0, 0), NewRay(Vec3{0, 100, 0}, 180, 0)}, ErrParallel},
		{"сходятся спереди", []Ray{NewRay(Vec3{}, 45, 0), NewRay(Vec3{100, 0, 0}, 315, 0)}, nil},
		{"расходятся", []Ray{NewRay(Vec3{}, 225, 0), NewRay(Vec3{100, 0, 0}, 135, 0)}, ErrBehind},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Triangulate(c.rays)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestSolve3Singular(t *testing.T) {
	if _, ok := solve3([3][3]float64{{1, 2, 3}, {2, 4, 6}, {0, 0, 1}}, [3]float64{1, 2, 3}); ok {
		t.Fatal("вырожденная матрица решена")
	}
}
