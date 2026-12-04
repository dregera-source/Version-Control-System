package module

import (
	"slices"
	"testing"
)

func TestParseSelection(t *testing.T) {
	known := []string{"registry", "source", "deploy"}
	cases := []struct {
		spec    string
		want    []string
		wantErr bool
	}{
		{spec: "", want: known},
		{spec: "all", want: known},
		{spec: "source, registry", want: []string{"registry", "source"}},
		{spec: "deploy,,", want: []string{"deploy"}},
		{spec: "billing", wantErr: true},
		{spec: ",", wantErr: true},
	}
	for _, c := range cases {
		got, err := ParseSelection(c.spec, known)
		if c.wantErr {
			if err == nil {
				t.Errorf("ParseSelection(%q): ожидалась ошибка", c.spec)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseSelection(%q): %v", c.spec, err)
			continue
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("ParseSelection(%q) = %v, ожидалось %v", c.spec, got, c.want)
		}
	}
}
