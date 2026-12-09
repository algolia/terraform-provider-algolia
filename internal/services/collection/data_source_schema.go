package collection

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func collectionDataSourceSchema() datasourceschema.Schema {
	return datasourceschema.Schema{
		Description: "Read-only lookup of an Algolia Collection by ID.",
		Attributes: map[string]datasourceschema.Attribute{
			"id": datasourceschema.StringAttribute{
				Description: "The unique identifier (UUID) of the collection.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.RegexMatches(collectionIDRegex, "must be a collection UUID")},
			},
			"name": datasourceschema.StringAttribute{
				Description: "Display name of the collection.",
				Computed:    true,
			},
			"description": datasourceschema.StringAttribute{
				Description: "Free-form description of the collection.",
				Computed:    true,
			},
			"records": datasourceschema.SetAttribute{
				Description: "Manually selected record object IDs.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"created_at": datasourceschema.StringAttribute{
				Description: "RFC 3339 timestamp of when the collection was created.",
				Computed:    true,
			},
			"updated_at": datasourceschema.StringAttribute{
				Description: "RFC 3339 timestamp of when the collection was last updated.",
				Computed:    true,
			},
			"conditions": datasourceschema.SingleNestedAttribute{
				Computed:    true,
				Description: "Filter rules selecting records.",
				Attributes: map[string]datasourceschema.Attribute{
					"facet_filter":   filterGroupDataSourceBlockSchema(),
					"numeric_filter": filterGroupDataSourceBlockSchema(),
				},
			},
		},
	}
}

func filterGroupDataSourceBlockSchema() datasourceschema.ListNestedAttribute {
	return datasourceschema.ListNestedAttribute{
		Computed:    true,
		Description: "A single AND clause of OR-ed filters.",
		NestedObject: datasourceschema.NestedAttributeObject{
			Attributes: map[string]datasourceschema.Attribute{
				"filters": datasourceschema.ListAttribute{
					Description: "OR-ed filter expressions.",
					Computed:    true,
					ElementType: types.StringType,
				},
			},
		},
	}
}
