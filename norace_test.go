//go:build !race

package number_test

// raced is whether the race detector is built in, under which slices.Grow allocates the zeros it
// appends, beside the text it grows.
const raced = false
