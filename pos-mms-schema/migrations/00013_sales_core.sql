-- +goose Up
-- =============================================================================
-- 00013 SALES CORE — sales, lines, discounts, taxes, payments (partitioned by
-- business_date), returns, the offline de-duplication registry and the
-- terminal sync log. Rows are written only by sales.post_sale / void_sale /
-- post_return (00014); posted documents are immutable.
-- =============================================================================

-- +goose StatementBegin
-- Immutable rows: UPDATE only from inside a posting function.
CREATE FUNCTION app.tg_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NOT app.is_posting() THEN
    RAISE EXCEPTION '%: posted rows are immutable (use void / return)', TG_TABLE_NAME;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd

-- Global offline de-duplication. Unique constraints on a partitioned table
-- must include the partition key, so this table is NOT partitioned.
CREATE TABLE sales.client_txn_registry (
  tenant_id      uuid         NOT NULL,
  client_txn_id  uuid         NOT NULL,
  doc_kind       text         NOT NULL CHECK (doc_kind IN ('sale','return')),
  doc_id         uuid         NOT NULL,
  business_date  date         NOT NULL,
  terminal_id    uuid,
  created_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, client_txn_id)
);
CREATE INDEX ix_client_txn_doc ON sales.client_txn_registry (tenant_id, doc_id);
SELECT app.register_table('sales.client_txn_registry');
REVOKE UPDATE, DELETE ON sales.client_txn_registry FROM app_user, app_platform;

