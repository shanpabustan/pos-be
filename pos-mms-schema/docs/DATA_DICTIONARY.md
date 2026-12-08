# Data dictionary

Generated from `app.v_data_dictionary` (COMMENT ON + information_schema).


## audit.audit_log

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| occurred_at | timestamp with time zone |  | now() |  |
| id | uuid |  | uuidv7() |  |
| actor_user_id | uuid | yes |  |  |
| actor_api_client_id | uuid | yes |  |  |
| ip | text | yes |  |  |
| terminal_id | uuid | yes |  |  |
| request_id | text | yes |  |  |
| action | text |  |  |  |
| entity_type | text |  |  |  |
| entity_id | uuid | yes |  |  |
| before | jsonb | yes |  |  |
| after | jsonb | yes |  |  |

## audit.v_business_events

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid | yes |  |  |
| occurred_at | timestamp with time zone | yes |  |  |
| event | text | yes |  |  |
| actor_user_id | uuid | yes |  |  |
| location_id | uuid | yes |  |  |
| terminal_id | uuid | yes |  |  |
| doc_type | text | yes |  |  |
| doc_id | uuid | yes |  |  |
| doc_no | text | yes |  |  |
| amount | numeric | yes |  |  |
| reason | text | yes |  |  |

## catalog.assortments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| org_unit_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| is_ranged | boolean | yes |  |  |
| is_sellable | boolean | yes |  |  |
| is_purchasable | boolean | yes |  |  |
| display_name | text | yes |  |  |
| i18n | jsonb | yes |  |  |
| sort_order | integer | yes |  |  |
| attributes | jsonb | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.attribute_options

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| attribute_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| value | text |  |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| sort_order | integer |  | 0 |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.attributes

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| data_type | text |  | 'option'::text |  |
| is_variant_axis | boolean |  | false |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.barcodes

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| variant_id | uuid |  |  |  |
| uom_id | uuid | yes |  |  |
| barcode | text |  |  |  |
| barcode_type | text |  | 'EAN13'::text |  |
| is_primary | boolean |  | false |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.brands

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.bundle_components

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| bundle_variant_id | uuid |  |  |  |
| component_variant_id | uuid |  |  |  |
| uom_id | uuid |  |  |  |
| qty | numeric |  |  |  |
| is_optional | boolean |  | false |  |
| revenue_share_pct | numeric | yes |  |  |
| sort_order | integer |  | 0 |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.categories

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| parent_id | uuid | yes |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| path | USER-DEFINED |  |  |  |
| depth | integer | yes |  |  |
| sort_order | integer |  | 0 |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.modifier_groups

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| min_select | smallint |  | 0 |  |
| max_select | smallint | yes |  |  |
| allow_repeat | boolean |  | false |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.modifier_options

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| modifier_group_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| variant_id | uuid | yes |  |  |
| qty | numeric |  | 1 |  |
| price_delta | numeric |  | 0 |  |
| is_default | boolean |  | false |  |
| sort_order | integer |  | 0 |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.product_modifier_groups

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| product_id | uuid |  |  |  |
| modifier_group_id | uuid |  |  |  |
| min_select | smallint | yes |  |  |
| max_select | smallint | yes |  |  |
| sort_order | integer |  | 0 |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.product_uoms

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| product_id | uuid |  |  |  |
| uom_id | uuid |  |  |  |
| factor_to_base | numeric |  |  |  |
| is_sales_uom | boolean |  | true |  |
| is_purchase_uom | boolean |  | true |  |
| is_default_sales | boolean |  | false |  |
| is_default_purchase | boolean |  | false |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.product_variants

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| product_id | uuid |  |  |  |
| sku | USER-DEFINED |  |  |  |
| name | text | yes |  |  |
| variant_label | text | yes |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| is_default | boolean |  | false |  |
| weight_g | numeric | yes |  |  |
| dimensions | jsonb | yes |  |  |
| attributes | jsonb |  | '{}'::jsonb |  |
| sort_order | integer |  | 0 |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.products

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| short_name | text | yes |  |  |
| description | text | yes |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| category_id | uuid | yes |  |  |
| brand_id | uuid | yes |  |  |
| product_type | text |  | 'standard'::text |  |
| inventory_mode | text |  | 'stocked'::text |  |
| tracking_mode | text |  | 'none'::text |  |
| base_uom_id | uuid |  |  |  |
| tax_category_id | uuid |  |  |  |
| is_weighed | boolean |  | false |  |
| is_sellable | boolean |  | true |  |
| is_purchasable | boolean |  | true |  |
| is_returnable | boolean |  | true |  |
| allow_price_override | boolean |  | false |  |
| age_restricted_min | smallint | yes |  |  |
| shelf_life_days | integer | yes |  |  |
| has_variants | boolean |  | false |  |
| attributes | jsonb |  | '{}'::jsonb |  |
| tags | ARRAY |  | '{}'::text[] |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.recipe_components

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| recipe_id | uuid |  |  |  |
| component_variant_id | uuid |  |  |  |
| qty | numeric |  |  |  |
| uom_id | uuid |  |  |  |
| waste_pct | numeric |  | 0 |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.recipes

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| variant_id | uuid |  |  |  |
| version_no | integer |  | 1 |  |
| yield_qty | numeric |  | 1 |  |
| yield_uom_id | uuid |  |  |  |
| valid_from | timestamp with time zone |  | now() |  |
| valid_to | timestamp with time zone | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.scale_barcode_formats

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| prefix | text |  |  |  |
| item_code_len | smallint |  |  |  |
| value_len | smallint |  |  |  |
| value_type | text |  |  |  |
| value_decimals | smallint |  | 3 |  |
| has_check_digit | boolean |  | true |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.uoms

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| uom_class | text |  |  |  |
| decimals | smallint |  | 0 |  |
| class_factor | numeric | yes |  |  |
| i18n | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## catalog.variant_option_values

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| attribute_id | uuid |  |  |  |
| option_id | uuid |  |  |  |
| created_at | timestamp with time zone |  | now() |  |

