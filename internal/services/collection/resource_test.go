package collection_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/algolia/algoliasearch-client-go/v4/algolia/search"
	"github.com/algolia/terraform-provider-algolia/internal/algoliaerr"
	"github.com/algolia/terraform-provider-algolia/internal/algoliawait"
	"github.com/algolia/terraform-provider-algolia/internal/provider"
	"github.com/algolia/terraform-provider-algolia/internal/services/collection"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccCollectionPublication(t *testing.T) {
	appID, apiKey := os.Getenv("ALGOLIA_APP_ID"), os.Getenv("ALGOLIA_API_KEY")
	if appID == "" || apiKey == "" {
		t.Skip("ALGOLIA_APP_ID and ALGOLIA_API_KEY must be set for acceptance tests")
	}
	client, err := search.NewClient(appID, apiKey)
	if err != nil {
		t.Fatal(err)
	}
	indexName := acctest.RandomWithPrefix("tf-collection-publish")
	collections := collection.NewClient(appID, apiKey, "terraform-provider-acceptance")
	base := fmt.Sprintf(`
resource "algolia_index" "test" {
  name                = %q
  deletion_protection = false
  faceting { attributes_for_faceting = ["searchable(_collections)"] }
}
`, indexName)
	collectionID := statecheck.CompareValue(compare.ValuesSame())
	publish := func(id string) resource.TestStep {
		return resource.TestStep{
			Config: base + fmt.Sprintf(`
resource "algolia_collection" "test" {
  name                = "Featured"
  index_name          = algolia_index.test.name
  records             = [%q]
  deletion_protection = false
}
`, id),
			ConfigStateChecks: []statecheck.StateCheck{collectionID.AddStateValue("algolia_collection.test", tfjsonpath.New("id"))},
			Check: func(_ *terraform.State) error {
				params := search.NewSearchParamsObject().SetFilters("_collections:Featured")
				req := client.NewApiSearchSingleIndexRequest(indexName).WithSearchParams(search.SearchParamsObjectAsSearchParams(params))
				var hitCount int
				var expectedRecordFound bool
				err := algoliawait.Within(t.Context(), "publication of record "+id+" on "+indexName, 5*time.Minute, func(ctx context.Context) (bool, error) {
					results, err := client.SearchSingleIndex(req, search.WithContext(ctx))
					if err != nil {
						if status, ok := algoliaerr.Status(err); ok {
							return false, fmt.Errorf("search returned HTTP %d", status)
						}
						return false, errors.New("search failed without an HTTP status")
					}
					hitCount = len(results.Hits)
					expectedRecordFound = false
					for _, hit := range results.Hits {
						if hit.GetObjectID() == id {
							expectedRecordFound = true
							break
						}
					}
					return hitCount == 1 && expectedRecordFound, nil
				})
				if err != nil {
					return fmt.Errorf("%w; last hit count: %d, expected record found: %t; %s", err, hitCount, expectedRecordFound, collections.TestPublicationStatus(t.Context(), indexName))
				}
				return nil
			},
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"algolia": providerserver.NewProtocol6WithError(provider.New("test")()),
		},
		Steps: []resource.TestStep{
			{
				Config: base,
				Check: func(_ *terraform.State) error {
					t.Cleanup(func() {
						ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
						defer cancel()
						if err := collections.RemoveTestConnector(ctx, indexName); err != nil {
							t.Errorf("cleaning up connector for %s: %v", indexName, err)
						}
					})
					_, err := client.SaveObjects(indexName, []map[string]any{
						{"objectID": "a", "name": "Apple"},
						{"objectID": "b", "name": "Banana"},
					}, search.WithWaitForTasks(true))
					return err
				},
			},
			publish("a"),
			publish("b"),
		},
	})
}

