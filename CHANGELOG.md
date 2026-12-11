## Unreleased

FEATURES:

- Manage individual Collections with `algolia_collection`, or read an existing
  Collection by ID with the `algolia_collection` data source. Other Collections
  on the same index remain independently managed, but publication is index-wide.
  Set `commit = false` to save without publishing pending changes. To destroy a managed
  Collection, apply `deletion_protection = false` first.

BUG FIXES:

- **Recommend rule model validation now matches the Rules API.** `algolia_recommend_rule`
  accepts `looking-similar` and rejects `trending-facets`, which the Rules API has never
  supported.

## 1.1.0 (November 23, 2026)

BUG FIXES:

- **Detect list-order changes in Index, Composition, Recommend and Ingestion JSON
  settings**, including facet and feed ordering, and send Ingestion source updates
  when only list order changes. Continue to ignore attribute order within
  `decompounded_attributes`, which Algolia may reorder.

- **Index updates no longer fail when Algolia changes the creation timestamp.**
  Index and virtual-index resources now allow `created_at` to change during settings
  updates instead of reporting an inconsistent result after apply.

- **Rule data-source outputs are available after one apply.** Nested values such as
  promoted IDs now remain unknown until the rule is read, instead of appearing empty
  or causing invalid-index errors during planning. No extra refresh is needed.

- **Rule promote groups now preserve record order.** `consequence.promote.object_ids`
  is now a list in the resource and data source. Existing resource state upgrades
  automatically, and refresh restores Algolia's order; no re-import is needed.
  Keep the desired order in configuration: changing it now produces a plan diff.

- **Rules saved with the deprecated singular `condition` now read their condition.** They
  previously read as having no conditions, so an import generated a configuration without
  them and the next update saved the rule unconditional. The next update now writes the
  condition as `conditions`.

## 1.0.1 (September 10, 2026)

NOTES:

- Update gRPC to 1.83.2 and golangci-lint action to 9.3.0.

## 1.0.0 (September 3, 2026)

NOTES:

- **The provider can now be installed directly from the public Terraform Registry.** Declare
  `source = "algolia/algolia"` and run `terraform init`. The signed GitHub release installer
  remains available as a fallback when direct Registry access is unavailable.

- **The release installer now requires authenticated verification.** GnuPG and either
  `sha256sum` or `shasum` are required. The installer verifies the signature on the release
  checksum manifest and the selected archive before writing any provider or Terraform CLI
  configuration files, and stops without installing if verification fails.

## 0.1.2 (August 4, 2026)

FEATURES:

- **Index rendering content can now be managed.** The `advanced.rendering_content`
  attribute on `algolia_index` and `algolia_virtual_index` accepts a JSON-encoded object
  for UI metadata such as facet ordering, redirects and widgets. Index data sources expose
  the same setting. Terraform manages the complete object and rejects fields that this
  provider version cannot represent, so newer fields require a provider upgrade.

BREAKING CHANGES:

- **Virtual replicas no longer accept primary-only settings in configuration.** Remove
  `attribute_for_distinct`, `attributes_for_faceting`, `attributes_to_transliterate`,
  `decompounded_attributes`, `disable_typo_tolerance_on_attributes`, `index_languages`,
  `searchable_attributes`, and `separators_to_index` from `algolia_virtual_index` before
  upgrading. Algolia inherits these values from the primary index and rejects attempts to
  write them on a virtual replica.

BUG FIXES:

- **Agent Studio API errors no longer expose downstream response text.** Agent and Agent
  Provider resources and data sources now return operation-specific diagnostics without
  including untrusted API error details that could contain provider keys or MCP headers.

- **Virtual replicas no longer send primary-only settings that Algolia rejects.** The eight
  inherited settings are now computed-only on `algolia_virtual_index`; create and update also
  remove them defensively from the API request.

