package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// catalogue is a catalog/operations.json whose only conditions are contracts.
func catalogue(t *testing.T, contracts []contract) []byte {
	sections := map[string]any{}
	var operations []any
	for _, c := range contracts {
		requires := []any{map[string]any{"check": c.check, "args": strings.Split(c.args, ", ")}}
		parts := strings.SplitN(c.feature, ".", 3)
		switch parts[0] {
		case "operation":
			operations = append(operations, map[string]any{"name": parts[2], "receivers": []string{c.receiver}, "requires": requires})
		case "decoder", "encoder":
			section := map[string]string{"decoder": "constructors", "encoder": "encoders"}[parts[0]]
			if sections[section] == nil {
				sections[section] = map[string]any{}
			}
			sections[section].(map[string]any)[parts[1]] = map[string]any{"requires": requires}
		default:
			t.Fatalf("no section for %s", c.feature)
		}
	}
	sections["operations"] = operations
	text, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func contractsOfProbes() []contract {
	var out []contract
	for _, p := range probes {
		out = append(out, p.contract)
	}
	return out
}

func TestRaohGoMeetsEveryProbe(t *testing.T) {
	if err := checkRequires(catalogue(t, contractsOfProbes()), probes); err != nil {
		t.Fatal(err)
	}
}

func TestAConditionAddedOrDroppedFails(t *testing.T) {
	wanted := contractsOfProbes()[1:]
	wanted = append(wanted, contract{"operation.decimal.oneOf", "decimal", "distinct", "allowed"})
	err := checkRequires(catalogue(t, wanted), probes)
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{
		"operation.decimal.oneOf on decimal requires distinct of allowed: no probe",
		probes[0].String() + ": not in the catalogue",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%v\ndoes not say %q", err, want)
		}
	}
}

func TestAnOperationIsOneContractPerReceiver(t *testing.T) {
	got, err := contractsOf([]byte(`{"operations": [{"name": "containsAll", "receivers": ["list<E>", "*"],
		"requires": [{"check": "nonempty", "args": ["elements"]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []contract{
		{"operation.list.containsAll", "list<E>", "nonempty", "elements"},
		{"operation.any.containsAll", "*", "nonempty", "elements"},
	} {
		if !got[want] {
			t.Errorf("%v has no %v", got, want)
		}
	}
	if len(got) != 2 {
		t.Errorf("%v", got)
	}
}
