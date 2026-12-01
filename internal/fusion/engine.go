// Package fusion — связывание наблюдений разных постов в цели.
//
// Каждый пост видит цель только как направление (луч). Положение в
// пространстве получается, когда лучи двух и более постов почти
// пересекаются. Engine хранит последний луч каждого локального трека
// поста и на каждое наблюдение решает:
//
//  1. луч уже принадлежит цели — пересчитать её положение по свежим лучам
//     всех её постов;
//  2. луч проходит рядом с предсказанным положением известной цели —
//     присоединить его к ней;
//  3. луч почти пересекается со свежим лучом другого поста — это новая цель
//     (или присоединение к цели того луча).
//
// Жизненный цикл цели: tentative (засечек мало) → confirmed (тревога «новая
// цель») → lost (засечек нет дольше LostAfter, тревога «цель потеряна»).
// Вход в охраняемую зону — отдельная тревога, по одному разу на зону.
//
// Engine не делает ввода-вывода и не потокобезопасен: сервис вызывает его
// из одной горутины.
package fusion

import (
	"fmt"
	"math"
	"slices"
	"time"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/geo"
)

// Params — настройки связывания.
type Params struct {
	Window        time.Duration // луч старше этого не участвует в засечке
	PairGate      float64       // наибольшая невязка пары лучей новой цели, м
	JoinGate      float64       // наибольшее расстояние от луча до предсказания цели, м
	MaxResidual   float64       // засечка с большей невязкой отбрасывается, м
	MaxRange      float64       // цель дальше от поста не рассматривается, м
	MinAltitude   float64       // цель ниже (относительно начала системы) — ошибка, м
	ConfirmFixes  int           // засечек до подтверждения цели
	ConfirmAfter  time.Duration // и сколько времени цель должна сопровождаться
	LostAfter     time.Duration // без засечек дольше — цель потеряна
	HistoryPoints int           // точек трека в памяти
	MergeGate     float64       // две цели ближе этого (м) — одна и та же
}

// DefaultParams подобраны для постов в сотнях метров друг от друга и
// ошибки угла около 0.5°.
func DefaultParams() Params {
	return Params{
		Window:        600 * time.Millisecond,
		PairGate:      25,
		JoinGate:      60,
		MaxResidual:   40,
		MaxRange:      5000,
		MinAltitude:   -20,
		ConfirmFixes:  10,
		ConfirmAfter:  time.Second,
		LostAfter:     5 * time.Second,
		HistoryPoints: 300,
		MergeGate:     35,
	}
}

// Zone — охраняемая зона: круг на местности.
type Zone struct {
	Name   string
	Center geo.Vec3 // высота не учитывается
	Radius float64  // м
}

// Contains — точка внутри круга (по горизонтали).
func (z Zone) Contains(p geo.Vec3) bool {
	return math.Hypot(p.E-z.Center.E, p.N-z.Center.N) <= z.Radius
}

type sightKey struct {
	post  string
	local int64
}

// sight — последний луч локального трека поста.
type sight struct {
	key   sightKey
	ray   geo.Ray
	class pb.TargetClass
	at    time.Time
	track string // цель, к которой луч привязан
}

// Point — засечка цели.
type Point struct {
	At       time.Time
	Pos      geo.Vec3
	Residual float64
}

type track struct {
	id       string
	state    pb.TrackState
	members  map[string]int64 // пост → его локальный трек
	votes    map[pb.TargetClass]int
	points   []Point
	first    time.Time
	fixes    int
	alerted  map[string]bool // зоны, о входе в которые уже сообщили
	velocity geo.Vec3
}

// Update — результат обработки наблюдения.
type Update struct {
	Track  *pb.Track // цель, которой коснулось наблюдение (nil — ни одной)
	Point  *Point    // новая засечка (nil — положение не пересчитано)
	Alerts []*pb.Alert
}

// Engine — состояние связывания.
type Engine struct {
	p      Params
	frame  geo.Frame
	zones  []Zone
	sights map[sightKey]*sight
	tracks map[string]*track
	prefix string
	next   int
}

