# If creation failed while queuing publication, the Collection may already exist.
# Confirm it is yours, then import it using the primary index name and its UUID.
# Import does not publish it; see `commit` above to retry publication.
# Before applying, configure any existing records and conditions you want to keep.
terraform import algolia_collection.featured products/448d21ab-5498-47b6-a67e-d284baee65ba
