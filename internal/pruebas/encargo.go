package pruebas

import (
	"fmt"
	"regexp"
	"strconv"
)

// Marca is what the name of a test that proves phrase n of an encargo
// carries (Ruta 294).
func Marca(encargo int64, n int) string { return fmt.Sprintf("[encargo %d.%d]", encargo, n) }

var marca = regexp.MustCompile(`\[encargo (\d{1,15})\.(\d{1,4})\]`)

// peor orders the results of several tests of one phrase: the worst counts.
var peor = map[string]int{"skipped": 1, Passed: 2, Flaky: 3, Failed: 4}

// DeEncargo is each phrase's result among an app's tests, by its number:
// with several tests (or one in two browsers), the worst one's.
func DeEncargo(results []Result, encargo int64) map[int]Result {
	out := map[int]Result{}
	for _, r := range results {
		for _, m := range marca.FindAllStringSubmatch(r.Name, -1) {
			if id, _ := strconv.ParseInt(m[1], 10, 64); id != encargo {
				continue
			}
			n, _ := strconv.Atoi(m[2])
			if old, ok := out[n]; !ok || peor[r.Status] > peor[old.Status] {
				out[n] = r
			}
		}
	}
	return out
}