// NewEngine создаёт движок. frame задаёт перевод координат точек в
// широту и долготу; prefix делает идентификаторы целей уникальными между
// перезапусками.
func NewEngine(p Params, frame geo.Frame, zones []Zone, prefix string) *Engine {
	return &Engine{p: p, frame: frame, zones: zones, sights: map[sightKey]*sight{}, tracks: map[string]*track{}, prefix: prefix}
}

// Frame — локальная система координат движка.
func (e *Engine) Frame() geo.Frame { return e.frame }

// Observe обрабатывает наблюдение поста, стоящего в точке origin (ENU).
func (e *Engine) Observe(obs *pb.Observation, origin geo.Vec3) Update {
	at := time.UnixMilli(obs.GetTimeUnixMs())
	key := sightKey{obs.GetPostId(), obs.GetLocalTrackId()}
	s, ok := e.sights[key]
	if !ok {
		s = &sight{key: key}
		e.sights[key] = s
	}
	s.ray = geo.NewRay(origin, obs.GetAzimuthDeg(), obs.GetElevationDeg())
	s.class = obs.GetTargetClass()
	s.at = at

	t := e.tracks[s.track]
	if t == nil {
		s.track = ""
		t = e.join(s)
	}
	if t == nil {
		t = e.pair(s)
	}
	if t == nil {
		return Update{}
	}
	t.votes[s.class]++
	upd := Update{}
	if pt, ok := e.fix(t, at); ok {
		e.merge()
		if survivor := e.tracks[s.track]; survivor != nil {
			t = survivor // цель могла влиться в старшую
		}
		upd.Point = &pt
		upd.Alerts = e.advance(t, pt)
	}
	upd.Track = e.snapshot(t, false)
	return upd
}

// join ищет известную цель, рядом с предсказанием которой проходит луч.
func (e *Engine) join(s *sight) *track {
	var best *track
	bestDist := e.p.JoinGate
	for _, t := range e.sorted() {
		last := t.points[len(t.points)-1]
		dt := s.at.Sub(last.At).Seconds()
		pred := last.Pos.Add(t.velocity.Scale(dt))
		if pred.Sub(s.ray.Origin).Dot(s.ray.Dir) <= 0 {
			continue
		}
		d := s.ray.Distance(pred)
		if d >= bestDist {
			continue
		}
		// У поста уже есть свежий луч на эту цель от другого локального
		// трека. Если тот луч ближе к цели — пост видит два объекта, и s —
		// другой. Если s ближе — модуль зрения перезапустил трек цели.
		if other := e.freshOther(t, s); other != nil && other.ray.Distance(pred) <= d {
			continue
		}
		best, bestDist = t, d
	}
	if best != nil {
		e.link(best, s)
	}
	return best
}

// freshOther — свежий луч того же поста от другого локального трека,
// привязанный к цели (nil, если такого нет).
func (e *Engine) freshOther(t *track, s *sight) *sight {
	local, ok := t.members[s.key.post]
	if !ok || local == s.key.local {
		return nil
	}
	other := e.sights[sightKey{s.key.post, local}]
	if other == nil || s.at.Sub(other.at) > e.p.Window {
		return nil
	}
	return other
}

// pair ищет свежий луч другого поста, почти пересекающийся с s.
func (e *Engine) pair(s *sight) *track {
	var best *sight
	bestRes := e.p.PairGate
	for _, o := range e.sortedSights() {
		if o.key.post == s.key.post || absDur(s.at.Sub(o.at)) > e.p.Window {
			continue
		}
		if t := e.tracks[o.track]; t != nil {
			if e.freshOther(t, s) != nil {
				continue
			}
		}
		fix, err := geo.Triangulate([]geo.Ray{s.ray, o.ray})
		if err != nil || !e.plausible(fix.Point, s.ray, o.ray) {
			continue
		}
		if fix.Residual < bestRes {
			best, bestRes = o, fix.Residual
		}
	}
	if best == nil {
		return nil
	}
	t := e.tracks[best.track]
	if t == nil {
		e.next++
		t = &track{
			id:      fmt.Sprintf("%s-%d", e.prefix, e.next),
			state:   pb.TrackState_TRACK_STATE_TENTATIVE,
			members: map[string]int64{},
			votes:   map[pb.TargetClass]int{},
			first:   s.at,
			alerted: map[string]bool{},
		}
		e.tracks[t.id] = t
		e.link(t, best)
		t.votes[best.class]++
	}
	e.link(t, s)
	return t
}

