package collection

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// expandCreate builds the UpsertRequest for Create: every record in the plan is an addition.
func expandCreate(ctx context.Context, plan *CollectionResourceModel) (*UpsertRequest, diag.Diagnostics) {
	req, diags := baseUpsertRequest(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}

	adds, d := recordIDs(ctx, plan.Records)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	req.Add = adds

	return req, diags
}

// expandUpdate builds the UpsertRequest for Update: records diff into add/remove deltas.
func expandUpdate(ctx context.Context, state, plan *CollectionResourceModel) (*UpsertRequest, diag.Diagnostics) {
	req, diags := baseUpsertRequest(ctx, plan)
	if diags.HasError() {
		return nil, diags
	}

	stateRecords, d := recordIDs(ctx, state.Records)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	planRecords, d := recordIDs(ctx, plan.Records)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}

	req.Add, req.Remove = diffRecords(stateRecords, planRecords)

	// Carry the existing ID so the server updates in place.
	if !isKnown(state.ID) || state.ID.ValueString() == "" {
		diags.AddError("Missing collection ID", "Cannot update a collection without its ID in state.")
		return nil, diags
	}
	req.ID = state.ID.ValueStringPointer()

	return req, diags
}

// baseUpsertRequest populates the shared scalar + conditions fields.
func baseUpsertRequest(ctx context.Context, plan *CollectionResourceModel) (*UpsertRequest, diag.Diagnostics) {
	var diags diag.Diagnostics
	req := &UpsertRequest{}

	req.Name = plan.Name.ValueStringPointer()
	req.IndexName = plan.IndexName.ValueStringPointer()
	if isKnown(plan.Description) {
		req.Description = plan.Description.ValueStringPointer()
	}
	req.Commit = plan.Commit.ValueBoolPointer()

	conditions, d := expandConditions(ctx, plan.Conditions)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	req.Conditions = conditions

	return req, diags
}

// expandConditions converts the nested block into a Conditions payload. Returns
// nil when no filter groups are present so we don't send an empty conditions
// object on the wire.
func expandConditions(ctx context.Context, obj types.Object) (*Conditions, diag.Diagnostics) {
	var diags diag.Diagnostics
	if obj.IsUnknown() {
		diags.AddError("Unknown collection conditions", "Cannot change the collection until its conditions are known.")
		return nil, diags
	}
	if obj.IsNull() {
		return nil, diags
	}

	var model ConditionsModel
	diags.Append(obj.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil, diags
	}

	facet, d := expandFilterGroups(ctx, model.FacetFilter, true)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}
	numeric, d := expandFilterGroups(ctx, model.NumericFilter, false)
	diags.Append(d...)
	if diags.HasError() {
		return nil, diags
	}

	if facet == nil && numeric == nil {
		return nil, diags
	}
	return &Conditions{FacetFilters: facet, NumericFilters: numeric}, diags
}

// expandFilterGroups converts a list of FilterGroupModel into Algolia's wire
// shape: a top-level AND array whose elements are either bare filter strings
// (1 item) or nested OR arrays (N items).
func expandFilterGroups(ctx context.Context, groups types.List, trimFacetValues bool) ([]any, diag.Diagnostics) {
	var diags diag.Diagnostics
	if groups.IsUnknown() {
		diags.AddError("Unknown collection filters", "Cannot change the collection until its filter groups are known.")
		return nil, diags
	}
	if groups.IsNull() {
		return nil, diags
	}

	var items []FilterGroupModel
	diags.Append(groups.ElementsAs(ctx, &items, false)...)
	if diags.HasError() {
		return nil, diags
	}

	var result []any
	for _, g := range items {
		var filters []string
		diags.Append(g.Filters.ElementsAs(ctx, &filters, false)...)
		if diags.HasError() {
			return nil, diags
		}
		if trimFacetValues {
			for i, filter := range filters {
				filters[i] = collectionTrim(filter)
			}
		}
		switch len(filters) {
		case 0:
			// Defensive: the SizeAtLeast(1) validator should prevent this,
			// but skip to avoid emitting an empty OR-group on the wire.
			continue
		case 1:
			result = append(result, filters[0])
		default:
			result = append(result, filters)
		}
	}

	if len(result) == 0 {
		return nil, diags
	}
	return result, diags
}

// diffRecords computes the set-difference add/remove lists between prior and
// desired record IDs. Both returned slices are sorted for stable wire output.
func diffRecords(prior, desired []string) (add, remove []string) {
	priorSet := make(map[string]struct{}, len(prior))
	for _, id := range prior {
		priorSet[id] = struct{}{}
	}
	desiredSet := make(map[string]struct{}, len(desired))
	for _, id := range desired {
		desiredSet[id] = struct{}{}
	}

	for id := range desiredSet {
		if _, ok := priorSet[id]; !ok {
			add = append(add, id)
		}
	}
	for id := range priorSet {
		if _, ok := desiredSet[id]; !ok {
			remove = append(remove, id)
		}
	}

	sort.Strings(add)
	sort.Strings(remove)
	return add, remove
}

func recordIDs(ctx context.Context, records types.Set) ([]string, diag.Diagnostics) {
	if records.IsNull() {
		return nil, nil
	}
	if records.IsUnknown() {
		var diags diag.Diagnostics
		diags.AddError("Unknown collection records", "Cannot change membership until the selected record IDs are known.")
		return nil, diags
	}
	var out []string
	diags := records.ElementsAs(ctx, &out, false)
	return out, diags
}

// isKnown returns true if a Terraform value is neither null nor unknown.
func isKnown(v interface {
	IsNull() bool
	IsUnknown() bool
}) bool {
	return !v.IsNull() && !v.IsUnknown()
}
