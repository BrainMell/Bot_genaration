package combat

import (
	"fmt"
	"strings"
)

func coinText(n int) string {
	if n < 0 {
		n = 0
	}
	g := n / 100
	s := (n % 100) / 10
	b := n % 10
	parts := []string{}
	if g > 0 {
		parts = append(parts, fmt.Sprintf("%dg", g))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("%ds", s))
	}
	if b > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%db", b))
	}
	return strings.Join(parts, " ")
}
