# ERD — Phase 0 + 1

Every tenant-owned table has the composite key `(tenant_id, id)` and composite FKs. To keep the
diagrams readable, `tenant_id` and the standard columns (`created_*`, `updated_*`, `version`,
`change_seq`) are left out. Relationship lines mean `(tenant_id, x_id) → (tenant_id, id)`.

## 1. Platform · Org · IAM

```mermaid
erDiagram
  TENANTS ||--o{ ORG_UNITS : owns
  TENANTS ||--o{ TENANT_FEATURES : enables
  TENANTS ||--o{ TENANT_SETTINGS : configures
  TENANTS ||--o{ TENANT_SUBSCRIPTIONS : bills
  PLANS ||--o{ TENANT_SUBSCRIPTIONS : "plan of"
  MODULES ||--o{ TENANT_FEATURES : "module"

  ORG_UNITS ||--o{ ORG_UNITS : "parent of"
  ORG_UNITS ||--o| LEGAL_ENTITIES : "is (type=legal_entity)"
  ORG_UNITS ||--o| LOCATIONS : "is (type=location)"
  ORG_UNITS ||--o{ ORG_POLICIES : "governs descendants"
  LEGAL_ENTITIES ||--o{ LOCATIONS : "derived owner"
  LOCATIONS ||--o{ TERMINALS : hosts
  DOCUMENT_SEQUENCES ||--o{ SEQUENCE_BLOCKS : "offline ranges"
  TERMINALS ||--o{ SEQUENCE_BLOCKS : reserves

  USERS ||--o{ TENANT_MEMBERSHIPS : "belongs to tenants"
  TENANT_MEMBERSHIPS ||--o{ MEMBERSHIP_ROLES : holds
  ROLES ||--o{ MEMBERSHIP_ROLES : granted
  ORG_UNITS ||--o{ MEMBERSHIP_ROLES : "scope (subtree)"
  ROLES ||--o{ ROLE_PERMISSIONS : has
  PERMISSIONS ||--o{ ROLE_PERMISSIONS : in
  TENANT_MEMBERSHIPS ||--o| POS_CREDENTIALS : "PIN"
  API_CLIENTS ||--o{ API_KEYS : issues
  ORG_UNITS ||--o{ API_CLIENTS : "data scope"

  TENANTS {
    uuid id PK
    citext slug UK
    char country_code
    char base_currency
    text db_cluster
  }
  ORG_UNITS {
    uuid id PK
    uuid parent_id FK
    text unit_type
    citext code UK
    ltree path
    int depth
    text ownership_type
  }
  LEGAL_ENTITIES {
    uuid id PK
    uuid org_unit_id UK
    text tax_id
    char functional_currency
    uuid fiscal_profile_id FK
  }
  LOCATIONS {
    uuid id PK
    uuid org_unit_id UK
    uuid legal_entity_id FK
    text location_type
    text timezone
    char currency_code
    uuid tax_jurisdiction_id FK
  }
  TERMINALS {
    uuid id PK
    uuid location_id FK
    citext code
    text fiscal_permit_no
    text fiscal_machine_id
    text status
  }
  ORG_POLICIES {
    uuid id PK
    uuid org_unit_id FK
    text resource
    bool allow_override
    bool allow_local_create
    text_arr locked_fields
  }
  DOCUMENT_SEQUENCES {
    uuid id PK
    text scope_type
    uuid scope_id
    text doc_type
    text prefix
    bigint next_value
    text reset_policy
    bigint max_value
  }
  SEQUENCE_BLOCKS {
    uuid id PK
    uuid sequence_id FK
    uuid terminal_id FK
    bigint range_start
    bigint range_end
    text status
  }
  USERS {
    uuid id PK
    citext email UK
    text password_hash
    text status
  }
  TENANT_MEMBERSHIPS {
    uuid id PK
    uuid user_id FK
    citext employee_code
    text status
  }
  MEMBERSHIP_ROLES {
    uuid id PK
    uuid membership_id FK
    uuid role_id FK
    uuid org_unit_id FK
    timestamptz valid_to
  }
  ROLES {
    uuid id PK
    citext code UK
  }
  PERMISSIONS {
    text code PK
    text module_code FK
  }
```

## 2. Finance · Tax · Fiscal

```mermaid
erDiagram
  JURISDICTIONS ||--o{ JURISDICTIONS : "parent of"
  JURISDICTIONS ||--o{ TAX_RATES : "rates in"
  TAX_CATEGORIES ||--o{ TAX_RATES : "rate for"
  FISCAL_PROFILES ||--o{ LEGAL_ENTITIES : "compliance rules"
  JURISDICTIONS ||--o{ LOCATIONS : "taxed under"
  TAX_CATEGORIES ||--o{ PRODUCTS : "tax class"
  FISCAL_PROFILES ||--o{ DISCOUNT_TYPES : "statutory discounts"

  EXCHANGE_RATES {
    uuid id PK
    char base_currency
    char quote_currency
    text rate_type
    numeric rate
    timestamptz valid_from
  }
  JURISDICTIONS {
    uuid id PK
    uuid parent_id FK
    char country_code
    citext code
  }
  TAX_CATEGORIES {
    uuid id PK
    citext code "VATABLE / VAT_EXEMPT / ZERO_RATED"
  }
  TAX_RATES {
    uuid id PK
    text tax_code
    numeric rate
    bool is_compound
    text report_bucket
    date valid_from
    date valid_to "EXCLUDE overlap"
  }
  FISCAL_PROFILES {
    uuid id PK
    citext code "PH_BIR"
    jsonb rules
  }
```

## 3. Catalog

