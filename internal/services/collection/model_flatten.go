package collection

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var filterGroupAttrTypes = map[string]attr.Type{
	"filters": types.ListType{ElemType: types.StringType},
}

var filterGroupObjectType = types.ObjectType{AttrTypes: filterGroupAttrTypes}

var conditionsAttrTypes = map[string]attr.Type{
	"facet_filter":   types.ListType{ElemType: filterGroupObjectType},
	"numeric_filter": types.ListType{ElemType: filterGroupObjectType},
}

// flattenCollectionResponse populates the resource model's common fields from
// an API response. Resource-only flags (Commit, DeletionProtection) are left
// untouched so callers can preserve them from prior state.
func flattenCollectionResponse(ctx context.Context, resp *CollectionResponse, model *CollectionResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(resp.ID)
	if !isKnown(model.Name) || collectionTrim(model.Name.ValueString()) != resp.Name {
		model.Name = types.StringValue(resp.Name)
	}
	model.IndexName = types.StringValue(resp.IndexName)
	model.Description = types.StringPointerValue(resp.Description)
	model.CreatedAt = types.StringValue(resp.CreatedAt)
	model.UpdatedAt = types.StringPointerValue(resp.UpdatedAt)
	ids := resp.RecordIDs()
	if len(ids) == 0 && (model.Records.IsNull() || model.Records.IsUnknown()) {
		model.Records = types.SetNull(types.StringType)
	} else {
		records, d := types.SetValueFrom(ctx, types.StringType, append([]string{}, ids...))
		diags.Append(d...)
		model.Records = records
	}

	condObj, d := flattenConditions(ctx, resp.Conditions, model.Conditions)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	// An explicitly empty conditions block is equivalent to absent filters.
	if !condObj.IsNull() || model.Conditions.IsUnknown() || !emptyConditions(model.Conditions) {
		model.Conditions = condObj
	}

	return diags
}

// flattenCollectionResponseForDataSource fills the data source model.
func flattenCollectionResponseForDataSource(ctx context.Context, resp *CollectionResponse, model *CollectionDataSourceModel) diag.Diagnostics {
	resource := &CollectionResourceModel{Records: types.SetValueMust(types.StringType, nil)}
	diags := flattenCollectionResponse(ctx, resp, resource)
	if diags.HasError() {
		return diags
	}

	model.Name = resource.Name
	model.Description = resource.Description
	model.Records = resource.Records
	model.Conditions = resource.Conditions
	model.CreatedAt = resource.CreatedAt
	model.UpdatedAt = resource.UpdatedAt

	return diags
}

func flattenConditions(ctx context.Context, c *Conditions, prior types.Object) (types.Object, diag.Diagnostics) {
	var diags diag.Diagnostics
	if c == nil {
		return types.ObjectNull(conditionsAttrTypes), diags
	}

	var priorFacets []FilterGroupModel
	if priorList, ok := prior.Attributes()["facet_filter"].(types.List); ok && isKnown(priorList) {
		diags.Append(priorList.ElementsAs(ctx, &priorFacets, false)...)
		if diags.HasError() {
			return types.ObjectNull(conditionsAttrTypes), diags
		}
	}
	facet, d := flattenFilterGroups(ctx, c.FacetFilters, priorFacets)
	diags.Append(d...)
	if diags.HasError() {
		return types.ObjectNull(conditionsAttrTypes), diags
	}
	numeric, d := flattenFilterGroups(ctx, c.NumericFilters, nil)
	diags.Append(d...)
	if diags.HasError() {
		return types.ObjectNull(conditionsAttrTypes), diags
	}

	if len(facet.Elements()) == 0 && len(numeric.Elements()) == 0 {
		return types.ObjectNull(conditionsAttrTypes), diags
	}

	obj, d := types.ObjectValueFrom(ctx, conditionsAttrTypes, &ConditionsModel{
		FacetFilter:   facet,
		NumericFilter: numeric,
	})
	diags.Append(d...)
	return obj, diags
}

// flattenFilterGroups converts the API's wire shape back into a list of
// FilterGroupModel. Strings become single-filter groups; arrays become
// OR-groups, including nested disjunctions returned by the API.
func flattenFilterGroups(ctx context.Context, raw []any, priorFacets []FilterGroupModel) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	groups := make([]FilterGroupModel, 0, len(raw))
	for _, elem := range raw {
		var filters []string
		if !collectFilters(elem, &filters) {
			diags.AddError("Invalid collection conditions", "Expected a filter string or an array of filter strings from Algolia.")
			return types.ListNull(filterGroupObjectType), diags
		}
		if len(filters) == 0 {
			continue
		}
		// Terraform requires the configured spelling after apply. Retain it
		// only when API trimming accounts for the entire difference.
		if len(groups) < len(priorFacets) {
			prior := priorFacets[len(groups)].Filters.Elements()
			for i := range min(len(prior), len(filters)) {
				value := prior[i].(types.String)
				if isKnown(value) && collectionTrim(value.ValueString()) == filters[i] {
					filters[i] = value.ValueString()
				}
			}
		}
		list, d := types.ListValueFrom(ctx, types.StringType, filters)
		diags.Append(d...)
		groups = append(groups, FilterGroupModel{Filters: list})
	}

	list, d := types.ListValueFrom(ctx, filterGroupObjectType, groups)
	diags.Append(d...)
	return list, diags
}

func collectFilters(value any, out *[]string) bool {
	switch v := value.(type) {
	case string:
		*out = append(*out, v)
	case []any:
		for _, child := range v {
			if !collectFilters(child, out) {
				return false
			}
		}
	default:
		return false
	}
	return true
}

func emptyConditions(obj types.Object) bool {
	if obj.IsNull() {
		return false
	}
	for _, attribute := range obj.Attributes() {
		if len(attribute.(types.List).Elements()) > 0 {
			return false
		}
	}
	return true
}