## crm.customer_groups

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| description | text | yes |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## crm.customers

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| customer_no | text |  |  |  |
| name | text |  |  |  |
| phone | text | yes |  |  |
| email | USER-DEFINED | yes |  |  |
| birth_date | date | yes |  |  |
| tax_id | text | yes |  |  |
| addresses | jsonb |  | '[]'::jsonb |  |
| consent | jsonb |  | '{}'::jsonb |  |
| home_location_id | uuid | yes |  |  |
| customer_group_id | uuid | yes |  |  |
| status | text |  | 'active'::text |  |
| notes | text | yes |  |  |
| tags | ARRAY |  | '{}'::text[] |  |
| attributes | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## crm.loyalty_accounts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| program_id | uuid |  |  |  |
| customer_id | uuid |  |  |  |
| points_balance | numeric |  | 0 |  |
| lifetime_earned | numeric |  | 0 |  |
| status | text |  | 'active'::text |  |
| enrolled_at | timestamp with time zone |  | now() |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## crm.loyalty_ledger

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| account_id | uuid |  |  |  |
| entry_type | text |  |  |  |
| points | numeric |  |  |  |
| business_date | date |  | CURRENT_DATE |  |
| expires_at | timestamp with time zone | yes |  |  |
| source_doc_type | text | yes |  |  |
| source_doc_id | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## crm.loyalty_programs

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| currency_code | character |  |  |  |
| earn_rules | jsonb |  | '{"unit_amount": 100, "points_per_unit": 1}'::jsonb |  |
| burn_rules | jsonb |  | '{"min_points": 0, "point_value": 1}'::jsonb |  |
| expiry_months | integer | yes |  |  |
| auto_enroll | boolean |  | true |  |
| is_default | boolean |  | false |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## finance.exchange_rates

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| base_currency | character |  |  |  |
| quote_currency | character |  |  |  |
| rate_type | text |  | 'spot'::text |  |
| rate | numeric |  |  |  |
| valid_from | timestamp with time zone |  |  |  |
| source | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| change_seq | bigint |  | 0 |  |

## fnb.dining_areas

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| sort_order | integer |  | 0 |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## fnb.kitchen_stations

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| category_ids | ARRAY |  | '{}'::uuid[] |  |
| is_default | boolean |  | false |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## fnb.kitchen_ticket_items

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| ticket_id | uuid |  |  |  |
| order_item_id | uuid |  |  |  |
| qty | numeric |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## fnb.kitchen_tickets

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| order_id | uuid |  |  |  |
| station_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| ticket_no | integer |  |  |  |
| course | smallint | yes |  |  |
| status | text |  | 'new'::text |  |
| ready_at | timestamp with time zone | yes |  |  |
| bumped_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## fnb.order_items

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| order_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| variant_id | uuid |  |  |  |
| qty | numeric |  |  |  |
| modifiers | jsonb |  | '[]'::jsonb |  |
| notes | text | yes |  |  |
| course | smallint |  | 1 |  |
| station_id | uuid | yes |  |  |
| fire_status | text |  | 'pending'::text |  |
| reservation_id | uuid | yes |  |  |
| fired_at | timestamp with time zone | yes |  |  |
| void_reason | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## fnb.orders

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| terminal_id | uuid | yes |  |  |
| table_id | uuid | yes |  |  |
| order_type | text |  | 'dine_in'::text |  |
| covers | integer |  | 1 |  |
| server_membership_id | uuid | yes |  |  |
| customer_id | uuid | yes |  |  |
| status | text |  | 'open'::text |  |
| opened_at | timestamp with time zone |  | now() |  |
| closed_at | timestamp with time zone | yes |  |  |
| sale_id | uuid | yes |  |  |
| sale_business_date | date | yes |  |  |
| cancel_reason | text | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## fnb.reservations

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| table_id | uuid | yes |  |  |
| customer_id | uuid | yes |  |  |
| guest_name | text |  |  |  |
| phone | text | yes |  |  |
| party_size | integer |  |  |  |
| reserved_for | timestamp with time zone |  |  |  |
| duration_minutes | integer |  | 90 |  |
| ends_at | timestamp with time zone |  |  |  |
| status | text |  | 'booked'::text |  |
| order_id | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## fnb.tables

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| area_id | uuid | yes |  |  |
| code | USER-DEFINED |  |  |  |
| capacity | integer |  | 4 |  |
| status | text |  | 'available'::text |  |
| pos_x | integer | yes |  |  |
| pos_y | integer | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## iam.api_clients

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| name | text |  |  |  |
| org_unit_id | uuid |  |  |  |
| scopes | ARRAY |  | '{}'::text[] |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## iam.api_keys

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| api_client_id | uuid |  |  |  |
| key_prefix | text |  |  |  |
| key_hash | text |  |  |  |
| expires_at | timestamp with time zone | yes |  |  |
| revoked_at | timestamp with time zone | yes |  |  |
| last_used_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## iam.membership_roles

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| membership_id | uuid |  |  |  |
| role_id | uuid |  |  |  |
| org_unit_id | uuid |  |  |  |
| valid_from | timestamp with time zone |  | now() |  |
| valid_to | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## iam.permissions

| column | type | null | default | comment |
|---|---|---|---|---|
| code | text |  |  |  |
| module_code | text |  |  |  |
| description | text |  |  |  |

## iam.pos_credentials

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| membership_id | uuid |  |  |  |
| pin_hash | text |  |  |  |
| failed_attempts | smallint |  | 0 |  |
| locked_until | timestamp with time zone | yes |  |  |
| rotated_at | timestamp with time zone |  | now() |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## iam.role_permissions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| role_id | uuid |  |  |  |
| permission_code | text |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## iam.roles

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| description | text | yes |  |  |
| is_system | boolean |  | false |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## iam.tenant_memberships

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| user_id | uuid |  |  |  |
| employee_code | USER-DEFINED | yes |  |  |
| default_location_id | uuid | yes |  |  |
| status | text |  | 'active'::text |  |
| joined_at | timestamp with time zone |  | now() |  |
| left_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |
| is_platform_support | boolean |  | false |  |

## iam.terminal_devices

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| terminal_id | uuid |  |  |  |
| name | text |  |  |  |
| key_prefix | text |  |  |  |
| key_hash | text |  |  |  |
| fingerprint | text | yes |  |  |
| app_version | text | yes |  |  |
| paired_at | timestamp with time zone |  | now() |  |
| paired_by | uuid | yes |  |  |
| revoked_at | timestamp with time zone | yes |  |  |
| revoked_by | uuid | yes |  |  |
| last_seen_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## iam.terminal_pairing_codes

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| terminal_id | uuid |  |  |  |
| code_hash | text |  |  |  |
| expires_at | timestamp with time zone |  |  |  |
| used_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## iam.users

| column | type | null | default | comment |
|---|---|---|---|---|
| id | uuid |  | uuidv7() |  |
| email | USER-DEFINED | yes |  |  |
| phone | text | yes |  |  |
| display_name | text |  |  |  |
| password_hash | text | yes |  |  |
| mfa_enabled | boolean |  | false |  |
| locale | text | yes |  |  |
| status | text |  | 'active'::text |  |
| last_login_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## integration.external_refs

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| system | USER-DEFINED |  |  |  |
| entity_type | text |  |  |  |
| entity_id | uuid |  |  |  |
| external_id | text |  |  |  |
| metadata | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## integration.idempotency_keys

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| key | text |  |  |  |
| request_hash | text |  |  |  |
| method | text |  |  |  |
| path | text |  |  |  |
| response_status | integer | yes |  |  |
| response_body | jsonb | yes |  |  |
| locked_until | timestamp with time zone |  | (now() + '00:01:00'::interval) |  |
| created_at | timestamp with time zone |  | now() |  |
| expires_at | timestamp with time zone |  | (now() + '24:00:00'::interval) |  |
| created_by | uuid | yes | app.current_user_id() |  |

