package tool

import "fmt"

// DemoWithContract changes only the descriptions advertised to the model.
// Both variants share the original schemas, handlers, and fixture data.
func DemoWithContract(variant string) ([]Entry, error) {
	entries := Demo()

	switch variant {
	case "baseline":
		return entries, nil
	case "documented":
		for i := range entries {
			def := &entries[i].Definition.Function
			switch def.Name {
			case "read_incident":
				def.Description = "Retrieve a synthetic incident record by its exact incident ID. Use this when investigating an incident. Returns the impact, whether the affected-user count is known, and the related metric name. Use the returned metric name for a subsequent metric lookup. An unknown ID returns an incident-not-found error."
			case "read_metric":
				def.Description = "Retrieve a synthetic metric by its exact metric name. For an incident investigation, first obtain the related metric name from the incident record and use it only after receiving that result. The name is a metric name, not an incident ID. Returns the failed request count, time window, and data limitations; request counts are not unique-user counts. An unknown name returns a metric-not-found error."
			}
		}
		return entries, nil
	default:
		return nil, fmt.Errorf("invalid tool contract %q: expected baseline or documented", variant)
	}
}
