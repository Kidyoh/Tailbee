package auth

import "testing"

func BenchmarkCheckPassword(b *testing.B) {
	h, _ := HashPassword("correct horse battery")
	for i := 0; i < b.N; i++ {
		CheckPassword(h, "correct horse battery")
	}
}
