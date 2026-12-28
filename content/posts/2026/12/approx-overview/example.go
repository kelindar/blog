package main

import (
	"fmt"
	"unsafe"

	"github.com/kelindar/approx"
)

func main() {
	var total approx.Count16
	frequency, err := approx.NewCountMin()
	if err != nil {
		panic(err)
	}
	top, err := approx.NewTopK(2)
	if err != nil {
		panic(err)
	}
	exact := make(map[string]uint)

	add := func(key string) {
		total.Increment()
		frequency.UpdateString(key)
		top.Update(key)
		exact[key]++
	}
	for i := 0; i < 10000; i++ {
		add(fmt.Sprintf("/item/%d", i))
	}
	for i := 0; i < 5000; i++ {
		add("/search")
	}
	for i := 0; i < 1500; i++ {
		add("/checkout")
	}

	fmt.Printf("exact events=%d distinct=%d total estimate=%d counter bytes=%d\n",
		16500, len(exact), total.Estimate(), unsafe.Sizeof(total))
	fmt.Printf("/search exact=%d estimate=%d; /checkout exact=%d estimate=%d\n",
		exact["/search"], frequency.CountString("/search"),
		exact["/checkout"], frequency.CountString("/checkout"))
	values := top.Values()
	fmt.Print("top:")
	for _, v := range values {
		fmt.Printf(" %s=%d", v.Value, v.Count)
	}
	fmt.Println()
	if len(values) != 2 {
		panic("unexpected number of retained candidates")
	}
}
