package config

import (
	"reflect"
	"testing"
)

func TestParseOrigins_NormalizesBareRenderHost(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "bare render hostname",
			raw:  "masalamesh.onrender.com",
			want: []string{"https://masalamesh.onrender.com"},
		},
		{
			name: "mixed schemes with trailing slashes",
			raw:  "https://a.example/,http://localhost:5173/",
			want: []string{"https://a.example", "http://localhost:5173"},
		},
		{
			name: "wildcard preserved",
			raw:  "*",
			want: []string{"*"},
		},
		{
			name: "empty defaults to wildcard",
			raw:  "   ",
			want: []string{"*"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseOrigins(tc.raw)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseOrigins(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}
