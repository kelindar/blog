package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/kelindar/async"
)

var errInvalid = errors.New("invalid quantity")

func must(ok bool, message string) {
	if !ok {
		panic(message)
	}
}

type receipt struct{ quantity int }

func pipeline(input string, expectedCalls string, failAt int) {
	var calls []string
	parse := async.NewTask(func(context.Context) (int, error) {
		calls = append(calls, "parse")
		return strconv.Atoi(input)
	})
	validate := async.After(parse, func(_ context.Context, n int) (int, error) {
		calls = append(calls, "validate")
		if n <= 0 {
			return 0, errInvalid
		}
		return n, nil
	})
	save := async.After(validate, func(_ context.Context, n int) (receipt, error) {
		calls = append(calls, "save")
		return receipt{n}, nil
	})

	parse.Run(context.Background())
	_, parseErr := parse.Outcome()
	_, validateErr := validate.Outcome()
	result, saveErr := save.Outcome()
	actualCalls := strings.Join(calls, ",")
	must(actualCalls == expectedCalls, "unexpected callbacks")
	must((parseErr != nil) == (failAt == 1), "unexpected parse result")
	must((validateErr != nil) == (failAt != 0), "unexpected validation result")
	must((saveErr != nil) == (failAt != 0), "unexpected save result")
	if failAt == 2 {
		must(errors.Is(saveErr, errInvalid), "expected same validation error")
	}
	if failAt == 1 {
		must(errors.Is(saveErr, parseErr), "expected same parse error")
	}
	if failAt == 0 {
		must(result.quantity == 12, "unexpected saved quantity")
	}
	fmt.Printf("%q: callbacks=%s, parent error=%t, final error=%t\n", input, actualCalls, parseErr != nil, saveErr != nil)
}

func inlineBranches() {
	started, release := make(chan struct{}), make(chan struct{})
	rightStarted := make(chan struct{})
	root := async.NewTask(func(context.Context) (int, error) {
		return 12, nil
	})
	left := async.After(root, func(context.Context, int) (int, error) {
		close(started)
		<-release
		return 0, errInvalid
	})
	right := async.After(root, func(context.Context, int) (int, error) {
		close(rightStarted)
		return 24, nil
	})
	done := async.Done(root)
	root.Run(context.Background())
	<-started

	must(root.State() == async.IsCompleted, "root state is not completed")
	select {
	case <-done:
		panic("parent published completion too early")
	default:
	}
	must(right.State() == async.IsCreated, "second branch started too early")
	fmt.Println("While left blocked: root state completed, root Done open, right not started")

	close(release)
	<-done
	must(errors.Is(left.Wait(), errInvalid) && right.Wait() == nil && root.Wait() == nil, "unexpected branch results")
	<-rightStarted
	fmt.Println("After release: left failed, right ran, root succeeded")

	later := async.After(root, func(context.Context, int) (int, error) { return 1, nil })
	must(later.Wait() != nil, "late registration should fail")
	fmt.Printf("Register after root.Wait: %v\n", later.Wait())
}

func main() {
	pipeline("12", "parse,validate,save", 0)
	pipeline("oops", "parse", 1)
	pipeline("0", "parse,validate", 2)
	inlineBranches()
}
