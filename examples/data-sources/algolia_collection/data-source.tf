variable "collection_id" {
  type = string
}

data "algolia_collection" "example" {
  id = var.collection_id
}