// link привязывает луч к цели; прежний луч того же поста отвязывается.
func (e *Engine) link(t *track, s *sight) {
	if old, ok := t.members[s.key.post]; ok && old != s.key.local {
		if o := e.sights[sightKey{s.key.post, old}]; o != nil && o.track == t.id {
			o.track = ""
		}
	}
	t.members[s.key.post] = s.key.local
	s.track = t.id
}

// plausible — точка перед постами, в пределах дальности и не под землёй.
func (e *Engine) plausible(p geo.Vec3, rays ...geo.Ray) bool {
	if p.U < e.p.MinAltitude {
		return false
	}
	for _, r := range rays {
		if p.Sub(r.Origin).Norm() > e.p.MaxRange {
			return false
		}
	}
	return true
}

// fix пересчитывает положение цели по свежим лучам её постов.
func (e *Engine) fix(t *track, at time.Time) (Point, bool) {
	var rays []geo.Ray
	posts := make([]string, 0, len(t.members))
	for post := range t.members {
		posts = append(posts, post)
	}
	slices.Sort(posts)
	for _, post := range posts {
		s := e.sights[sightKey{post, t.members[post]}]
		if s != nil && absDur(at.Sub(s.at)) <= e.p.Window {
			rays = append(rays, s.ray)
		}
	}
	if len(rays) < 2 {
		return Point{}, false
	}
	f, err := geo.Triangulate(rays)
	if err != nil || f.Residual > e.p.MaxResidual || !e.plausible(f.Point, rays...) {
		return Point{}, false
	}
	pt := Point{At: at, Pos: f.Point, Residual: f.Residual}
	t.velocity = e.velocity(t, pt)
	t.points = append(t.points, pt)
	if len(t.points) > e.p.HistoryPoints {
		t.points = t.points[len(t.points)-e.p.HistoryPoints:]
	}
	t.fixes++
	return pt, true
}

// velocity — скорость как наклон прямой, проведённой методом наименьших
// квадратов через засечки последних двух секунд. Посты снимают кадры не
// одновременно, поэтому соседние засечки слегка скачут; регрессия по многим
// точкам сглаживает это лучше, чем разность двух точек.
func (e *Engine) velocity(t *track, pt Point) geo.Vec3 {
	var ts []float64
	var ps []geo.Vec3
	for _, old := range t.points {
		if dt := pt.At.Sub(old.At).Seconds(); dt <= 2.0 {
			ts = append(ts, -dt)
			ps = append(ps, old.Pos)
		}
	}
	ts = append(ts, 0)
	ps = append(ps, pt.Pos)
	if ts[0] > -0.2 {
		return t.velocity // слишком короткий отрезок времени
	}
	var meanT float64
	var meanP geo.Vec3
	for i := range ts {
		meanT += ts[i]
		meanP = meanP.Add(ps[i])
	}
	n := float64(len(ts))
	meanT /= n
	meanP = meanP.Scale(1 / n)
	var num geo.Vec3
	var den float64
	for i := range ts {
		dt := ts[i] - meanT
		num = num.Add(ps[i].Sub(meanP).Scale(dt))
		den += dt * dt
	}
	return num.Scale(1 / den)
}

// advance обновляет состояние цели после засечки и возвращает тревоги.
func (e *Engine) advance(t *track, pt Point) []*pb.Alert {
	var alerts []*pb.Alert
	if t.state == pb.TrackState_TRACK_STATE_TENTATIVE && t.fixes >= e.p.ConfirmFixes &&
		pt.At.Sub(t.points[0].At) >= e.p.ConfirmAfter {
		t.state = pb.TrackState_TRACK_STATE_CONFIRMED
		alerts = append(alerts, e.alert(t, pb.AlertKind_ALERT_KIND_NEW_TARGET, "", pt,
			fmt.Sprintf("новая цель: %s", className(t.class()))))
	}
	if t.state != pb.TrackState_TRACK_STATE_CONFIRMED {
		return alerts
	}
	for _, z := range e.zones {
		if !t.alerted[z.Name] && z.Contains(pt.Pos) {
			t.alerted[z.Name] = true
			alerts = append(alerts, e.alert(t, pb.AlertKind_ALERT_KIND_ZONE_ENTRY, z.Name, pt,
				fmt.Sprintf("%s в зоне «%s»", className(t.class()), z.Name)))
		}
	}
	return alerts
}