## integration.import_job_errors

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| job_id | uuid |  |  |  |
| row_no | integer |  |  |  |
| error | text |  |  |  |
| row_data | jsonb | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## integration.import_jobs

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| job_type | text |  |  |  |
| status | text |  | 'queued'::text |  |
| file_name | text | yes |  |  |
| options | jsonb |  | '{}'::jsonb |  |
| total_rows | integer |  | 0 |  |
| succeeded_rows | integer |  | 0 |  |
| failed_rows | integer |  | 0 |  |
| started_at | timestamp with time zone | yes |  |  |
| finished_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## integration.outbox_events

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| id | uuid |  | uuidv7() |  |
| aggregate_type | text |  |  |  |
| aggregate_id | uuid |  |  |  |
| event_type | text |  |  |  |
| payload | jsonb |  | '{}'::jsonb |  |
| published_at | timestamp with time zone | yes |  |  |
| attempts | integer |  | 0 |  |
| last_error | text | yes |  |  |

## integration.sync_tombstones

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| table_name | text |  |  |  |
| row_key | jsonb |  |  |  |
| change_seq | bigint |  | nextval('app.change_seq'::regclass) |  |
| deleted_at | timestamp with time zone |  | now() |  |
| deleted_by | uuid | yes | app.current_user_id() |  |

## integration.webhook_deliveries

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| id | uuid |  | uuidv7() |  |
| subscription_id | uuid |  |  |  |
| event_id | uuid |  |  |  |
| event_type | text |  |  |  |
| payload | jsonb |  |  |  |
| status | text |  | 'pending'::text |  |
| attempts | integer |  | 0 |  |
| next_retry_at | timestamp with time zone |  | now() |  |
| response_code | integer | yes |  |  |
| response_body | text | yes |  |  |
| duration_ms | integer | yes |  |  |
| last_error | text | yes |  |  |
| delivered_at | timestamp with time zone | yes |  |  |

## integration.webhook_subscriptions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| name | text |  |  |  |
| url | text |  |  |  |
| event_types | ARRAY |  |  |  |
| secret_ciphertext | text |  |  |  |
| org_unit_scope | uuid | yes |  |  |
| status | text |  | 'active'::text |  |
| failure_count | integer |  | 0 |  |
| last_success_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.reason_codes

Why stock was adjusted (damage, theft, expiry, sampling, found ...).

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| direction | text |  |  |  |
| gl_account_hint | text | yes |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## inventory.replenishment_rules

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| org_unit_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| min_qty | numeric | yes |  |  |
| max_qty | numeric | yes |  |  |
| reorder_point | numeric | yes |  |  |
| reorder_qty | numeric | yes |  |  |
| safety_stock | numeric |  | 0 |  |
| review_cycle_days | integer | yes |  |  |
| lead_time_days | integer | yes |  |  |
| preferred_supplier_id | uuid | yes |  |  |
| source_location_id | uuid | yes |  |  |
| is_active | boolean |  | true |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## inventory.serial_numbers

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| variant_id | uuid |  |  |  |
| serial_no | USER-DEFINED |  |  |  |
| lot_id | uuid | yes |  |  |
| status | text |  | 'registered'::text |  |
| current_location_id | uuid | yes |  |  |
| last_movement_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## inventory.stock_adjustment_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| adjustment_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| variant_id | uuid |  |  |  |
| lot_id | uuid | yes |  |  |
| serial_id | uuid | yes |  |  |
| qty | numeric |  |  |  |
| unit_cost | numeric | yes |  |  |
| reason_code_id | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.stock_adjustments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| doc_no | text | yes |  |  |
| business_date | date | yes |  |  |
| reason_code_id | uuid | yes |  |  |
| status | text |  | 'draft'::text |  |
| notes | text | yes |  |  |
| posted_at | timestamp with time zone | yes |  |  |
| posted_by | uuid | yes |  |  |
| reversed_at | timestamp with time zone | yes |  |  |
| reversed_by | uuid | yes |  |  |
| reversal_reason | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.stock_balances

Projection of stock_movements per location x variant x lot (rebuild with inventory.rebuild_balances()).

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| lot_id | uuid | yes |  |  |
| on_hand | numeric |  | 0 |  |
| reserved | numeric |  | 0 |  |
| available | numeric | yes |  |  |
| on_order | numeric |  | 0 |  |
| avg_cost | numeric |  | 0 |  |
| last_movement_at | timestamp with time zone | yes |  |  |
| updated_at | timestamp with time zone |  | now() |  |

## inventory.stock_count_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| count_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| lot_id | uuid | yes |  |  |
| system_qty | numeric | yes |  |  |
| counted_qty | numeric | yes |  |  |
| variance | numeric | yes |  |  |
| counted_by | uuid | yes |  |  |
| counted_at | timestamp with time zone | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.stock_counts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| doc_no | text | yes |  |  |
| location_id | uuid |  |  |  |
| count_type | text |  | 'full'::text |  |
| category_id | uuid | yes |  |  |
| status | text |  | 'draft'::text |  |
| snapshot_at | timestamp with time zone | yes |  |  |
| posted_at | timestamp with time zone | yes |  |  |
| posted_by | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.stock_lots

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| variant_id | uuid |  |  |  |
| lot_no | USER-DEFINED |  |  |  |
| expiry_date | date | yes |  |  |
| manufactured_on | date | yes |  |  |
| supplier_id | uuid | yes |  |  |
| unit_cost | numeric | yes |  |  |
| currency_code | character | yes |  |  |
| status | text |  | 'active'::text |  |
| attributes | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## inventory.stock_movements