-- ------------------------------------------------------------------- sales --
CREATE TABLE sales.sales (
  tenant_id              uuid           NOT NULL,
  business_date          date           NOT NULL,
  id                     uuid           NOT NULL DEFAULT uuidv7(),
  location_id            uuid           NOT NULL,
  terminal_id            uuid,
  cash_session_id        uuid,
  cashier_membership_id  uuid,
  customer_id            uuid,
  channel                text           NOT NULL DEFAULT 'pos'
                         CHECK (channel IN ('pos','ecommerce','marketplace','delivery','b2b')),
  doc_type               text           NOT NULL DEFAULT 'sales_invoice'
                         CHECK (doc_type IN ('sales_invoice','receipt','order')),
  doc_no                 text           NOT NULL,
  client_txn_id          uuid           NOT NULL,
  status                 text           NOT NULL DEFAULT 'completed' CHECK (status IN ('completed','voided')),
  currency_code          char(3)        NOT NULL REFERENCES ref.currencies (code),
  base_currency          char(3)        NOT NULL REFERENCES ref.currencies (code),
  fx_rate                numeric(19,8)  NOT NULL DEFAULT 1,      -- sale currency -> tenant base
  price_list_id          uuid,
  prices_include_tax     boolean        NOT NULL DEFAULT true,
  subtotal               numeric(19,4)  NOT NULL DEFAULT 0,      -- sum of line gross
  discount_total         numeric(19,4)  NOT NULL DEFAULT 0,
  tax_total              numeric(19,4)  NOT NULL DEFAULT 0,
  rounding               numeric(19,4)  NOT NULL DEFAULT 0,
  total                  numeric(19,4)  NOT NULL DEFAULT 0,      -- amount due
  total_base             numeric(19,4)  NOT NULL DEFAULT 0,
  paid_total             numeric(19,4)  NOT NULL DEFAULT 0,      -- tendered, sale currency
  change_total           numeric(19,4)  NOT NULL DEFAULT 0,
  vatable_sales          numeric(19,4)  NOT NULL DEFAULT 0,      -- net of VAT
  vat_exempt_sales       numeric(19,4)  NOT NULL DEFAULT 0,
  zero_rated_sales       numeric(19,4)  NOT NULL DEFAULT 0,
  vat_amount             numeric(19,4)  NOT NULL DEFAULT 0,
  cost_total             numeric(19,4)  NOT NULL DEFAULT 0,
  is_offline             boolean        NOT NULL DEFAULT false,
  captured_at            timestamptz    NOT NULL DEFAULT now(),  -- device time
  synced_at              timestamptz,
  price_mismatch         boolean        NOT NULL DEFAULT false,
  void_reason            text,
  voided_by              uuid,
  voided_at              timestamptz,
  notes                  text,
  attributes             jsonb          NOT NULL DEFAULT '{}',
  created_at             timestamptz    NOT NULL DEFAULT now(),
  created_by             uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, business_date, id),
  UNIQUE (tenant_id, business_date, terminal_id, doc_no),
  FOREIGN KEY (tenant_id, location_id)           REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id)           REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, cash_session_id)       REFERENCES sales.cash_sessions (tenant_id, id),
  FOREIGN KEY (tenant_id, cashier_membership_id) REFERENCES iam.tenant_memberships (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id)           REFERENCES crm.customers (tenant_id, id),
  FOREIGN KEY (tenant_id, price_list_id)         REFERENCES pricing.price_lists (tenant_id, id)
) PARTITION BY RANGE (business_date);
COMMENT ON TABLE sales.sales IS 'Sale headers. Written by sales.post_sale; only void fields ever change (sales.void_sale).';
CREATE INDEX ix_sales_location ON sales.sales (tenant_id, location_id, business_date);
CREATE INDEX ix_sales_session  ON sales.sales (tenant_id, cash_session_id);
CREATE INDEX ix_sales_customer ON sales.sales (tenant_id, customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX ix_sales_terminal ON sales.sales (tenant_id, terminal_id, business_date);
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sales FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sales');
REVOKE DELETE ON sales.sales FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.sales', 'location_id');
SELECT app.ensure_monthly_partitions('sales.sales', 3, 1);

CREATE TABLE sales.sale_lines (
  tenant_id           uuid           NOT NULL,
  business_date       date           NOT NULL,
  id                  uuid           NOT NULL DEFAULT uuidv7(),
  sale_id             uuid           NOT NULL,
  location_id         uuid           NOT NULL,
  line_no             integer        NOT NULL,
  parent_line_id      uuid,                                     -- modifier -> its item
  line_type           text           NOT NULL DEFAULT 'item' CHECK (line_type IN ('item','modifier')),
  -- item snapshot
  variant_id          uuid,                                     -- NULL for modifiers without a stock variant
  product_id          uuid,
  modifier_option_id  uuid,
  sku                 text,
  name                text           NOT NULL,
  uom_id              uuid,
  qty                 numeric(18,4)  NOT NULL CHECK (qty > 0),
  qty_base            numeric(18,4)  NOT NULL,
  lot_id              uuid,
  serial_id           uuid,
  -- pricing
  unit_price          numeric(19,4)  NOT NULL CHECK (unit_price >= 0),
  list_price          numeric(19,4),                            -- resolved price (NULL if none)
  price_list_item_id  uuid,
  price_override_by   uuid,
  price_mismatch      boolean        NOT NULL DEFAULT false,
  gross               numeric(19,4)  NOT NULL,                  -- unit_price x qty (as listed)
  discount_total      numeric(19,4)  NOT NULL DEFAULT 0,
  net                 numeric(19,4)  NOT NULL,                  -- taxable base after discounts (excl. tax)
  tax_category_id     uuid,
  tax_bucket          text           NOT NULL DEFAULT 'vatable',
  tax_total           numeric(19,4)  NOT NULL DEFAULT 0,
  line_total          numeric(19,4)  NOT NULL,                  -- what the customer pays for the line
  tax_detail          jsonb          NOT NULL DEFAULT '[]',     -- [{tax_rate_id,tax_code,rate,bucket,base,amount}]
  -- cost / revenue
  unit_cost           numeric(19,4)  NOT NULL DEFAULT 0,
  cost_total          numeric(19,4)  NOT NULL DEFAULT 0,
  revenue_share_pct   numeric(7,4),
  created_at          timestamptz    NOT NULL DEFAULT now(),
  created_by          uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, business_date, id),
  UNIQUE (tenant_id, business_date, sale_id, line_no),
  FOREIGN KEY (tenant_id, business_date, sale_id) REFERENCES sales.sales (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, variant_id)  REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
) PARTITION BY RANGE (business_date);
CREATE INDEX ix_sale_lines_sale    ON sales.sale_lines (tenant_id, sale_id);
CREATE INDEX ix_sale_lines_variant ON sales.sale_lines (tenant_id, variant_id, business_date);
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sale_lines FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sale_lines');
REVOKE DELETE ON sales.sale_lines FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.sale_lines', 'location_id');
SELECT app.ensure_monthly_partitions('sales.sale_lines', 3, 1);

