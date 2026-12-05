package main

import (
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

func TestCustomerIDPattern(t *testing.T) {
	for _, id := range []string{"0900000777", "+821012345678", "(090)0000.777", "k_9f3a-01", "Khách 01"} {
		if !customerIDPattern.MatchString(id) {
			t.Errorf("%q rejected", id)
		}
	}
	long := make([]byte, cmodels.CustomerIDMaxRunes+1)
	for i := range long {
		long[i] = '1'
	}
	for _, id := range []string{"", "a\nb", "a\x00b", string(long)} {
		if customerIDPattern.MatchString(id) {
			t.Errorf("%q accepted", id)
		}
	}
}
