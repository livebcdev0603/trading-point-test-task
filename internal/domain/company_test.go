package domain

import "testing"

func TestCompanyTypeValid(t *testing.T) {
	cases := []struct {
		t    CompanyType
		want bool
	}{
		{TypeCorporations, true},
		{TypeNonProfit, true},
		{TypeCooperative, true},
		{TypeSoleProprietorship, true},
		{CompanyType("LLC"), false},
		{CompanyType(""), false},
	}

	for _, tc := range cases {
		if got := tc.t.Valid(); got != tc.want {
			t.Fatalf("%q Valid() = %v, want %v", tc.t, got, tc.want)
		}
	}
}
