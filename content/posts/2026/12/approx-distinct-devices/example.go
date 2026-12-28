// See evidence.txt for the tested dependencies and commands.
package main

import (
	"fmt"

	"github.com/axiomhq/hyperloglog"
	"github.com/kelindar/approx"
	"github.com/zeebo/xxh3"
)

func main() {
	for trial := 1; trial <= 3; trial++ {
		for _, distinct := range []int{1000, 100000} {
			tracker, err := approx.NewTopK(0)
			if err != nil {
				panic(err)
			}
			hll := hyperloglog.New()
			for i := range distinct {
				key := fmt.Sprintf("device-%06d", i)
				tracker.Update(key)
				hll.InsertHash(xxh3.HashString(key))
			}
			once := tracker.Cardinality()
			all := hll.Estimate()
			if once == 0 || len(tracker.Values()) != 0 {
				panic("unexpected tracker result")
			}
			for i := range distinct {
				key := fmt.Sprintf("device-%06d", i)
				tracker.Update(key)
				hll.InsertHash(xxh3.HashString(key))
			}
			twice := tracker.Cardinality()
			if hll.Estimate() != all {
				panic("duplicate hashes changed the direct sketch estimate")
			}
			fmt.Printf("trial=%d exact=%d events=%d TopK=%d then %d all-hashes=%d\n",
				trial, distinct, 2*distinct, once, twice, hll.Estimate())
		}
	}
}
