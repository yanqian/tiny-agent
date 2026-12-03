package tool

import (
	"context"
	"reflect"
	"testing"
)

func TestDemoWithContract(t *testing.T) {
	baseline, err := DemoWithContract("baseline")
	if err != nil {
		t.Fatal(err)
	}
	documented, err := DemoWithContract("documented")
	if err != nil {
		t.Fatal(err)
	}
	original := Demo()
	if len(baseline) != len(original) || len(documented) != len(original) || len(original) != 2 {
		t.Fatal("expected two tools in each variant")
	}

	for i, entry := range baseline {
		if !reflect.DeepEqual(entry.Definition, original[i].Definition) {
			t.Fatalf("baseline changed: %s", entry.Definition.Function.Name)
		}
		got := documented[i].Definition
		if got.Function.Description == entry.Definition.Function.Description {
			t.Fatalf("description unchanged: %s", got.Function.Name)
		}
		got.Function.Description = entry.Definition.Function.Description
		if !reflect.DeepEqual(got, entry.Definition) {
			t.Fatalf("non-description field changed: %s", got.Function.Name)
		}
	}
}

func TestContractVariantsShareHandlerBehavior(t *testing.T) {
	baseline, err := DemoWithContract("baseline")
	if err != nil {
		t.Fatal(err)
	}
	documented, err := DemoWithContract("documented")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		index   int
		args    string
		wantErr bool
	}{
		{0, `{"id":"demo-42"}`, false},
		{0, `{"id":"missing"}`, true},
		{1, `{"name":"checkout_errors"}`, false},
		{1, `{"name":"demo-42"}`, true},
		{1, `{"name":123}`, true},
		{1, `{}`, true},
		{1, `{"name":"checkout_errors","extra":"x"}`, true},
		{1, `{"name":"checkout_errors"} {}`, true},
		{1, `not-json`, true},
	}
	for _, tc := range cases {
		t.Run(tc.args, func(t *testing.T) {
			a, ae := baseline[tc.index].Execute(context.Background(), tc.args)
			b, be := documented[tc.index].Execute(context.Background(), tc.args)
			if a != b || (ae != nil) != tc.wantErr || (be != nil) != tc.wantErr {
				t.Fatalf("baseline=(%q, %v), documented=(%q, %v)", a, ae, b, be)
			}
			if ae != nil && ae.Error() != be.Error() {
				t.Fatalf("different errors: %v / %v", ae, be)
			}
		})
	}
}

func TestInvalidContract(t *testing.T) {
	if _, err := DemoWithContract("unknown"); err == nil {
		t.Fatal("expected invalid contract to fail")
	}
}