CREATE TABLE sales.sale_line_discounts (
  tenant_id         uuid           NOT NULL,
  business_date     date           NOT NULL,
  id                uuid           NOT NULL DEFAULT uuidv7(),
  sale_id           uuid           NOT NULL,
  sale_line_id      uuid           NOT NULL,
  discount_type_id  uuid,
  promotion_id      uuid,
  coupon_id         uuid,
  code              text,
  calc_method       text,
  value             numeric(19,4),
  basis             text,                                       -- price_excl_tax | price_incl_tax
  tax_effect        text           NOT NULL DEFAULT 'none',
  amount            numeric(19,4)  NOT NULL CHECK (amount >= 0),
  approved_by       uuid,                                       -- membership that approved
  captured          jsonb          NOT NULL DEFAULT '{}',       -- SC/PWD id & name ...
  created_at        timestamptz    NOT NULL DEFAULT now(),
  created_by        uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, business_date, sale_line_id) REFERENCES sales.sale_lines (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, discount_type_id) REFERENCES pricing.discount_types (tenant_id, id),
  FOREIGN KEY (tenant_id, promotion_id)     REFERENCES pricing.promotions (tenant_id, id),
  FOREIGN KEY (tenant_id, coupon_id)        REFERENCES pricing.coupons (tenant_id, id),
  CHECK (num_nonnulls(discount_type_id, promotion_id) >= 1)
) PARTITION BY RANGE (business_date);
CREATE INDEX ix_sld_sale   ON sales.sale_line_discounts (tenant_id, sale_id);
CREATE INDEX ix_sld_coupon ON sales.sale_line_discounts (tenant_id, coupon_id) WHERE coupon_id IS NOT NULL;
CREATE INDEX ix_sld_promo  ON sales.sale_line_discounts (tenant_id, promotion_id) WHERE promotion_id IS NOT NULL;
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sale_line_discounts FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sale_line_discounts');
REVOKE DELETE ON sales.sale_line_discounts FROM app_user, app_platform;
SELECT app.ensure_monthly_partitions('sales.sale_line_discounts', 3, 1);

CREATE TABLE sales.sale_taxes (
  tenant_id      uuid           NOT NULL,
  business_date  date           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  sale_id        uuid           NOT NULL,
  tax_rate_id    uuid,                                          -- NULL for exempt / zero-rated buckets
  tax_code       text,
  rate           numeric(9,4),
  report_bucket  text           NOT NULL,
  taxable_base   numeric(19,4)  NOT NULL,
  tax_amount     numeric(19,4)  NOT NULL,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, business_date, sale_id) REFERENCES sales.sales (tenant_id, business_date, id)
) PARTITION BY RANGE (business_date);
CREATE INDEX ix_sale_taxes_sale ON sales.sale_taxes (tenant_id, sale_id);
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sale_taxes FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sale_taxes');
REVOKE DELETE ON sales.sale_taxes FROM app_user, app_platform;
SELECT app.ensure_monthly_partitions('sales.sale_taxes', 3, 1);

CREATE TABLE sales.sale_payments (
  tenant_id                 uuid           NOT NULL,
  business_date             date           NOT NULL,
  id                        uuid           NOT NULL DEFAULT uuidv7(),
  sale_id                   uuid           NOT NULL,
  location_id               uuid           NOT NULL,
  line_no                   integer        NOT NULL,
  tender_type_id            uuid           NOT NULL,
  tender_kind               text           NOT NULL,
  currency_code             char(3)        NOT NULL REFERENCES ref.currencies (code),
  amount                    numeric(19,4)  NOT NULL CHECK (amount > 0),   -- tender currency
  fx_rate                   numeric(19,8)  NOT NULL DEFAULT 1,            -- tender -> sale currency
  amount_local              numeric(19,4)  NOT NULL,                      -- sale currency
  change_given              numeric(19,4)  NOT NULL DEFAULT 0,            -- sale currency
  amount_base               numeric(19,4)  NOT NULL,                      -- tenant base, net of change
  reference                 text,
  card_last4                char(4),
  auth_code                 text,
  stored_value_account_id   uuid,                                         -- gift card / store credit (Phase 4)
  status                    text           NOT NULL DEFAULT 'captured' CHECK (status IN ('captured','voided','refunded')),
  created_at                timestamptz    NOT NULL DEFAULT now(),
  created_by                uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, business_date, sale_id) REFERENCES sales.sales (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, tender_type_id) REFERENCES sales.tender_types (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id)    REFERENCES org.locations (tenant_id, id)
) PARTITION BY RANGE (business_date);
CREATE INDEX ix_sale_payments_sale ON sales.sale_payments (tenant_id, sale_id);
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sale_payments FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sale_payments');
REVOKE DELETE ON sales.sale_payments FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.sale_payments', 'location_id');
SELECT app.ensure_monthly_partitions('sales.sale_payments', 3, 1);

