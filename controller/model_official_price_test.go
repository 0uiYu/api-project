package controller

import (
	"testing"

	"github.com/0uiYu/api-project/model"
)

func TestOfficialPriceError(t *testing.T) {
	zero, negative := 0.0, -1.0
	for _, tc := range []struct {
		name    string
		m       model.Model
		perCall bool
		valid   bool
	}{
		{"empty", model.Model{}, false, false},
		{"missing output", model.Model{OfficialInputPrice: &zero}, false, false},
		{"missing input", model.Model{OfficialOutputPrice: &zero}, false, false},
		{"free", model.Model{OfficialInputPrice: &zero, OfficialOutputPrice: &zero}, false, true},
		{"missing call price", model.Model{}, true, false},
		{"free call", model.Model{OfficialInputPrice: &zero}, true, true},
		{"negative call", model.Model{OfficialInputPrice: &negative}, true, false},
		{"negative cache", model.Model{OfficialInputPrice: &zero, OfficialOutputPrice: &zero, OfficialCachePrice: &negative}, false, false},
	} {
		if msg := officialPriceError(&tc.m, tc.perCall); (msg == "") != tc.valid {
			t.Errorf("%s: valid=%v, got %q", tc.name, tc.valid, msg)
		}
	}
}