- **Rules with a legacy string `hitsPerPage` value can now be read.** The provider normalizes
  that value for the generated client's typed decode while preserving the original raw rule
  parameters in Terraform state.

- **Every checked-in Terraform example is now validated in CI.** The validator runs the
  examples against the current provider schema, including documentation snippets that do not
  carry their own `required_providers` block. End-to-end tests also execute the three complete
  examples through create, out-of-band drift, reconciliation, update and destroy, with isolated
  names and cleanup-safe overrides. Two import examples now name resources and objects that
  their accompanying configurations actually declare.

- **`algolia_ab_test` silently dropped `customSearchParameters` from its variants.** The
  generated union type in the Algolia client populates both of its arms when a variant carries
  `customSearchParameters`, and serialises the one without them, so the parameters never
  reached Algolia. Where the variants also differed by index the API accepted the request and
  ran a test that exercised none of the requested parameters; variants sharing an index failed
  instead with `An A/B test variant must have a unique index or custom search parameters`. The
  provider now selects the union arm itself. A test pins the serialised request, since asserting
  the decoded value passed while the wire format was wrong.

- **Importing a plain `algolia_ab_test` no longer adds empty custom search parameters.** The
  live API returns `customSearchParameters: {}` even when a variant did not configure them;
  import now canonicalises that empty object to an absent field so the imported state matches
  the configuration that created the test. An explicitly empty `customSearchParameters` object
  is rejected because the API cannot distinguish it from an omitted one when reading the test.

NOTES:

- The `algolia_ab_test` example no longer sets `minimumDetectableEffect`, which the API rejects
  unless sample sizes accompany it, and takes its `end_at` as a variable: a test may not run for
  more than 90 days, so a fixed date in an example expires. Its two experiments also target
  different indices, because Algolia refuses a second test on an index that already has one.

## 0.1.1 (August 3, 2026)

NOTES:

- **Installation now has its own guide, `INSTALL.md`.** It covers the no-checkout installer,
  doing it by hand on macOS, Linux and Windows, and what to check when `terraform init`
  cannot find the provider. The README links to it rather than carrying the detail.

- **An agent skill ships in `skills/algolia-terraform-provider`.** It teaches a coding agent
  to install the provider and to get the attribute shapes right, and installs into any
  supported agent with `npx skills add algolia/terraform-provider-algolia`.

- **`scripts/install.sh` no longer resolves a draft release.** Releases are created as drafts
  and GitHub lists them to anyone with write access, so running the installer between a
  release build and its publish could install an unpublished version. It now passes
  `--exclude-drafts`. Its `--help` also no longer describes `--dev-overrides` as installing a
  locally built binary, which it never did; it installs the released one.

## 0.1.0 (August 3, 2026)

First release. There is no earlier version to upgrade from, so this
entry describes what the provider does and how it behaves rather than what changed. The
development history, including the earlier `v0.1.0-beta.1` pre-release, is in the git log
and in the pull requests.

FEATURES:

21 resources and 26 data sources across fifteen Algolia API surfaces. Every resource
supports `terraform import`; see `docs/` for each one's arguments and attributes.

- **Search:** `algolia_index`, `algolia_virtual_index`, `algolia_rule`, `algolia_synonym`,
  `algolia_api_key`, `algolia_dictionary_entry`, `algolia_dictionary_settings`
- **Ingestion:** `algolia_ingestion_source`, `algolia_ingestion_destination`,
  `algolia_ingestion_task`, `algolia_ingestion_transformation`,
  `algolia_ingestion_authentication`
- **Agent Studio:** `algolia_agent`, `algolia_agent_provider`
- **Relevance and personalization:** `algolia_query_suggestions`, `algolia_recommend_rule`,
  `algolia_personalization_strategy`, `algolia_ab_test`
- **Compositions:** `algolia_composition`, `algolia_composition_rule`
- **Security:** `algolia_allowed_sources`
- **Read-only data sources** additionally cover listing and multi-cluster inspection:
  `algolia_indices`, `algolia_api_keys`, `algolia_agent_provider_models`,
  `algolia_clusters`, `algolia_user_ids`

