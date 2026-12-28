package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/kelindar/noise"
)

type Stats struct {
	Count              int `json:"count"`
	MinDistanceSquared int `json:"minDistanceSquared"`
	ClosePairs         int `json:"closePairs"`
}

func measure(points [][2]int, gap int) Stats {
	s := Stats{Count: len(points), MinDistanceSquared: -1}
	for i, p := range points {
		for _, q := range points[:i] {
			dx, dy := p[0]-q[0], p[1]-q[1]
			d2 := dx*dx + dy*dy
			if s.MinDistanceSquared < 0 || d2 < s.MinDistanceSquared {
				s.MinDistanceSquared = d2
			}
			if d2 < gap*gap {
				s.ClosePairs++
			}
		}
	}
	return s
}

func main() {
	const seed = 42
	const w, h, gap = 192, 128, 8
	var sparse, randomPoints [][2]int

	for p := range noise.Sparse2(seed, w, h, gap) {
		if p[0] < 0 || p[0] >= w || p[1] < 0 || p[1] >= h {
			panic("point outside rectangle")
		}
		sparse = append(sparse, p)
	}
	for i := range sparse {
		randomPoints = append(randomPoints, [2]int{
			noise.IntN(seed, w, uint64(2*i)),
			noise.IntN(seed, h, uint64(2*i+1)),
		})
	}

	sparseStats := measure(sparse, gap)
	randomStats := measure(randomPoints, gap)
	if sparseStats != (Stats{117, 81, 0}) || randomStats != (Stats{117, 2, 49}) {
		panic(fmt.Sprintf("unexpected counts: sparse=%+v random=%+v", sparseStats, randomStats))
	}
	data := struct {
		W           int      `json:"w"`
		H           int      `json:"h"`
		Gap         int      `json:"gap"`
		Seed        int      `json:"seed"`
		Sparse      [][2]int `json:"sparse"`
		Random      [][2]int `json:"randomPoints"`
		SparseStats Stats    `json:"sparseStats"`
		RandomStats Stats    `json:"randomStats"`
	}{w, h, gap, seed, sparse, randomPoints, sparseStats, randomStats}
	if err := json.NewEncoder(os.Stdout).Encode(data); err != nil {
		panic(err)
	}
}
