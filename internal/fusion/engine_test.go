package fusion

import (
	"math"
	"testing"
	"time"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/geo"
)

var (
	t0    = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	frame = geo.Frame{Origin: geo.LatLon{Lat: 56.67, Lon: 12.86}}
	posts = map[string]geo.Vec3{
		"p1": {E: 0, N: 0, U: 0},
		"p2": {E: 800, N: 0, U: 5},
		"p3": {E: 400, N: -500, U: 2},
	}
)

// sees — наблюдение, которое пост сделал бы, глядя на точку.
func sees(post string, local int64, target geo.Vec3, at time.Time, class pb.TargetClass) *pb.Observation {
	az, el := geo.Bearing(target.Sub(posts[post]))
	return &pb.Observation{PostId: post, LocalTrackId: local, AzimuthDeg: az, ElevationDeg: el,
		TimeUnixMs: at.UnixMilli(), TargetClass: class}
}

// flight — цель летит прямо со скоростью v (м/с) от start.
func flight(start, v geo.Vec3, at time.Time) geo.Vec3 {
	return start.Add(v.Scale(at.Sub(t0).Seconds()))
}

func kinds(alerts []*pb.Alert) []pb.AlertKind {
	var out []pb.AlertKind
	for _, a := range alerts {
		out = append(out, a.Kind)
	}
	return out
}

func newEngine(zones ...Zone) *Engine { return NewEngine(DefaultParams(), frame, zones, "trk") }

func TestSingleTargetThreePosts(t *testing.T) {
	zone := Zone{Name: "склад", Center: geo.Vec3{E: 260, N: 515}, Radius: 20}
	e := newEngine(zone)
	start, v := geo.Vec3{E: 200, N: 500, U: 120}, geo.Vec3{E: 15, N: 3, U: 0}

	var alerts []*pb.Alert
	var last Update
	for i := range 50 { // 5 секунд по 10 кадров в секунду
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		target := flight(start, v, at)
		for _, post := range []string{"p1", "p2", "p3"} {
			u := e.Observe(sees(post, 7, target, at, pb.TargetClass_TARGET_CLASS_DRONE), posts[post])
			alerts = append(alerts, u.Alerts...)
			if u.Track != nil {
				last = u
			}
		}
	}
	active := e.Active()
	if len(active) != 1 {
		t.Fatalf("целей %d, ждали 1", len(active))
	}
	tr := active[0]
	if tr.State != pb.TrackState_TRACK_STATE_CONFIRMED || tr.TargetClass != pb.TargetClass_TARGET_CLASS_DRONE {
		t.Fatalf("цель %v", tr)
	}
	if len(tr.PostIds) != 3 {
		t.Fatalf("посты %v", tr.PostIds)
	}
	if math.Abs(tr.SpeedMps-v.Norm()) > 0.5 {
		t.Fatalf("скорость %.2f, ждали %.2f", tr.SpeedMps, v.Norm())
	}
	want := flight(start, v, t0.Add(4900*time.Millisecond))
	if got := frame.ToENU(geo.LatLon{Lat: tr.Last.Latitude, Lon: tr.Last.Longitude, Alt: tr.Last.AltitudeM}); got.Sub(want).Norm() > 1 {
		t.Fatalf("положение %v, ждали %v", got, want)
	}
	if last.Point == nil {
		t.Fatal("последнее наблюдение не дало засечки")
	}
	// Тревоги: новая цель, затем вход в зону (около 2.7 с полёта).
	got := kinds(alerts)
	if len(got) != 2 || got[0] != pb.AlertKind_ALERT_KIND_NEW_TARGET || got[1] != pb.AlertKind_ALERT_KIND_ZONE_ENTRY {
		t.Fatalf("тревоги %v", got)
	}
	if alerts[1].Zone != "склад" || alerts[1].Id != tr.Id+"/ALERT_KIND_ZONE_ENTRY/склад" {
		t.Fatalf("зона: %v", alerts[1])
	}

	full, ok := e.Get(tr.Id)
	if !ok || len(full.Points) != 50*3-1 {
		// Первое наблюдение p1 — без пары, со второго (p2) засечка на каждое.
		t.Fatalf("точек %d", len(full.Points))
	}
	if _, ok := e.Get("нет"); ok {
		t.Fatal("несуществующая цель")
	}

	// Тишина: через LostAfter цель потеряна.
	lost, lostAlerts := e.Tick(t0.Add(5*time.Second + DefaultParams().LostAfter + time.Second))
	if len(lost) != 1 || lost[0].State != pb.TrackState_TRACK_STATE_LOST || len(lostAlerts) != 1 ||
		lostAlerts[0].Kind != pb.AlertKind_ALERT_KIND_TARGET_LOST {
		t.Fatalf("потеря: %v %v", lost, lostAlerts)
	}
	if len(e.Active()) != 0 {
		t.Fatal("потерянная цель осталась активной")
	}
}

