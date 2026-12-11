resource "algolia_index" "products" {
  name = "products"

  faceting {
    attributes_for_faceting = ["brand", "searchable(_collections)"]
  }
}

# Include the hand-picked record and any records matching the filters.
resource "algolia_collection" "featured" {
  index_name = algolia_index.products.name
  name       = "Featured products"
  records    = ["sku-1001"]

  # Save without publishing other teams' pending Collections on this index.
  commit = false

  conditions {
    facet_filter {
      filters = ["brand:Acme", "brand:Example"]
    }
    numeric_filter {
      filters = ["price<100"]
    }
  }
}
