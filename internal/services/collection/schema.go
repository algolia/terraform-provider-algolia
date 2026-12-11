package collection

import (
	"fmt"

	"github.com/algolia/terraform-provider-algolia/internal/deletionprotection"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func collectionResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Manages one Algolia Collection on a primary index. Select records by object ID, filter conditions, or both. Other Collections on the index can be managed independently.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier (UUID) of the collection.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Display name of the collection (1-100 characters).",
				Required:    true,
				Validators: []validator.String{
					validateAfterTrim{utf16LengthLimit(100)},
				},
			},
			"index_name": schema.StringAttribute{
				Description: "Primary index for the Collection. Changing this value forces replacement. Refresh cannot detect a move made outside Terraform; an update writes the configured index name.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"description": schema.StringAttribute{
				Description: "Free-form description. Omit to keep the current description, or set to an empty string to clear the text.",
				Optional:    true,
				Computed:    true,
			},
			"records": schema.SetAttribute{
				Description: "Manually selected record object IDs. Order does not matter. Omit for a collection with no manually selected records.",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(utf16LengthLimit(200)),
				},
			},
			"commit": schema.BoolAttribute{
				Description: "Queue publication for the whole index, including pending changes to other Collections. Defaults to true. Set to false to save or delete without requesting publication. If a save succeeded but publication failed, a clean plan won't retry it. To retry, apply with `commit = false`, then with `commit = true`. To resend removals, ask everyone who publishes this index to pause and wait for queued jobs to finish. Restore the previous selection in the first apply, then the desired selection in the second. Keep other publishers paused until you confirm the desired selection was saved, even if the second apply was interrupted.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"deletion_protection": deletionprotection.Attribute("collection"),
			"created_at": schema.StringAttribute{
				Description: "RFC 3339 timestamp of when the collection was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				Description: "RFC 3339 timestamp of when the collection was last updated.",
				Computed:    true,
			},
		},
		Blocks: map[string]schema.Block{
			"conditions": schema.SingleNestedBlock{
				Description: "Filter rules selecting records. Each `facet_filter`/`numeric_filter` block is AND-ed with its siblings; items inside `filters` are OR-ed with each other.",
				Blocks: map[string]schema.Block{
					"facet_filter": filterGroupBlockSchema("`<attribute>:<value>`, e.g. `brand:Apple`",
						validateAfterTrim{stringvalidator.RegexMatches(facetFilterRegex, "expected <attribute>:<value>")}),
					"numeric_filter": filterGroupBlockSchema("`<attribute><op><number>` (operator: `<`, `<=`, `=`, `>=`, `>`) or `<attribute>:<n> TO <n>`",
						stringvalidator.RegexMatches(numericFilterRegex, "expected a numeric comparison or range")),
				},
			},
		},
	}
}

func filterGroupBlockSchema(example string, filterValidator validator.String) schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "A single AND clause: items in `filters` are OR-ed together. Repeat the block to AND more clauses.",
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"filters": schema.ListAttribute{
					Description: fmt.Sprintf("Filter expressions to OR together. Each must match the grammar: %s.", example),
					Required:    true,
					ElementType: types.StringType,
					Validators: []validator.List{
						listvalidator.SizeAtLeast(1),
						listvalidator.ValueStringsAre(filterValidator),
					},
				},
			},
		},
	}
}
