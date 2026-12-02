package main

import (
	"fmt"
	"math"
)

type Circle struct {
	Radius float64
}

func (c Circle) Area() float64 {
	return math.Pi * c.Radius * c.Radius
}

func main() {
	c := Circle{Radius: 5}
	fmt.Printf("Радиус: %.2f\n", c.Radius)
	fmt.Printf("Площадь: %.2f\n", c.Area())
}