func TestTwoTargetsStaySeparate(t *testing.T) {
	e := newEngine()
	a0, av := geo.Vec3{E: 100, N: 700, U: 80}, geo.Vec3{E: 10}
	b0, bv := geo.Vec3{E: 700, N: 300, U: 150}, geo.Vec3{N: 8}
	for i := range 30 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		for _, post := range []string{"p1", "p2", "p3"} {
			e.Observe(sees(post, 1, flight(a0, av, at), at, pb.TargetClass_TARGET_CLASS_DRONE), posts[post])
			e.Observe(sees(post, 2, flight(b0, bv, at), at, pb.TargetClass_TARGET_CLASS_BIRD), posts[post])
		}
	}
	active := e.Active()
	if len(active) != 2 {
		t.Fatalf("целей %d, ждали 2", len(active))
	}
	classes := map[pb.TargetClass]int{}
	for _, tr := range active {
		classes[tr.TargetClass]++
		if len(tr.PostIds) != 3 {
			t.Fatalf("цель %s видна постами %v", tr.Id, tr.PostIds)
		}
	}
	if classes[pb.TargetClass_TARGET_CLASS_DRONE] != 1 || classes[pb.TargetClass_TARGET_CLASS_BIRD] != 1 {
		t.Fatalf("типы %v", classes)
	}
}

func TestLocalTrackRestartJoinsExistingTarget(t *testing.T) {
	e := newEngine()
	start, v := geo.Vec3{E: 300, N: 600, U: 100}, geo.Vec3{E: 5}
	for i := range 20 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		// Модуль зрения p2 на середине теряет трек и начинает новый (id 9).
		local := int64(1)
		if i >= 10 {
			local = 9
		}
		e.Observe(sees("p1", 1, flight(start, v, at), at, pb.TargetClass_TARGET_CLASS_UNKNOWN), posts["p1"])
		e.Observe(sees("p2", local, flight(start, v, at), at, pb.TargetClass_TARGET_CLASS_UNKNOWN), posts["p2"])
	}
	active := e.Active()
	if len(active) != 1 {
		t.Fatalf("целей %d: перезапуск локального трека создал новую цель", len(active))
	}
	if active[0].TargetClass != pb.TargetClass_TARGET_CLASS_UNKNOWN {
		t.Fatal("класс без голосов — unknown")
	}
}

func TestSinglePostGivesNoTarget(t *testing.T) {
	e := newEngine()
	for i := range 10 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		if u := e.Observe(sees("p1", 1, geo.Vec3{N: 500, U: 100}, at, 0), posts["p1"]); u.Track != nil {
			t.Fatal("один пост не даёт положения")
		}
	}
	// Старые непривязанные лучи забываются.
	e.Tick(t0.Add(time.Minute))
	if len(e.sights) != 0 {
		t.Fatalf("лучей %d", len(e.sights))
	}
}

