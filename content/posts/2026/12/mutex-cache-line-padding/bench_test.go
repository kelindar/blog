package padding

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/kelindar/smutex"
)

func TestSizes(t *testing.T) {
	fmt.Printf("RWMutex=%d bytes, 128 packed=%d bytes, SMutex128=%d bytes\n",
		unsafe.Sizeof(sync.RWMutex{}), unsafe.Sizeof([128]sync.RWMutex{}),
		unsafe.Sizeof(smutex.SMutex128{}))
}

func BenchmarkIndependentLocks(b *testing.B) {
	for _, layout := range []string{"packed-near", "packed-far", "padded-near"} {
		b.Run(layout, func(b *testing.B) {
			var packed [128]sync.RWMutex
			var padded smutex.SMutex128
			var next atomic.Uint32
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				key := uint(next.Add(1) - 1)
				switch layout {
				case "packed-near":
					mu := &packed[key]
					for pb.Next() {
						mu.Lock()
						mu.Unlock()
					}
				case "packed-far":
					mu := &packed[key*8]
					for pb.Next() {
						mu.Lock()
						mu.Unlock()
					}
				case "padded-near":
					for pb.Next() {
						padded.Lock(key)
						padded.Unlock(key)
					}
				}
			})
		})
	}
}
