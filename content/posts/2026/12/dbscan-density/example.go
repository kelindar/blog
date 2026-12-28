package main

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kelindar/dbscan"
)

type sample struct {
	id   string
	x, y float64
}

func (p sample) Name() string { return p.id }
func (p sample) DistanceTo(other dbscan.Point) float64 {
	q := other.(sample)
	return math.Hypot(p.x-q.x, p.y-q.y)
}

func describe(clusters [][]dbscan.Point, points []dbscan.Point) string {
	groups := []string{}
	seen := map[string]bool{}
	for _, cluster := range clusters {
		names := []string{}
		for _, p := range cluster {
			names = append(names, p.Name())
			seen[p.Name()] = true
		}
		slices.Sort(names)
		groups = append(groups, strings.Join(names, ","))
	}
	slices.Sort(groups)
	noise := []string{}
	for _, p := range points {
		if !seen[p.Name()] {
			noise = append(noise, p.Name())
		}
	}
	slices.Sort(noise)
	return fmt.Sprintf("groups=[%s] unassigned=[%s]", strings.Join(groups, " | "), strings.Join(noise, ","))
}

func verify(minDensity int, epsilon float64, points []dbscan.Point, want string) {
	got := describe(dbscan.Cluster(minDensity, epsilon, points...), points)
	fmt.Printf("min=%d radius=%.2f: %s\n", minDensity, epsilon, got)
	if got != want {
		panic(fmt.Sprintf("want %s, got %s", want, got))
	}
}

type measured struct {
	sample
	calls *int
}

func (p measured) DistanceTo(other dbscan.Point) float64 {
	(*p.calls)++
	q := other.(measured)
	return math.Hypot(p.x-q.x, p.y-q.y)
}

func distanceCount(n int) {
	calls := 0
	points := make([]dbscan.Point, n)
	for i := range points {
		points[i] = measured{sample{fmt.Sprint(i), float64(i) * 10, 0}, &calls}
	}
	clusters := dbscan.Cluster(3, 1.5, points...)
	fmt.Printf("%d isolated points: %d distance calls, %d groups\n", n, calls, len(clusters))
	if len(clusters) != 0 || calls != n*(n-1) {
		panic("unexpected distance count")
	}
}

func main() {
	points := []dbscan.Point{
		sample{"A1", 0, 0}, sample{"A2", 0, 1}, sample{"A3", 1, 0}, sample{"A4", 1, 1},
		sample{"B1", 6, 0}, sample{"B2", 6, 1}, sample{"B3", 7, 0},
		sample{"C", 3, 4},
	}
	verify(2, 1.5, points, "groups=[A1,A2,A3,A4 | B1,B2,B3] unassigned=[C]")
	verify(2, 0.75, points, "groups=[] unassigned=[A1,A2,A3,A4,B1,B2,B3,C]")
	verify(3, 1.5, points, "groups=[A1,A2,A3,A4] unassigned=[B1,B2,B3,C]")
	distanceCount(100)
	distanceCount(200)
}