func TestAccCollection(t *testing.T) {
	appID, apiKey := os.Getenv("ALGOLIA_APP_ID"), os.Getenv("ALGOLIA_API_KEY")
	if appID == "" || apiKey == "" {
		t.Skip("ALGOLIA_APP_ID and ALGOLIA_API_KEY must be set for acceptance tests")
	}
	const addr = "algolia_collection.test"
	const lookup = "data.algolia_collection.test"
	indexName := "tf-collection-" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	base := fmt.Sprintf(`
resource "algolia_index" "test" {
  name                = %q
  deletion_protection = false
}
`, indexName)
	config := func(name, records, options string) string {
		return base + fmt.Sprintf(`
resource "algolia_collection" "test" {
  name                = %q
  index_name          = algolia_index.test.name
  records             = %s
  commit              = false
  deletion_protection = false
  %s
}
data "algolia_collection" "test" {
  id = algolia_collection.test.id
}
`, name, records, options)
	}
	client := collection.NewClient(appID, apiKey, "terraform-provider-acceptance")
	var siblingID string
	var managedID string
	checkSibling := func(_ *terraform.State) error {
		sibling, err := client.GetCollection(t.Context(), siblingID)
		if err != nil {
			return err
		}
		if sibling.Name != "Editorial picks" || len(sibling.Records) != 1 || sibling.Records[0].ObjectID != "editor-pick" {
			return fmt.Errorf("unmanaged collection changed: %q, records %v", sibling.Name, sibling.RecordIDs())
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"algolia": providerserver.NewProtocol6WithError(provider.New("test")()),
		},
		Steps: []resource.TestStep{
			{
				Config: base,
				Check: func(_ *terraform.State) error {
					name, publish := "Editorial picks", false
					sibling, err := client.UpsertCollection(t.Context(), &collection.UpsertRequest{
						Name: &name, IndexName: &indexName, Add: []string{"editor-pick"}, Commit: &publish,
					})
					if err != nil {
						return err
					}
					siblingID = sibling.ID
					// The collection is outside Terraform state. Clean it up even
					// if a later step fails.
					t.Cleanup(func() {
						_, err := client.DeleteCollection(context.Background(), siblingID, &collection.DeleteRequest{Commit: &publish})
						var apiErr *collection.APIError
						if err != nil && (!errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound) {
							t.Errorf("cleaning up unmanaged collection: %v", err)
						}
					})
					return nil
				},
			},
			{
				Config: config("Featured", `["b", "a"]`, `description = "Seasonal picks"
  conditions {
    numeric_filter { filters = ["price:-10 TO 50"] }
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					func(s *terraform.State) error {
						managedID = s.RootModule().Resources[addr].Primary.ID
						return nil
					},
					resource.TestCheckResourceAttr(lookup, "records.#", "2"),
					resource.TestCheckResourceAttr(lookup, "conditions.numeric_filter.0.filters.0", "price:-10 TO 50"),
				),
			},
			{
				ResourceName: addr, ImportState: true, ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return indexName + "/" + s.RootModule().Resources[addr].Primary.ID, nil
				},
				ImportStateVerifyIgnore: []string{"commit", "deletion_protection"},
			},
			{
				Config: config("Featured", `["b", "c"]`, ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(lookup, tfjsonpath.New("conditions"), knownvalue.Null()),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemAttr(lookup, "records.*", "c"),
					resource.TestCheckResourceAttr(lookup, "records.#", "2"),
					resource.TestCheckResourceAttr(lookup, "description", "Seasonal picks"),
					checkSibling,
				),
			},
			{
				Config: config("Renamed", `["b", "c"]`, `description = ""`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(lookup, "name", "Renamed"),
					resource.TestCheckResourceAttr(lookup, "description", ""),
					resource.TestCheckResourceAttr(lookup, "records.#", "2"),
					resource.TestCheckTypeSetElemAttr(lookup, "records.*", "b"),
					resource.TestCheckTypeSetElemAttr(lookup, "records.*", "c"),
				),
			},
			{
				Config: config("Renamed", "[]", ""),
				Check:  resource.TestCheckResourceAttr(addr, "records.#", "0"),
			},
			{
				// Delete just Featured, then read the other Collection on the same index.
				Config: base,
				Check: resource.ComposeAggregateTestCheckFunc(checkSibling, func(_ *terraform.State) error {
					_, err := client.GetCollection(t.Context(), managedID)
					if err == nil {
						return fmt.Errorf("deleted collection %s still exists", managedID)
					}
					var apiErr *collection.APIError
					if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
						return fmt.Errorf("checking deleted collection %s: %w", managedID, err)
					}
					return nil
				}),
			},
		},
	})
}
