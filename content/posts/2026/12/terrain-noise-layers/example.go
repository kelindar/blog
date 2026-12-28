package main

import (
	"encoding/json"
	"os"

	"github.com/kelindar/noise"
)

type Field struct {
	Octaves            int     `json:"octaves"`
	Gain               float32 `json:"gain"`
	Pixels             []int   `json:"pixels"`
	HorizontalDeltaSum int     `json:"horizontalDeltaSum"`
}

func main() {
	const seed, width, height, scale = 42, 64, 40, 16
	fbm := noise.NewFBM(seed)
	fields := []Field{{Octaves: 1, Gain: .5}, {Octaves: 4, Gain: .5}, {Octaves: 4, Gain: .8}}

	for i := range fields {
		field := &fields[i]
		field.Pixels = make([]int, 0, width*height)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				sample := fbm.Eval(2, field.Gain, field.Octaves, float32(x)/scale, float32(y)/scale)
				h := min(float32(1), max(float32(0), (sample+1)/2))
				v := int(h * 255)
				if x > 0 {
					d := v - field.Pixels[len(field.Pixels)-1]
					field.HorizontalDeltaSum += max(d, -d)
				}
				field.Pixels = append(field.Pixels, v)
			}
		}
	}

	output := struct {
		Seed   int     `json:"seed"`
		Width  int     `json:"width"`
		Height int     `json:"height"`
		Scale  int     `json:"scale"`
		Fields []Field `json:"fields"`
	}{seed, width, height, scale, fields}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		panic(err)
	}
}
