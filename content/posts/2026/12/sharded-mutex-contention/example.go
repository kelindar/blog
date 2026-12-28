package main

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/kelindar/smutex"
)

func main() {
	var mu smutex.SMutex128
	mu.Lock(1)

	other := make(chan struct{})
	collision := make(chan struct{})
	go func() {
		mu.Lock(2)
		close(other)
		mu.Unlock(2)
	}()
	go func() {
		mu.Lock(129)
		close(collision)
		mu.Unlock(129)
	}()

	select {
	case <-other:
		fmt.Println("Key 2 acquired while key 1 is locked")
	case <-time.After(5 * time.Second):
		panic("independent shard did not acquire")
	}
	select {
	case <-collision:
		panic("keys 1 and 129 must share a shard")
	default:
		fmt.Println("Key 129 has not acquired")
	}

	mu.Unlock(1)
	select {
	case <-collision:
		fmt.Println("Key 129 acquired after releasing key 1")
	case <-time.After(5 * time.Second):
		panic("collision did not acquire after release")
	}
	fmt.Printf("RWMutex=%d bytes, SMutex128=%d bytes\n",
		unsafe.Sizeof(sync.RWMutex{}), unsafe.Sizeof(mu))
}