```mermaid
erDiagram
  ORG_UNITS ||--o{ PRODUCTS : "owner"
  CATEGORIES ||--o{ CATEGORIES : "parent of"
  CATEGORIES ||--o{ PRODUCTS : classifies
  BRANDS ||--o{ PRODUCTS : brands
  UOMS ||--o{ PRODUCTS : "base uom"
  PRODUCTS ||--|{ PRODUCT_VARIANTS : "has (>=1)"
  PRODUCTS ||--o{ PRODUCT_UOMS : packaging
  UOMS ||--o{ PRODUCT_UOMS : unit
  PRODUCT_VARIANTS ||--o{ BARCODES : scanned_by
  PRODUCT_VARIANTS ||--o{ VARIANT_OPTION_VALUES : axes
  ATTRIBUTES ||--o{ ATTRIBUTE_OPTIONS : options
  ATTRIBUTE_OPTIONS ||--o{ VARIANT_OPTION_VALUES : value
  PRODUCT_VARIANTS ||--o{ BUNDLE_COMPONENTS : "bundle"
  PRODUCT_VARIANTS ||--o{ BUNDLE_COMPONENTS : "component"
  PRODUCT_VARIANTS ||--o{ RECIPES : "versioned BOM"
  RECIPES ||--|{ RECIPE_COMPONENTS : ingredients
  PRODUCT_VARIANTS ||--o{ RECIPE_COMPONENTS : ingredient
  PRODUCTS ||--o{ PRODUCT_MODIFIER_GROUPS : offers
  MODIFIER_GROUPS ||--o{ PRODUCT_MODIFIER_GROUPS : attached
  MODIFIER_GROUPS ||--|{ MODIFIER_OPTIONS : options
  PRODUCT_VARIANTS ||--o{ MODIFIER_OPTIONS : "stock-bearing add-on"
  ORG_UNITS ||--o{ ASSORTMENTS : "override at node"
  PRODUCT_VARIANTS ||--o{ ASSORTMENTS : "customised"

  PRODUCTS {
    uuid id PK
    uuid owner_org_unit_id FK
    citext code UK
    text product_type
    text inventory_mode
    text tracking_mode
    uuid base_uom_id FK
    uuid tax_category_id FK
    bool is_weighed
    jsonb i18n
  }
  PRODUCT_VARIANTS {
    uuid id PK
    uuid product_id FK
    citext sku UK
    text variant_label
    bool is_default
  }
  PRODUCT_UOMS {
    uuid id PK
    uuid product_id FK
    uuid uom_id FK
    numeric factor_to_base
  }
  BARCODES {
    uuid id PK
    uuid variant_id FK
    uuid uom_id FK
    text barcode UK
    text barcode_type
  }
  UOMS {
    uuid id PK
    citext code UK
    text uom_class
    numeric class_factor
  }
  CATEGORIES {
    uuid id PK
    uuid parent_id FK
    ltree path
    uuid owner_org_unit_id FK
  }
  RECIPES {
    uuid id PK
    uuid variant_id FK
    int version_no
    tstzrange validity "EXCLUDE overlap"
  }
  MODIFIER_GROUPS {
    uuid id PK
    smallint min_select
    smallint max_select
  }
  MODIFIER_OPTIONS {
    uuid id PK
    uuid variant_id FK
    numeric price_delta
  }
  ASSORTMENTS {
    uuid id PK
    uuid org_unit_id FK
    uuid variant_id FK
    bool is_ranged
    bool is_sellable
    text display_name
  }
  SCALE_BARCODE_FORMATS {
    uuid id PK
    text prefix UK
    text value_type
  }
```

## 4. Pricing

```mermaid
erDiagram
  ORG_UNITS ||--o{ PRICE_LISTS : owner
  PRICE_LISTS ||--o{ PRICE_LIST_ASSIGNMENTS : "applies at"
  ORG_UNITS ||--o{ PRICE_LIST_ASSIGNMENTS : node
  PRICE_LISTS ||--o{ PRICE_LIST_ITEMS : prices
  PRODUCT_VARIANTS ||--o{ PRICE_LIST_ITEMS : priced
  PRICE_LISTS ||--o{ MODIFIER_OPTION_PRICES : "add-on prices"
  MODIFIER_OPTIONS ||--o{ MODIFIER_OPTION_PRICES : priced
  PROMOTIONS ||--o{ PROMOTION_TARGETS : targets
  PROMOTIONS ||--o{ PROMOTION_ASSIGNMENTS : "runs at"
  ORG_UNITS ||--o{ PROMOTION_ASSIGNMENTS : node
  PROMOTIONS ||--o{ COUPONS : codes

  PRICE_LISTS {
    uuid id PK
    citext code UK
    text list_type
    char currency_code
    bool prices_include_tax
  }
  PRICE_LIST_ASSIGNMENTS {
    uuid id PK
    uuid org_unit_id FK
    text channel
    uuid customer_group_id
    int priority
  }
  PRICE_LIST_ITEMS {
    uuid id PK
    uuid variant_id FK
    uuid uom_id FK
    numeric min_qty
    numeric price
    tstzrange validity "EXCLUDE overlap"
  }
  DISCOUNT_TYPES {
    uuid id PK
    citext code "SC / PWD"
    text calc_method
    text base
    text tax_effect
    jsonb capture_fields
  }
  PROMOTIONS {
    uuid id PK
    text promo_type
    jsonb conditions
    jsonb rewards
    text exclusive_group
    timestamptz starts_at
  }
  PROMOTION_TARGETS {
    uuid id PK
    text target_role
    text target_type
    uuid target_id
  }
  COUPONS {
    uuid id PK
    citext code UK
    int max_uses
  }
```