Append-only stock ledger. Written only by inventory.post_movement(); app_user has no UPDATE/DELETE.

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| lot_id | uuid | yes |  |  |
| serial_id | uuid | yes |  |  |
| qty | numeric |  |  |  |
| uom_id | uuid | yes |  |  |
| qty_in_uom | numeric | yes |  |  |
| unit_cost | numeric |  | 0 |  |
| total_cost | numeric |  | 0 |  |
| currency_code | character |  |  |  |
| movement_type | text |  |  |  |
| source_doc_type | text | yes |  |  |
| source_doc_id | uuid | yes |  |  |
| source_line_id | uuid | yes |  |  |
| reason_code_id | uuid | yes |  |  |
| occurred_at | timestamp with time zone |  | now() |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## inventory.stock_reservations

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| qty | numeric |  |  |  |
| status | text |  | 'active'::text |  |
| expires_at | timestamp with time zone | yes |  |  |
| source_doc_type | text | yes |  |  |
| source_doc_id | uuid | yes |  |  |
| notes | text | yes |  |  |
| closed_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.stock_transfer_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| transfer_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| variant_id | uuid |  |  |  |
| lot_id | uuid | yes |  |  |
| serial_id | uuid | yes |  |  |
| qty_requested | numeric |  |  |  |
| qty_shipped | numeric | yes |  |  |
| qty_received | numeric |  | 0 |  |
| qty_variance | numeric |  | 0 |  |
| unit_cost | numeric | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.stock_transfers

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| doc_no | text | yes |  |  |
| source_location_id | uuid |  |  |  |
| dest_location_id | uuid |  |  |  |
| transit_location_id | uuid | yes |  |  |
| is_intercompany | boolean |  | false |  |
| status | text |  | 'draft'::text |  |
| expected_at | timestamp with time zone | yes |  |  |
| shipped_at | timestamp with time zone | yes |  |  |
| shipped_by | uuid | yes |  |  |
| received_at | timestamp with time zone | yes |  |  |
| received_by | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## inventory.v_expiring_lots

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid | yes |  |  |
| location_id | uuid | yes |  |  |
| variant_id | uuid | yes |  |  |
| lot_id | uuid | yes |  |  |
| lot_no | USER-DEFINED | yes |  |  |
| expiry_date | date | yes |  |  |
| status | text | yes |  |  |
| on_hand | numeric | yes |  |  |
| days_to_expiry | integer | yes |  |  |

## org.document_sequences

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| scope_type | text |  |  |  |
| scope_id | uuid | yes |  |  |
| doc_type | text |  |  |  |
| prefix | text |  | ''::text |  |
| suffix | text |  | ''::text |  |
| padding | smallint |  | 8 |  |
| next_value | bigint |  | 1 |  |
| reset_policy | text |  | 'never'::text |  |
| timezone | text |  | 'UTC'::text |  |
| current_period | text | yes |  |  |
| max_value | bigint | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## org.legal_entities

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| org_unit_id | uuid |  |  |  |
| registered_name | text |  |  |  |
| trade_name | text | yes |  |  |
| tax_id | text | yes |  |  |
| is_vat_registered | boolean |  | true |  |
| country_code | character |  |  |  |
| functional_currency | character |  |  |  |
| fiscal_profile_id | uuid | yes |  |  |
| address | jsonb |  | '{}'::jsonb |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## org.locations

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| org_unit_id | uuid |  |  |  |
| legal_entity_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| location_type | text |  |  |  |
| timezone | text |  |  |  |
| currency_code | character |  |  |  |
| tax_jurisdiction_id | uuid | yes |  |  |
| is_sellable | boolean |  | true |  |
| is_stock_holding | boolean |  | true |  |
| address | jsonb |  | '{}'::jsonb |  |
| latitude | numeric | yes |  |  |
| longitude | numeric | yes |  |  |
| opened_on | date | yes |  |  |
| closed_on | date | yes |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## org.org_policies

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| org_unit_id | uuid |  |  |  |
| resource | text |  |  |  |
| allow_override | boolean |  | true |  |
| allow_local_create | boolean |  | true |  |
| locked_fields | ARRAY |  | '{}'::text[] |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## org.org_units

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| parent_id | uuid | yes |  |  |
| unit_type | text |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| path | USER-DEFINED |  |  |  |
| depth | integer | yes |  |  |
| ownership_type | text | yes |  |  |
| status | text |  | 'active'::text |  |
| attributes | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## org.sequence_blocks

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| sequence_id | uuid |  |  |  |
| terminal_id | uuid |  |  |  |
| range_start | bigint |  |  |  |
| range_end | bigint |  |  |  |
| last_used | bigint | yes |  |  |
| status | text |  | 'active'::text |  |
| issued_at | timestamp with time zone |  | now() |  |
| closed_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## org.terminals

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| terminal_type | text |  | 'pos'::text |  |
| device_fingerprint | text | yes |  |  |
| serial_no | text | yes |  |  |
| fiscal_permit_no | text | yes |  |  |
| fiscal_machine_id | text | yes |  |  |
| status | text |  | 'pending'::text |  |
| app_version | text | yes |  |  |
| last_seen_at | timestamp with time zone | yes |  |  |
| last_sync_at | timestamp with time zone | yes |  |  |
| settings | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## platform.admin_audit

| column | type | null | default | comment |
|---|---|---|---|---|
| id | uuid |  | uuidv7() |  |
| admin_user_id | uuid |  |  |  |
| action | text |  |  |  |
| subject_tenant_id | uuid | yes |  |  |
| target_type | text | yes |  |  |
| target_id | uuid | yes |  |  |
| details | jsonb |  | '{}'::jsonb |  |
| request_id | text | yes |  |  |
| client_ip | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |

## platform.modules

| column | type | null | default | comment |
|---|---|---|---|---|
| code | text |  |  |  |
| name | text |  |  |  |
| description | text | yes |  |  |
| depends_on | ARRAY |  | '{}'::text[] |  |
| is_core | boolean |  | false |  |

## platform.plans

| column | type | null | default | comment |
|---|---|---|---|---|
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| limits | jsonb |  | '{}'::jsonb |  |
| included_modules | ARRAY |  | '{}'::text[] |  |
| is_active | boolean |  | true |  |
| created_at | timestamp with time zone |  | now() |  |
| price | numeric |  | 0 |  |
| currency_code | character |  | 'PHP'::bpchar |  |
| billing_period | text |  | 'monthly'::text |  |
| trial_days | integer |  | 30 |  |
| grace_days | integer |  | 7 |  |
| description | text | yes |  |  |
| updated_at | timestamp with time zone |  | now() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## platform.platform_admins

| column | type | null | default | comment |
|---|---|---|---|---|
| user_id | uuid |  |  |  |
| role | text |  |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## platform.subscription_events

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| subscription_id | uuid | yes |  |  |
| event | text |  |  |  |
| from_status | text | yes |  |  |
| to_status | text | yes |  |  |
| details | jsonb |  | '{}'::jsonb |  |
| actor_user_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |

## platform.subscription_payments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| subscription_id | uuid |  |  |  |
| amount | numeric |  |  |  |
| currency_code | character |  |  |  |
| periods | integer |  | 1 |  |
| period_start | timestamp with time zone |  |  |  |
| period_end | timestamp with time zone |  |  |  |
| method | text |  | 'bank_transfer'::text |  |
| reference | text | yes |  |  |
| paid_at | timestamp with time zone |  | now() |  |
| recorded_by | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |

## platform.support_sessions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| admin_user_id | uuid |  |  |  |
| membership_id | uuid |  |  |  |
| reason | text |  |  |  |
| started_at | timestamp with time zone |  | now() |  |
| expires_at | timestamp with time zone |  |  |  |
| ended_at | timestamp with time zone | yes |  |  |

