package fusion

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"testing"
	"time"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/geo"
)

// TestReplay прогоняет записанные наблюдения постов через движок и
// печатает сводку по целям. Для отладки связывания:
//
//	SKYPOST_REPLAY=obs.json SKYPOST_POSTS=deploy/posts.json go test -run Replay -v ./internal/fusion
func TestReplay(t *testing.T) {
	obsPath, postsPath := os.Getenv("SKYPOST_REPLAY"), os.Getenv("SKYPOST_POSTS")
	if obsPath == "" || postsPath == "" {
		t.Skip("SKYPOST_REPLAY и SKYPOST_POSTS не заданы")
	}
	var raw []struct {
		Post  string  `json:"post"`
		T     float64 `json:"t"`
		Track int64   `json:"track"`
		Az    float64 `json:"az"`
		El    float64 `json:"el"`
		Label string  `json:"label"`
	}
	var postList []struct {
		ID        string  `json:"id"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		AltitudeM float64 `json:"altitudeM"`
	}
	read := func(path string, v any) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatal(err)
		}
	}
	read(obsPath, &raw)
	read(postsPath, &postList)
	f := geo.Frame{Origin: geo.LatLon{Lat: 56.67, Lon: 12.86}}
	origins := map[string]geo.Vec3{}
	for _, p := range postList {
		origins[p.ID] = f.ToENU(geo.LatLon{Lat: p.Latitude, Lon: p.Longitude, Alt: p.AltitudeM})
	}
	sort.SliceStable(raw, func(i, j int) bool { return raw[i].T < raw[j].T })
	classes := map[string]pb.TargetClass{"drone": pb.TargetClass_TARGET_CLASS_DRONE, "bird": pb.TargetClass_TARGET_CLASS_BIRD}
	e := NewEngine(DefaultParams(), f, nil, "r")
	type summary struct {
		first, last float64
		fixes       int
		pos         []geo.Vec3
		posts       map[string]bool
	}
	seen := map[string]*summary{}
	var alerts []string
	lastTick := 0.0
	for _, o := range raw {
		at := t0.Add(time.Duration(o.T * float64(time.Second)))
		u := e.Observe(&pb.Observation{PostId: o.Post, LocalTrackId: o.Track, AzimuthDeg: o.Az, ElevationDeg: o.El,
			TimeUnixMs: at.UnixMilli(), TargetClass: classes[o.Label]}, origins[o.Post])
		for _, a := range u.Alerts {
			alerts = append(alerts, fmt.Sprintf("%5.1f %s %s", o.T, a.TrackId, a.Message))
		}
		if u.Point != nil {
			s := seen[u.Track.Id]
			if s == nil {
				s = &summary{first: o.T, posts: map[string]bool{}}
				seen[u.Track.Id] = s
			}
			s.last, s.fixes = o.T, s.fixes+1
			s.pos = append(s.pos, u.Point.Pos)
			for _, p := range u.Track.PostIds {
				s.posts[p] = true
			}
		}
		if o.T-lastTick > 0.5 {
			lastTick = o.T
			_, lost := e.Tick(at)
			for _, a := range lost {
				alerts = append(alerts, fmt.Sprintf("%5.1f %s %s", o.T, a.TrackId, a.Message))
			}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := seen[id]
		var mean geo.Vec3
		for _, p := range s.pos {
			mean = mean.Add(p)
		}
		mean = mean.Scale(1 / float64(len(s.pos)))
		t.Logf("%-6s %5.1f–%5.1f с засечек %4d постов %d центр E=%4.0f N=%4.0f U=%4.0f", id, s.first, s.last, s.fixes,
			len(s.posts), mean.E, mean.N, math.Round(mean.U))
	}
	for _, a := range alerts {
		t.Log(a)
	}
}