func TestImplausibleIntersectionsRejected(t *testing.T) {
	cases := []struct {
		name   string
		target geo.Vec3
	}{
		{"под землёй", geo.Vec3{E: 400, N: 500, U: -200}},
		{"слишком далеко", geo.Vec3{E: 400, N: 9000, U: 300}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEngine()
			e.Observe(sees("p1", 1, c.target, t0, 0), posts["p1"])
			if u := e.Observe(sees("p2", 1, c.target, t0, 0), posts["p2"]); u.Track != nil {
				t.Fatalf("цель создана: %v", u.Track)
			}
		})
	}
}

func TestStaleRaysDoNotPair(t *testing.T) {
	e := newEngine()
	target := geo.Vec3{E: 400, N: 500, U: 100}
	e.Observe(sees("p1", 1, target, t0, 0), posts["p1"])
	if u := e.Observe(sees("p2", 1, target, t0.Add(3*time.Second), 0), posts["p2"]); u.Track != nil {
		t.Fatal("лучи с разницей 3 с связаны")
	}
}

func TestTentativeTrackDroppedSilently(t *testing.T) {
	e := newEngine()
	target := geo.Vec3{E: 400, N: 500, U: 100}
	e.Observe(sees("p1", 1, target, t0, 0), posts["p1"])
	u := e.Observe(sees("p2", 1, target, t0, 0), posts["p2"])
	if u.Track == nil || u.Track.State != pb.TrackState_TRACK_STATE_TENTATIVE {
		t.Fatalf("%v", u.Track)
	}
	lost, alerts := e.Tick(t0.Add(time.Minute))
	if len(lost) != 0 || len(alerts) != 0 || len(e.tracks) != 0 {
		t.Fatalf("неподтверждённая цель: %v %v", lost, alerts)
	}
}

func TestPairedTrackWithoutFixExpires(t *testing.T) {
	p := DefaultParams()
	p.MaxResidual = -1 // засечки всегда отбрасываются
	e := NewEngine(p, frame, nil, "x")
	target := geo.Vec3{E: 400, N: 500, U: 100}
	e.Observe(sees("p1", 1, target, t0, 0), posts["p1"])
	if u := e.Observe(sees("p2", 1, target, t0, 0), posts["p2"]); u.Point != nil {
		t.Fatal("засечка не должна пройти")
	}
	if len(e.tracks) != 1 || len(e.Active()) != 0 {
		t.Fatal("цель без засечек не активна")
	}
	e.Tick(t0.Add(time.Minute))
	if len(e.tracks) != 0 {
		t.Fatal("цель без засечек не удалена")
	}
}

func TestHistoryIsBounded(t *testing.T) {
	p := DefaultParams()
	p.HistoryPoints = 5
	e := NewEngine(p, frame, nil, "h")
	for i := range 20 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		target := geo.Vec3{E: 400, N: 500, U: 100}
		e.Observe(sees("p1", 1, target, at, 0), posts["p1"])
		e.Observe(sees("p2", 1, target, at, 0), posts["p2"])
	}
	tr, _ := e.Get("h-1")
	if len(tr.Points) != 5 {
		t.Fatalf("точек %d", len(tr.Points))
	}
	if e.Frame() != frame {
		t.Fatal("Frame")
	}
}

func TestSamePostSeesTwoTargetsSeparately(t *testing.T) {
	// p1 видит две близкие цели двумя локальными треками: второй луч p1 не
	// должен присоединиться к первой цели.
	e := newEngine()
	a := geo.Vec3{E: 400, N: 500, U: 100}
	b := geo.Vec3{E: 420, N: 500, U: 100}
	for i := range 10 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		e.Observe(sees("p1", 1, a, at, 0), posts["p1"])
		e.Observe(sees("p2", 1, a, at, 0), posts["p2"])
		e.Observe(sees("p1", 2, b, at, 0), posts["p1"])
	}
	for _, tr := range e.Active() {
		if len(tr.PostIds) != 2 {
			t.Fatalf("%v", tr.PostIds)
		}
	}
	if e.tracks["trk-1"].members["p1"] != 1 {
		t.Fatal("луч второй цели перехватил первую")
	}
}