## platform.tenant_features

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| module_code | text |  |  |  |
| is_enabled | boolean |  | true |  |
| config | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## platform.tenant_settings

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| key | text |  |  |  |
| value | jsonb |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## platform.tenant_subscriptions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| plan_id | uuid |  |  |  |
| status | text |  | 'active'::text |  |
| current_period_start | timestamp with time zone |  |  |  |
| current_period_end | timestamp with time zone |  |  |  |
| external_billing_id | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| price | numeric | yes |  |  |
| currency_code | character | yes |  |  |
| billing_period | text | yes |  |  |
| addon_modules | ARRAY |  | '{}'::text[] |  |
| limit_overrides | jsonb |  | '{}'::jsonb |  |
| cancel_at_period_end | boolean |  | false |  |
| cancelled_at | timestamp with time zone | yes |  |  |
| cancel_reason | text | yes |  |  |
| notes | text | yes |  |  |

## platform.tenants

| column | type | null | default | comment |
|---|---|---|---|---|
| id | uuid |  | uuidv7() |  |
| slug | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| status | text |  | 'trial'::text |  |
| country_code | character |  |  |  |
| base_currency | character |  |  |  |
| default_timezone | text |  |  |  |
| default_locale | text |  | 'en'::text |  |
| db_cluster | text |  | 'shared-01'::text |  |
| data_region | text |  | 'ap-southeast-1'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| closed_at | timestamp with time zone | yes |  |  |
| suspended_reason | text | yes |  |  |

## pricing.coupons

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| promotion_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| max_uses | integer | yes |  |  |
| valid_from | timestamp with time zone | yes |  |  |
| valid_to | timestamp with time zone | yes |  |  |
| issued_to_customer_id | uuid | yes |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## pricing.discount_types

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| scope | text |  | 'line'::text |  |
| calc_method | text |  |  |  |
| default_value | numeric | yes |  |  |
| max_value | numeric | yes |  |  |
| base | text |  | 'price_incl_tax'::text |  |
| tax_effect | text |  | 'none'::text |  |
| is_statutory | boolean |  | false |  |
| is_stackable | boolean |  | false |  |
| excludes_promotions | boolean |  | false |  |
| requires_approval | boolean |  | false |  |
| required_permission | text | yes |  |  |
| capture_fields | jsonb |  | '[]'::jsonb |  |
| eligible_categories | ARRAY | yes |  |  |
| fiscal_profile_id | uuid | yes |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## pricing.modifier_option_prices

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| price_list_id | uuid |  |  |  |
| modifier_option_id | uuid |  |  |  |
| price_delta | numeric |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## pricing.price_list_assignments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| price_list_id | uuid |  |  |  |
| org_unit_id | uuid |  |  |  |
| channel | text |  | 'any'::text |  |
| customer_group_id | uuid | yes |  |  |
| priority | integer |  | 0 |  |
| valid_from | timestamp with time zone | yes |  |  |
| valid_to | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## pricing.price_list_items

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| price_list_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| uom_id | uuid |  |  |  |
| min_qty | numeric |  | 1 |  |
| price | numeric |  |  |  |
| valid_from | timestamp with time zone |  | now() |  |
| valid_to | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## pricing.price_lists

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| list_type | text |  | 'retail'::text |  |
| currency_code | character |  |  |  |
| prices_include_tax | boolean |  | true |  |
| valid_from | timestamp with time zone | yes |  |  |
| valid_to | timestamp with time zone | yes |  |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## pricing.promotion_assignments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| promotion_id | uuid |  |  |  |
| org_unit_id | uuid |  |  |  |
| channel | text |  | 'any'::text |  |
| customer_group_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| change_seq | bigint |  | 0 |  |

## pricing.promotion_targets

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| promotion_id | uuid |  |  |  |
| target_role | text |  | 'both'::text |  |
| target_type | text |  |  |  |
| target_id | uuid | yes |  |  |
| target_tag | text | yes |  |  |
| min_qty | numeric | yes |  |  |
| is_excluded | boolean |  | false |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| change_seq | bigint |  | 0 |  |

## pricing.promotions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| receipt_label | text | yes |  |  |
| promo_type | text |  |  |  |
| conditions | jsonb |  | '{}'::jsonb |  |
| rewards | jsonb |  | '{}'::jsonb |  |
| currency_code | character | yes |  |  |
| priority | integer |  | 0 |  |
| is_stackable | boolean |  | false |  |
| exclusive_group | text | yes |  |  |
| requires_coupon | boolean |  | false |  |
| starts_at | timestamp with time zone |  |  |  |
| ends_at | timestamp with time zone | yes |  |  |
| schedule | jsonb | yes |  |  |
| max_redemptions | integer | yes |  |  |
| max_per_customer | integer | yes |  |  |
| status | text |  | 'draft'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## purchasing.goods_receipt_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| receipt_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| po_line_id | uuid | yes |  |  |
| variant_id | uuid |  |  |  |
| uom_id | uuid |  |  |  |
| qty | numeric |  |  |  |
| unit_cost | numeric |  |  |  |
| landed_cost | numeric |  | 0 |  |
| lot_no | text | yes |  |  |
| expiry_date | date | yes |  |  |
| manufactured_on | date | yes |  |  |
| serial_nos | ARRAY | yes |  |  |
| lot_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.goods_receipts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| doc_no | text | yes |  |  |
| po_id | uuid | yes |  |  |
| location_id | uuid |  |  |  |
| supplier_id | uuid |  |  |  |
| currency_code | character |  |  |  |
| fx_rate | numeric |  | 1 |  |
| supplier_ref | text | yes |  |  |
| status | text |  | 'draft'::text |  |
| received_at | timestamp with time zone | yes |  |  |
| posted_by | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.intercompany_documents

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| link_id | uuid |  |  |  |
| doc_side | text |  |  |  |
| transfer_id | uuid |  |  |  |
| legal_entity_id | uuid |  |  |  |
| counterparty_id | uuid |  |  |  |
| doc_no | text |  |  |  |
| currency_code | character |  |  |  |
| price_list_id | uuid | yes |  |  |
| net_amount | numeric |  |  |  |
| tax_amount | numeric |  |  |  |
| total | numeric |  |  |  |
| lines | jsonb |  |  |  |
| status | text |  | 'issued'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## purchasing.purchase_order_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| po_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| variant_id | uuid |  |  |  |
| uom_id | uuid |  |  |  |
| factor_to_base | numeric |  | 1 |  |
| qty_ordered | numeric |  |  |  |
| qty_received | numeric |  | 0 |  |
| qty_cancelled | numeric |  | 0 |  |
| unit_cost | numeric |  |  |  |
| line_total | numeric | yes |  |  |
| supplier_sku | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.purchase_orders

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| doc_no | text | yes |  |  |
| legal_entity_id | uuid | yes |  |  |
| ship_to_location_id | uuid |  |  |  |
| supplier_id | uuid |  |  |  |
| currency_code | character |  |  |  |
| fx_rate | numeric |  | 1 |  |
| status | text |  | 'draft'::text |  |
| expected_at | timestamp with time zone | yes |  |  |
| submitted_at | timestamp with time zone | yes |  |  |
| approved_by | uuid | yes |  |  |
| approved_at | timestamp with time zone | yes |  |  |
| sent_at | timestamp with time zone | yes |  |  |
| closed_at | timestamp with time zone | yes |  |  |
| subtotal | numeric |  | 0 |  |
| notes | text | yes |  |  |
| source | text |  | 'manual'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.supplier_contacts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| supplier_id | uuid |  |  |  |
| name | text |  |  |  |
| role | text | yes |  |  |
| email | USER-DEFINED | yes |  |  |
| phone | text | yes |  |  |
| is_primary | boolean |  | false |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.supplier_items

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| supplier_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| supplier_sku | text | yes |  |  |
| purchase_uom_id | uuid |  |  |  |
| cost | numeric |  |  |  |
| currency_code | character |  |  |  |
| lead_time_days | integer | yes |  |  |
| moq | numeric |  | 1 |  |
| pack_multiple | numeric |  | 1 |  |
| is_preferred | boolean |  | false |  |
| valid_from | timestamp with time zone |  | now() |  |
| valid_to | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## purchasing.supplier_return_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| return_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| variant_id | uuid |  |  |  |
| lot_id | uuid | yes |  |  |
| serial_id | uuid | yes |  |  |
| qty | numeric |  |  |  |
| unit_cost | numeric | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.supplier_returns

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| doc_no | text | yes |  |  |
| supplier_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| receipt_id | uuid | yes |  |  |
| reason | text | yes |  |  |
| status | text |  | 'draft'::text |  |
| posted_at | timestamp with time zone | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## purchasing.suppliers

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| owner_org_unit_id | uuid |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| legal_name | text | yes |  |  |
| tax_id | text | yes |  |  |
| currency_code | character |  |  |  |
| payment_terms_days | integer |  | 30 |  |
| lead_time_days | integer |  | 7 |  |
| email | USER-DEFINED | yes |  |  |
| phone | text | yes |  |  |
| address | jsonb |  | '{}'::jsonb |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## purchasing.v_franchise_sales_basis

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid | yes |  |  |
| legal_entity_id | uuid | yes |  |  |
| registered_name | text | yes |  |  |
| period | date | yes |  |  |
| currency_code | character | yes |  |  |
| sales_count | bigint | yes |  |  |
| gross_sales | numeric | yes |  |  |
| vat_amount | numeric | yes |  |  |
| net_sales_ex_vat | numeric | yes |  |  |

