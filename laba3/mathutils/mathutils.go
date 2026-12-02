package mathutils

func Factorial(a int) int {
	if a < 0 {
		return 0
	}
	if a == 0 || a == 1 {
		return 1
	}
	result := 1
	for i := 2; i <= a; i++ {
		result *= i
	}
	return result
}