func TestClassNames(t *testing.T) {
	if className(pb.TargetClass_TARGET_CLASS_DRONE) != "дрон" || className(pb.TargetClass_TARGET_CLASS_BIRD) != "птица" ||
		className(0) != "неизвестная цель" {
		t.Fatal("className")
	}
	if absDur(-time.Second) != time.Second || cmpString("b", "a") != 1 {
		t.Fatal("helpers")
	}
	if !(Zone{Radius: 10}).Contains(geo.Vec3{E: 6, N: 8, U: 1000}) {
		t.Fatal("высота не должна влиять на зону")
	}
}

// restartAll — все посты одновременно перезапускают локальные треки цели.
func restartAll(e *Engine) {
	start, v := geo.Vec3{E: 300, N: 500, U: 80}, geo.Vec3{E: 6}
	at := t0
	for _, local := range []int64{1, 2} {
		for range 12 {
			for _, post := range []string{"p1", "p2", "p3"} {
				e.Observe(sees(post, local, flight(start, v, at), at, pb.TargetClass_TARGET_CLASS_BIRD), posts[post])
			}
			at = at.Add(100 * time.Millisecond)
		}
	}
}

func TestRestartedLocalTracksJoinTarget(t *testing.T) {
	e := newEngine()
	restartAll(e)
	active := e.Active()
	if len(active) != 1 || active[0].Id != "trk-1" || len(active[0].PostIds) != 3 {
		t.Fatalf("после перезапуска локальных треков: %v", active)
	}
	if active[0].State != pb.TrackState_TRACK_STATE_CONFIRMED || active[0].TargetClass != pb.TargetClass_TARGET_CLASS_BIRD {
		t.Fatalf("цель %v", active[0])
	}
}

func TestDuplicateTracksMerge(t *testing.T) {
	// Без присоединения к предсказанию новые лучи образуют вторую цель в той
	// же точке — слияние сразу вливает её в старшую.
	p := DefaultParams()
	p.JoinGate = 0
	e := NewEngine(p, frame, nil, "trk")
	restartAll(e)
	active := e.Active()
	if len(active) != 1 || active[0].Id != "trk-1" || active[0].State != pb.TrackState_TRACK_STATE_CONFIRMED {
		t.Fatalf("после слияния: %v", active)
	}
	if len(active[0].PostIds) != 3 || active[0].TargetClass != pb.TargetClass_TARGET_CLASS_BIRD {
		t.Fatalf("посты и голоса не перенесены: %v", active[0])
	}
	if e.next < 2 {
		t.Fatal("дубль не создавался — тест ничего не проверил")
	}
}

func TestFarTracksNotMerged(t *testing.T) {
	e := newEngine()
	for i := range 10 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		for _, post := range []string{"p1", "p2", "p3"} {
			e.Observe(sees(post, 1, geo.Vec3{E: 200, N: 600, U: 80}, at, 0), posts[post])
			e.Observe(sees(post, 2, geo.Vec3{E: 500, N: 300, U: 120}, at, 0), posts[post])
		}
	}
	e.Tick(t0.Add(time.Second))
	if len(e.Active()) != 2 {
		t.Fatal("далёкие цели слиты")
	}
}

func TestPostIdsOnlyCurrentlySeeing(t *testing.T) {
	e := newEngine()
	target := geo.Vec3{E: 400, N: 500, U: 100}
	for i := range 40 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		posts3 := []string{"p1", "p2", "p3"}
		if i >= 10 {
			posts3 = posts3[1:] // p1 выключили через секунду
		}
		for _, p := range posts3 {
			e.Observe(sees(p, 1, target, at, 0), posts[p])
		}
	}
	got := e.Active()[0].PostIds
	if len(got) != 2 || got[0] != "p2" {
		t.Fatalf("посты %v: выключенный p1 остался", got)
	}
}