## ref.countries

| column | type | null | default | comment |
|---|---|---|---|---|
| code | character |  |  |  |
| name | text |  |  |  |
| default_currency | character | yes |  |  |
| default_timezone | text |  |  |  |
| default_locale | text |  | 'en'::text |  |

## ref.currencies

| column | type | null | default | comment |
|---|---|---|---|---|
| code | character |  |  |  |
| name | text |  |  |  |
| symbol | text | yes |  |  |
| minor_units | smallint |  | 2 |  |
| is_active | boolean |  | true |  |

## reporting.daily_sales_summary

Per tenant x location x business date x variant; rebuilt by reporting.refresh_daily().

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| location_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| sku | text | yes |  |  |
| name | text | yes |  |  |
| qty | numeric |  | 0 |  |
| gross | numeric |  | 0 |  |
| discount_total | numeric |  | 0 |  |
| net | numeric |  | 0 |  |
| tax_total | numeric |  | 0 |  |
| line_total | numeric |  | 0 |  |
| cost_total | numeric |  | 0 |  |
| returned_qty | numeric |  | 0 |  |
| returned_amount | numeric |  | 0 |  |
| sales_count | integer |  | 0 |  |
| refreshed_at | timestamp with time zone |  | now() |  |

## reporting.daily_stock_snapshot

End-of-day stock per location x variant; written by reporting.snapshot_stock().

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| snapshot_date | date |  |  |  |
| location_id | uuid |  |  |  |
| variant_id | uuid |  |  |  |
| on_hand | numeric |  |  |  |
| reserved | numeric |  |  |  |
| on_order | numeric |  |  |  |
| stock_value | numeric |  |  |  |
| refreshed_at | timestamp with time zone |  | now() |  |

## reporting.daily_tender_summary

Per tenant x location x business date x tender; rebuilt by reporting.refresh_daily().

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| location_id | uuid |  |  |  |
| tender_type_id | uuid |  |  |  |
| currency_code | character |  |  |  |
| payment_count | integer |  | 0 |  |
| amount | numeric |  | 0 |  |
| amount_local | numeric |  | 0 |  |
| refreshed_at | timestamp with time zone |  | now() |  |