-- ----------------------------------------------------------------- returns --
CREATE TABLE sales.sale_returns (
  tenant_id               uuid           NOT NULL,
  id                      uuid           NOT NULL DEFAULT uuidv7(),
  business_date           date           NOT NULL,
  location_id             uuid           NOT NULL,
  terminal_id             uuid,
  cash_session_id         uuid,
  original_sale_id        uuid           NOT NULL,
  original_business_date  date           NOT NULL,
  doc_no                  text           NOT NULL,
  client_txn_id           uuid           NOT NULL,
  reason                  text           NOT NULL,
  currency_code           char(3)        NOT NULL REFERENCES ref.currencies (code),
  refund_total            numeric(19,4)  NOT NULL DEFAULT 0,
  tax_total               numeric(19,4)  NOT NULL DEFAULT 0,
  vatable_sales           numeric(19,4)  NOT NULL DEFAULT 0,
  vat_exempt_sales        numeric(19,4)  NOT NULL DEFAULT 0,
  zero_rated_sales        numeric(19,4)  NOT NULL DEFAULT 0,
  vat_amount              numeric(19,4)  NOT NULL DEFAULT 0,
  status                  text           NOT NULL DEFAULT 'completed' CHECK (status IN ('completed')),
  created_at              timestamptz    NOT NULL DEFAULT now(),
  created_by              uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, original_business_date, original_sale_id) REFERENCES sales.sales (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, location_id)     REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id)     REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, cash_session_id) REFERENCES sales.cash_sessions (tenant_id, id)
);
CREATE INDEX ix_returns_original ON sales.sale_returns (tenant_id, original_sale_id);
CREATE INDEX ix_returns_terminal ON sales.sale_returns (tenant_id, terminal_id, business_date);
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sale_returns FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sale_returns');
REVOKE DELETE ON sales.sale_returns FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.sale_returns', 'location_id');

CREATE TABLE sales.sale_return_lines (
  tenant_id               uuid           NOT NULL,
  id                      uuid           NOT NULL DEFAULT uuidv7(),
  return_id               uuid           NOT NULL,
  original_line_id        uuid           NOT NULL,
  original_business_date  date           NOT NULL,
  variant_id              uuid,
  qty                     numeric(18,4)  NOT NULL CHECK (qty > 0),
  refund_amount           numeric(19,4)  NOT NULL,
  net                     numeric(19,4)  NOT NULL,
  tax_amount              numeric(19,4)  NOT NULL,
  tax_bucket              text           NOT NULL,
  restock                 boolean        NOT NULL DEFAULT true,
  created_at              timestamptz    NOT NULL DEFAULT now(),
  created_by              uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, return_id) REFERENCES sales.sale_returns (tenant_id, id),
  FOREIGN KEY (tenant_id, original_business_date, original_line_id) REFERENCES sales.sale_lines (tenant_id, business_date, id)
);
CREATE INDEX ix_return_lines_original ON sales.sale_return_lines (tenant_id, original_line_id);
CREATE TRIGGER trg_immutable BEFORE UPDATE ON sales.sale_return_lines FOR EACH ROW EXECUTE FUNCTION app.tg_immutable();
SELECT app.register_table('sales.sale_return_lines');
REVOKE DELETE ON sales.sale_return_lines FROM app_user, app_platform;

CREATE TABLE sales.sale_return_payments (
  tenant_id                uuid           NOT NULL,
  id                       uuid           NOT NULL DEFAULT uuidv7(),
  return_id                uuid           NOT NULL,
  tender_type_id           uuid           NOT NULL,
  tender_kind              text           NOT NULL,
  currency_code            char(3)        NOT NULL REFERENCES ref.currencies (code),
  amount                   numeric(19,4)  NOT NULL CHECK (amount > 0),
  fx_rate                  numeric(19,8)  NOT NULL DEFAULT 1,
  amount_local             numeric(19,4)  NOT NULL,
  reference                text,
  stored_value_account_id  uuid,
  created_at               timestamptz    NOT NULL DEFAULT now(),
  created_by               uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, return_id)      REFERENCES sales.sale_returns (tenant_id, id),
  FOREIGN KEY (tenant_id, tender_type_id) REFERENCES sales.tender_types (tenant_id, id)
);
SELECT app.register_table('sales.sale_return_payments');
REVOKE UPDATE, DELETE ON sales.sale_return_payments FROM app_user, app_platform;

-- --------------------------------------------------------------- sync log --
CREATE TABLE sales.terminal_sync_batches (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  terminal_id  uuid         NOT NULL,
  location_id  uuid         NOT NULL,
  batch_id     uuid         NOT NULL,                         -- client-generated
  received_at  timestamptz  NOT NULL DEFAULT now(),
  item_count   integer      NOT NULL DEFAULT 0,
  accepted     integer      NOT NULL DEFAULT 0,
  duplicates   integer      NOT NULL DEFAULT 0,
  rejected     integer      NOT NULL DEFAULT 0,
  errors       jsonb        NOT NULL DEFAULT '[]',
  results      jsonb        NOT NULL DEFAULT '[]',
  created_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, terminal_id, batch_id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
SELECT app.register_table('sales.terminal_sync_batches');
SELECT app.enable_location_scope('sales.terminal_sync_batches', 'location_id');

-- +goose Down
DROP TABLE IF EXISTS sales.terminal_sync_batches, sales.sale_return_payments, sales.sale_return_lines,
  sales.sale_returns, sales.sale_payments, sales.sale_taxes, sales.sale_line_discounts, sales.sale_lines,
  sales.sales, sales.client_txn_registry CASCADE;
DROP FUNCTION IF EXISTS app.tg_immutable();