// Tick отмечает потерянными цели без засечек дольше LostAfter и удаляет
// их из активных. Неподтверждённые цели удаляются молча.
func (e *Engine) Tick(now time.Time) ([]*pb.Track, []*pb.Alert) {
	e.merge()
	var lost []*pb.Track
	var alerts []*pb.Alert
	for _, t := range e.sorted() {
		last := t.points[len(t.points)-1]
		if now.Sub(last.At) <= e.p.LostAfter {
			continue
		}
		e.drop(t)
		if t.state != pb.TrackState_TRACK_STATE_CONFIRMED {
			continue
		}
		t.state = pb.TrackState_TRACK_STATE_LOST
		lost = append(lost, e.snapshot(t, false))
		alerts = append(alerts, e.alert(t, pb.AlertKind_ALERT_KIND_TARGET_LOST, "", last, "цель потеряна"))
	}
	// Цели без единой засечки (только что созданные парой) и старые лучи.
	for id, t := range e.tracks {
		if len(t.points) == 0 && now.Sub(t.first) > e.p.LostAfter {
			e.drop(t)
			delete(e.tracks, id)
		}
	}
	for k, s := range e.sights {
		if s.track == "" && now.Sub(s.at) > e.p.LostAfter {
			delete(e.sights, k)
		}
	}
	return lost, alerts
}

// merge сливает дубли. Когда модуль зрения поста теряет цель и заводит
// новый локальный трек, пока старый луч ещё свежий, пара новых лучей может
// дать вторую цель в той же точке. Цели, чьи последние засечки почти
// одновременны и ближе MergeGate, — одна цель: младшая вливается в
// старшую, её посты и голоса переходят к старшей.
func (e *Engine) merge() {
	tracks := e.sorted()
	for i, a := range tracks {
		if e.tracks[a.id] == nil {
			continue
		}
		for _, b := range tracks[i+1:] {
			if e.tracks[b.id] == nil {
				continue
			}
			pa, pb := a.points[len(a.points)-1], b.points[len(b.points)-1]
			if absDur(pa.At.Sub(pb.At)) > e.p.Window || pa.Pos.Sub(pb.Pos).Norm() > e.p.MergeGate {
				continue
			}
			older, younger := a, b
			if b.first.Before(a.first) || (b.first.Equal(a.first) && b.fixes > a.fixes) {
				older, younger = b, a
			}
			e.absorb(older, younger)
			if older != a {
				break // a влита в b, дальше сравнивать нечего
			}
		}
	}
}

// absorb переносит посты, голоса и подтверждение младшей цели в старшую.
func (e *Engine) absorb(older, younger *track) {
	posts := make([]string, 0, len(younger.members))
	for post := range younger.members {
		posts = append(posts, post)
	}
	slices.Sort(posts)
	for _, post := range posts {
		s := e.sights[sightKey{post, younger.members[post]}]
		if s == nil {
			continue
		}
		cur := e.sights[sightKey{post, older.members[post]}]
		if _, has := older.members[post]; !has || cur == nil || s.at.After(cur.at) {
			e.link(older, s) // более свежий луч поста
		} else {
			s.track = ""
		}
	}
	for c, n := range younger.votes {
		older.votes[c] += n
	}
	older.fixes += younger.fixes
	if younger.state == pb.TrackState_TRACK_STATE_CONFIRMED {
		older.state = pb.TrackState_TRACK_STATE_CONFIRMED
	}
	for z := range younger.alerted {
		older.alerted[z] = true
	}
	if last := younger.points[len(younger.points)-1]; last.At.After(older.points[len(older.points)-1].At) {
		older.points = append(older.points, last)
	}
	delete(e.tracks, younger.id)
}