## sales.cash_counts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| cash_session_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| count_type | text |  | 'closing'::text |  |
| currency_code | character |  |  |  |
| denominations | jsonb |  | '{}'::jsonb |  |
| total | numeric |  |  |  |
| counted_at | timestamp with time zone |  | now() |  |
| counted_by | uuid | yes | app.current_user_id() |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.cash_movements

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| cash_session_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| currency_code | character |  |  |  |
| movement_type | text |  |  |  |
| amount | numeric |  |  |  |
| reason | text | yes |  |  |
| source_doc_type | text | yes |  |  |
| source_doc_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.cash_sessions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| terminal_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| business_date | date |  |  |  |
| currency_code | character |  |  |  |
| opened_by | uuid |  | app.current_user_id() |  |
| opened_at | timestamp with time zone |  | now() |  |
| opening_float | numeric |  | 0 |  |
| closed_by | uuid | yes |  |  |
| closed_at | timestamp with time zone | yes |  |  |
| expected_cash | numeric | yes |  |  |
| counted_cash | numeric | yes |  |  |
| variance | numeric | yes |  |  |
| status | text |  | 'open'::text |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## sales.client_txn_registry

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| client_txn_id | uuid |  |  |  |
| doc_kind | text |  |  |  |
| doc_id | uuid |  |  |  |
| business_date | date |  |  |  |
| terminal_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.fiscal_readings

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| reading_type | text |  |  |  |
| terminal_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| business_date | date |  |  |  |
| cash_session_id | uuid | yes |  |  |
| reading_no | integer | yes |  |  |
| currency_code | character |  |  |  |
| beginning_invoice_no | text | yes |  |  |
| ending_invoice_no | text | yes |  |  |
| sales_count | integer |  | 0 |  |
| gross_sales | numeric |  | 0 |  |
| discount_total | numeric |  | 0 |  |
| net_sales | numeric |  | 0 |  |
| vatable_sales | numeric |  | 0 |  |
| vat_exempt_sales | numeric |  | 0 |  |
| zero_rated_sales | numeric |  | 0 |  |
| vat_amount | numeric |  | 0 |  |
| void_count | integer |  | 0 |  |
| void_amount | numeric |  | 0 |  |
| return_count | integer |  | 0 |  |
| return_amount | numeric |  | 0 |  |
| discounts_by_type | jsonb |  | '{}'::jsonb |  |
| tenders | jsonb |  | '{}'::jsonb |  |
| agt_before | numeric | yes |  |  |
| agt_after | numeric | yes |  |  |
| generated_at | timestamp with time zone |  | now() |  |
| generated_by | uuid | yes | app.current_user_id() |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.location_tenders

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| org_unit_id | uuid |  |  |  |
| tender_type_id | uuid |  |  |  |
| is_enabled | boolean |  | true |  |
| sort_order | integer | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## sales.sale_line_discounts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| id | uuid |  | uuidv7() |  |
| sale_id | uuid |  |  |  |
| sale_line_id | uuid |  |  |  |
| discount_type_id | uuid | yes |  |  |
| promotion_id | uuid | yes |  |  |
| coupon_id | uuid | yes |  |  |
| code | text | yes |  |  |
| calc_method | text | yes |  |  |
| value | numeric | yes |  |  |
| basis | text | yes |  |  |
| tax_effect | text |  | 'none'::text |  |
| amount | numeric |  |  |  |
| approved_by | uuid | yes |  |  |
| captured | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sale_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| id | uuid |  | uuidv7() |  |
| sale_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| parent_line_id | uuid | yes |  |  |
| line_type | text |  | 'item'::text |  |
| variant_id | uuid | yes |  |  |
| product_id | uuid | yes |  |  |
| modifier_option_id | uuid | yes |  |  |
| sku | text | yes |  |  |
| name | text |  |  |  |
| uom_id | uuid | yes |  |  |
| qty | numeric |  |  |  |
| qty_base | numeric |  |  |  |
| lot_id | uuid | yes |  |  |
| serial_id | uuid | yes |  |  |
| unit_price | numeric |  |  |  |
| list_price | numeric | yes |  |  |
| price_list_item_id | uuid | yes |  |  |
| price_override_by | uuid | yes |  |  |
| price_mismatch | boolean |  | false |  |
| gross | numeric |  |  |  |
| discount_total | numeric |  | 0 |  |
| net | numeric |  |  |  |
| tax_category_id | uuid | yes |  |  |
| tax_bucket | text |  | 'vatable'::text |  |
| tax_total | numeric |  | 0 |  |
| line_total | numeric |  |  |  |
| tax_detail | jsonb |  | '[]'::jsonb |  |
| unit_cost | numeric |  | 0 |  |
| cost_total | numeric |  | 0 |  |
| revenue_share_pct | numeric | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sale_payments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| id | uuid |  | uuidv7() |  |
| sale_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| line_no | integer |  |  |  |
| tender_type_id | uuid |  |  |  |
| tender_kind | text |  |  |  |
| currency_code | character |  |  |  |
| amount | numeric |  |  |  |
| fx_rate | numeric |  | 1 |  |
| amount_local | numeric |  |  |  |
| change_given | numeric |  | 0 |  |
| amount_base | numeric |  |  |  |
| reference | text | yes |  |  |
| card_last4 | character | yes |  |  |
| auth_code | text | yes |  |  |
| stored_value_account_id | uuid | yes |  |  |
| status | text |  | 'captured'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sale_return_lines

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| return_id | uuid |  |  |  |
| original_line_id | uuid |  |  |  |
| original_business_date | date |  |  |  |
| variant_id | uuid | yes |  |  |
| qty | numeric |  |  |  |
| refund_amount | numeric |  |  |  |
| net | numeric |  |  |  |
| tax_amount | numeric |  |  |  |
| tax_bucket | text |  |  |  |
| restock | boolean |  | true |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sale_return_payments

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| return_id | uuid |  |  |  |
| tender_type_id | uuid |  |  |  |
| tender_kind | text |  |  |  |
| currency_code | character |  |  |  |
| amount | numeric |  |  |  |
| fx_rate | numeric |  | 1 |  |
| amount_local | numeric |  |  |  |
| reference | text | yes |  |  |
| stored_value_account_id | uuid | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sale_returns

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| business_date | date |  |  |  |
| location_id | uuid |  |  |  |
| terminal_id | uuid | yes |  |  |
| cash_session_id | uuid | yes |  |  |
| original_sale_id | uuid |  |  |  |
| original_business_date | date |  |  |  |
| doc_no | text |  |  |  |
| client_txn_id | uuid |  |  |  |
| reason | text |  |  |  |
| currency_code | character |  |  |  |
| refund_total | numeric |  | 0 |  |
| tax_total | numeric |  | 0 |  |
| vatable_sales | numeric |  | 0 |  |
| vat_exempt_sales | numeric |  | 0 |  |
| zero_rated_sales | numeric |  | 0 |  |
| vat_amount | numeric |  | 0 |  |
| status | text |  | 'completed'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sale_taxes

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| id | uuid |  | uuidv7() |  |
| sale_id | uuid |  |  |  |
| tax_rate_id | uuid | yes |  |  |
| tax_code | text | yes |  |  |
| rate | numeric | yes |  |  |
| report_bucket | text |  |  |  |
| taxable_base | numeric |  |  |  |
| tax_amount | numeric |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.sales

Sale headers. Written by sales.post_sale; only void fields ever change (sales.void_sale).

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| business_date | date |  |  |  |
| id | uuid |  | uuidv7() |  |
| location_id | uuid |  |  |  |
| terminal_id | uuid | yes |  |  |
| cash_session_id | uuid | yes |  |  |
| cashier_membership_id | uuid | yes |  |  |
| customer_id | uuid | yes |  |  |
| channel | text |  | 'pos'::text |  |
| doc_type | text |  | 'sales_invoice'::text |  |
| doc_no | text |  |  |  |
| client_txn_id | uuid |  |  |  |
| status | text |  | 'completed'::text |  |
| currency_code | character |  |  |  |
| base_currency | character |  |  |  |
| fx_rate | numeric |  | 1 |  |
| price_list_id | uuid | yes |  |  |
| prices_include_tax | boolean |  | true |  |
| subtotal | numeric |  | 0 |  |
| discount_total | numeric |  | 0 |  |
| tax_total | numeric |  | 0 |  |
| rounding | numeric |  | 0 |  |
| total | numeric |  | 0 |  |
| total_base | numeric |  | 0 |  |
| paid_total | numeric |  | 0 |  |
| change_total | numeric |  | 0 |  |
| vatable_sales | numeric |  | 0 |  |
| vat_exempt_sales | numeric |  | 0 |  |
| zero_rated_sales | numeric |  | 0 |  |
| vat_amount | numeric |  | 0 |  |
| cost_total | numeric |  | 0 |  |
| is_offline | boolean |  | false |  |
| captured_at | timestamp with time zone |  | now() |  |
| synced_at | timestamp with time zone | yes |  |  |
| price_mismatch | boolean |  | false |  |
| void_reason | text | yes |  |  |
| voided_by | uuid | yes |  |  |
| voided_at | timestamp with time zone | yes |  |  |
| notes | text | yes |  |  |
| attributes | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.stored_value_accounts

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| account_no | USER-DEFINED |  |  |  |
| kind | text |  |  |  |
| customer_id | uuid | yes |  |  |
| currency_code | character |  |  |  |
| balance | numeric |  | 0 |  |
| status | text |  | 'active'::text |  |
| issued_at | timestamp with time zone |  | now() |  |
| expires_at | timestamp with time zone | yes |  |  |
| pin_hash | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |

## sales.stored_value_ledger

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| account_id | uuid |  |  |  |
| entry_type | text |  |  |  |
| amount | numeric |  |  |  |
| business_date | date |  | CURRENT_DATE |  |
| source_doc_type | text | yes |  |  |
| source_doc_id | uuid | yes |  |  |
| notes | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.tender_types

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| kind | text |  |  |  |
| currency_code | character | yes |  |  |
| requires_reference | boolean |  | false |  |
| opens_drawer | boolean |  | false |  |
| allows_change | boolean |  | false |  |
| is_foreign_currency | boolean |  | false |  |
| sort_order | integer |  | 0 |  |
| status | text |  | 'active'::text |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## sales.terminal_fiscal_counters

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| terminal_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| accumulated_grand_total | numeric |  | 0 |  |
| last_invoice_no | text | yes |  |  |
| last_return_no | text | yes |  |  |
| sales_count | bigint |  | 0 |  |
| void_count | bigint |  | 0 |  |
| void_amount | numeric |  | 0 |  |
| return_count | bigint |  | 0 |  |
| return_amount | numeric |  | 0 |  |
| z_counter | integer |  | 0 |  |
| last_z_at | timestamp with time zone | yes |  |  |
| reset_counter | integer |  | 0 |  |
| updated_at | timestamp with time zone |  | now() |  |

## sales.terminal_sync_batches

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| terminal_id | uuid |  |  |  |
| location_id | uuid |  |  |  |
| batch_id | uuid |  |  |  |
| received_at | timestamp with time zone |  | now() |  |
| item_count | integer |  | 0 |  |
| accepted | integer |  | 0 |  |
| duplicates | integer |  | 0 |  |
| rejected | integer |  | 0 |  |
| errors | jsonb |  | '[]'::jsonb |  |
| results | jsonb |  | '[]'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |

## sales.x_readings

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid | yes |  |  |
| id | uuid | yes |  |  |
| reading_type | text | yes |  |  |
| terminal_id | uuid | yes |  |  |
| location_id | uuid | yes |  |  |
| business_date | date | yes |  |  |
| cash_session_id | uuid | yes |  |  |
| reading_no | integer | yes |  |  |
| currency_code | character | yes |  |  |
| beginning_invoice_no | text | yes |  |  |
| ending_invoice_no | text | yes |  |  |
| sales_count | integer | yes |  |  |
| gross_sales | numeric | yes |  |  |
| discount_total | numeric | yes |  |  |
| net_sales | numeric | yes |  |  |
| vatable_sales | numeric | yes |  |  |
| vat_exempt_sales | numeric | yes |  |  |
| zero_rated_sales | numeric | yes |  |  |
| vat_amount | numeric | yes |  |  |
| void_count | integer | yes |  |  |
| void_amount | numeric | yes |  |  |
| return_count | integer | yes |  |  |
| return_amount | numeric | yes |  |  |
| discounts_by_type | jsonb | yes |  |  |
| tenders | jsonb | yes |  |  |
| agt_before | numeric | yes |  |  |
| agt_after | numeric | yes |  |  |
| generated_at | timestamp with time zone | yes |  |  |
| generated_by | uuid | yes |  |  |
| created_at | timestamp with time zone | yes |  |  |
| created_by | uuid | yes |  |  |

## sales.z_readings

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid | yes |  |  |
| id | uuid | yes |  |  |
| reading_type | text | yes |  |  |
| terminal_id | uuid | yes |  |  |
| location_id | uuid | yes |  |  |
| business_date | date | yes |  |  |
| cash_session_id | uuid | yes |  |  |
| reading_no | integer | yes |  |  |
| currency_code | character | yes |  |  |
| beginning_invoice_no | text | yes |  |  |
| ending_invoice_no | text | yes |  |  |
| sales_count | integer | yes |  |  |
| gross_sales | numeric | yes |  |  |
| discount_total | numeric | yes |  |  |
| net_sales | numeric | yes |  |  |
| vatable_sales | numeric | yes |  |  |
| vat_exempt_sales | numeric | yes |  |  |
| zero_rated_sales | numeric | yes |  |  |
| vat_amount | numeric | yes |  |  |
| void_count | integer | yes |  |  |
| void_amount | numeric | yes |  |  |
| return_count | integer | yes |  |  |
| return_amount | numeric | yes |  |  |
| discounts_by_type | jsonb | yes |  |  |
| tenders | jsonb | yes |  |  |
| agt_before | numeric | yes |  |  |
| agt_after | numeric | yes |  |  |
| generated_at | timestamp with time zone | yes |  |  |
| generated_by | uuid | yes |  |  |
| created_at | timestamp with time zone | yes |  |  |
| created_by | uuid | yes |  |  |

## tax.fiscal_profiles

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| country_code | character |  |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| rules | jsonb |  | '{}'::jsonb |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## tax.jurisdictions

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| parent_id | uuid | yes |  |  |
| country_code | character |  |  |  |
| region_code | text | yes |  |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## tax.tax_categories

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| code | USER-DEFINED |  |  |  |
| name | text |  |  |  |
| description | text | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |

## tax.tax_rates

| column | type | null | default | comment |
|---|---|---|---|---|
| tenant_id | uuid |  |  |  |
| id | uuid |  | uuidv7() |  |
| jurisdiction_id | uuid |  |  |  |
| tax_category_id | uuid |  |  |  |
| tax_code | text |  |  |  |
| name | text |  |  |  |
| calc_method | text |  | 'percent'::text |  |
| rate | numeric |  |  |  |
| is_compound | boolean |  | false |  |
| priority | smallint |  | 0 |  |
| report_bucket | text |  |  |  |
| valid_from | date |  |  |  |
| valid_to | date | yes |  |  |
| created_at | timestamp with time zone |  | now() |  |
| updated_at | timestamp with time zone |  | now() |  |
| created_by | uuid | yes | app.current_user_id() |  |
| updated_by | uuid | yes |  |  |
| version | integer |  | 1 |  |
| change_seq | bigint |  | 0 |  |
