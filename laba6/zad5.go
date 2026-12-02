package main

import (
	"fmt"
	"sync"
)

type CalcRequest struct {
	A, B      float64
	Op        string
	ReplyChan chan CalcResponse
}

type CalcResponse struct {
	Result float64
	Err    error
}

func calculatorServer(requests <-chan CalcRequest) {
	for req := range requests {
		go func(r CalcRequest) {
			var res float64
			var err error

			switch r.Op {
			case "+":
				res = r.A + r.B
			case "-":
				res = r.A - r.B
			case "*":
				res = r.A * r.B
			case "/":
				if r.B == 0 {
					err = fmt.Errorf("деление на ноль")
				} else {
					res = r.A / r.B
				}
			default:
				err = fmt.Errorf("неизвестная операция: %s", r.Op)
			}

			r.ReplyChan <- CalcResponse{Result: res, Err: err}
		}(req)
	}
}

func main() {
	reqChan := make(chan CalcRequest)
	go calculatorServer(reqChan)

	tasks := []struct {
		a, b float64
		op   string
	}{
		{15, 5, "+"},
		{20, 4, "-"},
		{7, 8, "*"},
		{50, 2, "/"},
		{10, 0, "/"},
	}

	var wg sync.WaitGroup
	for i, t := range tasks {
		wg.Add(1)
		go func(id int, a, b float64, op string) {
			defer wg.Done()
			replyChan := make(chan CalcResponse)

			reqChan <- CalcRequest{A: a, B: b, Op: op, ReplyChan: replyChan}

			resp := <-replyChan
			if resp.Err != nil {
				fmt.Printf("[Клиент %d] %.1f %s %.1f -> ОШИБКА: %v\n", id, a, op, b, resp.Err)
			} else {
				fmt.Printf("[Клиент %d] %.1f %s %.1f = %.2f\n", id, a, op, b, resp.Result)
			}
		}(i+1, t.a, t.b, t.op)
	}

	wg.Wait()
	close(reqChan)
}
