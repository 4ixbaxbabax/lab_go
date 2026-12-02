package main

import "fmt"

type Rectangle struct {
	Width  int
	Height int
}

func (r Rectangle) Area() int {
	return r.Width * r.Height
}

func main() {
	var a, b int
	fmt.Scan(&a)
	fmt.Scan(&b)
	var rec = Rectangle{Width: a, Height: b}
	fmt.Println(rec)
	fmt.Println(rec.Area())
}