func (e *Engine) drop(t *track) {
	delete(e.tracks, t.id)
	for post, local := range t.members {
		if s := e.sights[sightKey{post, local}]; s != nil && s.track == t.id {
			s.track = ""
		}
	}
}

// Active — активные цели (с хотя бы одной засечкой) по возрастанию id.
func (e *Engine) Active() []*pb.Track {
	var out []*pb.Track
	for _, t := range e.sorted() {
		out = append(out, e.snapshot(t, false))
	}
	return out
}

// Get — цель с историей точек из памяти.
func (e *Engine) Get(id string) (*pb.Track, bool) {
	t, ok := e.tracks[id]
	if !ok || len(t.points) == 0 {
		return nil, false
	}
	return e.snapshot(t, true), true
}

// sorted — цели с засечками в детерминированном порядке.
func (e *Engine) sorted() []*track {
	out := make([]*track, 0, len(e.tracks))
	for _, t := range e.tracks {
		if len(t.points) > 0 {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b *track) int { return cmpString(a.id, b.id) })
	return out
}

func (e *Engine) sortedSights() []*sight {
	out := make([]*sight, 0, len(e.sights))
	for _, s := range e.sights {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *sight) int {
		if c := cmpString(a.key.post, b.key.post); c != 0 {
			return c
		}
		return int(a.key.local - b.key.local)
	})
	return out
}

// class — тип цели по большинству голосов постов; при равенстве — unknown.
func (t *track) class() pb.TargetClass {
	drone := t.votes[pb.TargetClass_TARGET_CLASS_DRONE]
	bird := t.votes[pb.TargetClass_TARGET_CLASS_BIRD]
	switch {
	case drone > bird:
		return pb.TargetClass_TARGET_CLASS_DRONE
	case bird > drone:
		return pb.TargetClass_TARGET_CLASS_BIRD
	}
	return pb.TargetClass_TARGET_CLASS_UNKNOWN
}

// TrackPoint переводит засечку в географические координаты.
func (e *Engine) TrackPoint(pt Point) *pb.TrackPoint {
	ll := e.frame.ToLatLon(pt.Pos)
	return &pb.TrackPoint{TimeUnixMs: pt.At.UnixMilli(), Latitude: ll.Lat, Longitude: ll.Lon, AltitudeM: ll.Alt, ResidualM: pt.Residual}
}

func (e *Engine) snapshot(t *track, withPoints bool) *pb.Track {
	out := &pb.Track{
		Id:              t.id,
		State:           t.state,
		TargetClass:     t.class(),
		SpeedMps:        t.velocity.Norm(),
		FirstSeenUnixMs: t.first.UnixMilli(),
	}
	// Посты, которые видят цель сейчас: их луч не старше двух секунд от
	// последней засечки. Выключенный пост из списка уходит.
	for post, local := range t.members {
		s := e.sights[sightKey{post, local}]
		if s != nil && len(t.points) > 0 && t.points[len(t.points)-1].At.Sub(s.at) <= 2*time.Second {
			out.PostIds = append(out.PostIds, post)
		}
	}
	slices.Sort(out.PostIds)
	if n := len(t.points); n > 0 {
		out.Last = e.TrackPoint(t.points[n-1])
	}
	if withPoints {
		for _, pt := range t.points {
			out.Points = append(out.Points, e.TrackPoint(pt))
		}
	}
	return out
}

func (e *Engine) alert(t *track, kind pb.AlertKind, zone string, pt Point, msg string) *pb.Alert {
	id := fmt.Sprintf("%s/%s", t.id, kind.String())
	if zone != "" {
		id += "/" + zone
	}
	return &pb.Alert{
		Id:          id,
		Kind:        kind,
		TrackId:     t.id,
		TimeUnixMs:  pt.At.UnixMilli(),
		Position:    e.TrackPoint(pt),
		TargetClass: t.class(),
		Zone:        zone,
		Message:     msg,
	}
}

func className(c pb.TargetClass) string {
	switch c {
	case pb.TargetClass_TARGET_CLASS_DRONE:
		return "дрон"
	case pb.TargetClass_TARGET_CLASS_BIRD:
		return "птица"
	}
	return "неизвестная цель"
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