Built on the Terraform Plugin Framework, using the Algolia Go client v4.

NOTES:

Behaviour worth knowing before writing a configuration. Most of it exists because Algolia's
API does something a Terraform user would not predict.

- **`deletion_protection` defaults to `true` on nine resources**, and `terraform destroy`
  refuses until it is set to `false` and applied. It covers `algolia_index`,
  `algolia_virtual_index`, `algolia_agent`, `algolia_api_key` and the five
  `algolia_ingestion_*` resources: those whose deletion a re-apply cannot undo. An API key's
  id *is* the credential, so a replacement is a different secret and everything holding the
  old one breaks at once; an ingestion task is a running pipeline. Resources the
  configuration fully describes, such as rules and synonyms, are deliberately unguarded,
  since re-applying restores them. Algolia does not store the flag, so a value missing from
  state reads as protected rather than unprotected.

- **A primary index's replicas are owned by two resources, split by kind.**
  `algolia_index`'s `advanced.replicas` owns the standard replicas and rejects a
  `virtual(...)` entry at plan time; each virtual replica is declared by its own
  `algolia_virtual_index`, which maintains its own entry in the same Algolia field. Writing
  the list preserves the virtual entries Algolia reports, and reading it back reports only
  the standard ones.

- **A standard replica is not accepted as a virtual one.** Algolia reports a primary index
  for both kinds, but it copies the records into a standard replica while a virtual one is
  only a view. Adopting one as the other would put a record-bearing index under a resource
  documented as managing a view, with `deletion_protection` guarding what its owner had
  reason to believe was empty. Import and apply refuse; a refresh warns, and the next plan
  proposes the repair.

- **Reference a replica resource rather than repeating its name.** Where an index is managed
  by its own `algolia_index` and also named in another index's `advanced.replicas`, write
  `replicas = [algolia_index.example.name]`. Both writes create the same index, and with no
  dependency between them Terraform runs them concurrently, which Algolia handles by
  restarting that index's task queue. The provider recovers by re-sending the write, costing
  about half a minute; the reference avoids the collision and also orders the destroy
  correctly.

- **Destroying an index that is, or recently was, part of an A/B test can fail on the first
  attempt.** Algolia accepts the delete and publishes the task while the index survives, so
  the provider re-checks and raises `Index still exists after deletion` rather than
  reporting a success that did not happen. Destroying it again succeeds once nothing
  references it.

- **Several complex settings are JSON-encoded strings** rather than nested blocks:
  `decompounded_attributes`, `custom_normalization`, `user_data`, `semantic_search` and
  `re_ranking_apply_filter`. Algolia's union types are flattened as well: `typo_tolerance`
  is a string taking `"true"`, `"false"`, `"min"` or `"strict"`, and `distinct` is an
  integer where 0 disables it, 1 means one result per value, and 2 or more sets a group
  size.

- **Attributes that can carry credentials are marked sensitive.** `input` on
  `algolia_ingestion_source` is sensitive on the resource and on the data source, because
  the API returns it unredacted and several source types carry secrets in it;
  `algolia_ingestion_authentication`'s `input` is sensitive on the resource, and its data
  source does not expose the attribute at all. `algolia_api_key`'s `id` is the key value
  itself and is likewise sensitive.

- **`crawler_user_id` and `crawler_api_key` on the provider are deprecated and configure
  nothing.** No crawler resource or data source exists and none is planned; they remain so
  that a configuration already setting them keeps planning.

- **Schemas are all at version 0 and no resource implements `UpgradeState`.** Removing,
  renaming or retyping an attribute in a later version will need a schema version bump and
  an upgrader. `TestSchemaSnapshot` fails on any schema change, so that moment is visible
  rather than discovered after a release.
