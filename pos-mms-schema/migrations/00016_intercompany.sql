-- +goose Up
-- =============================================================================
-- 00016 INTER-COMPANY — when a transfer between two legal entities ships, the
-- seller's invoice and the buyer's purchase receipt are created together,
-- priced from the wholesale (b2b) price list that applies to the buyer (cost
-- when none). Plus the franchise royalty / fee basis view.
-- =============================================================================

CREATE TABLE purchasing.intercompany_documents (
  tenant_id         uuid           NOT NULL,
  id                uuid           NOT NULL DEFAULT uuidv7(),
  link_id           uuid           NOT NULL,                  -- same for the invoice and its receipt
  doc_side          text           NOT NULL CHECK (doc_side IN ('sale','purchase')),
  transfer_id       uuid           NOT NULL,
  legal_entity_id   uuid           NOT NULL,                  -- issuer of this document
  counterparty_id   uuid           NOT NULL,                  -- the other legal entity
  doc_no            text           NOT NULL,
  currency_code     char(3)        NOT NULL REFERENCES ref.currencies (code),
  price_list_id     uuid,
  net_amount        numeric(19,4)  NOT NULL,
  tax_amount        numeric(19,4)  NOT NULL,
  total             numeric(19,4)  NOT NULL,
  lines             jsonb          NOT NULL,                   -- [{variant_id, qty, unit_price, net, tax}]
  status            text           NOT NULL DEFAULT 'issued' CHECK (status IN ('issued','settled','cancelled')),
  created_at        timestamptz    NOT NULL DEFAULT now(),
  created_by        uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, transfer_id, doc_side),
  FOREIGN KEY (tenant_id, transfer_id)     REFERENCES inventory.stock_transfers (tenant_id, id),
  FOREIGN KEY (tenant_id, legal_entity_id) REFERENCES org.legal_entities (tenant_id, id),
  FOREIGN KEY (tenant_id, counterparty_id) REFERENCES org.legal_entities (tenant_id, id),
  FOREIGN KEY (tenant_id, price_list_id)   REFERENCES pricing.price_lists (tenant_id, id)
);
CREATE INDEX ix_ic_link ON purchasing.intercompany_documents (tenant_id, link_id);
SELECT app.register_table('purchasing.intercompany_documents');
REVOKE DELETE ON purchasing.intercompany_documents FROM app_user, app_platform;

-- +goose StatementBegin
CREATE FUNCTION purchasing.create_intercompany_docs(p_transfer_id uuid)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  t inventory.stock_transfers%ROWTYPE; src org.locations%ROWTYPE; dst org.locations%ROWTYPE;
  l record; p record; v_lines jsonb := '[]'; v_net numeric := 0; v_tax numeric := 0; v_unit numeric;
  v_line_net numeric; v_line_tax numeric; v_rate numeric; v_link uuid := uuidv7(); v_pl uuid; v_mu integer;
BEGIN
  SELECT * INTO t FROM inventory.stock_transfers WHERE tenant_id = app.current_tenant_id() AND id = p_transfer_id;
  IF NOT t.is_intercompany THEN RETURN NULL; END IF;
  SELECT * INTO src FROM org.locations WHERE tenant_id = t.tenant_id AND id = t.source_location_id;
  SELECT * INTO dst FROM org.locations WHERE tenant_id = t.tenant_id AND id = t.dest_location_id;
  SELECT minor_units INTO v_mu FROM ref.currencies WHERE code = src.currency_code;

  FOR l IN SELECT tl.*, pr.base_uom_id, pr.tax_category_id
             FROM inventory.stock_transfer_lines tl
             JOIN catalog.product_variants v ON v.tenant_id = tl.tenant_id AND v.id = tl.variant_id
             JOIN catalog.products pr ON pr.tenant_id = v.tenant_id AND pr.id = v.product_id
            WHERE tl.tenant_id = t.tenant_id AND tl.transfer_id = t.id AND COALESCE(tl.qty_shipped, 0) > 0
            ORDER BY tl.line_no
  LOOP
    SELECT * INTO p FROM pricing.resolve_price(dst.id, l.variant_id, l.base_uom_id, l.qty_shipped, 'b2b',
                                               NULL, src.currency_code, now());
    v_pl := COALESCE(v_pl, p.price_list_id);
    v_unit := COALESCE(p.unit_price, l.unit_cost, 0);                      -- transfer price, else at cost
    SELECT COALESCE(sum(rate) FILTER (WHERE calc_method = 'percent' AND NOT is_compound), 0) INTO v_rate
      FROM tax.rates_for(src.tax_jurisdiction_id, l.tax_category_id, current_date);
    IF COALESCE(p.prices_include_tax, false) THEN
      v_line_net := round(v_unit * l.qty_shipped / (1 + v_rate / 100), v_mu);
      v_line_tax := round(v_unit * l.qty_shipped, v_mu) - v_line_net;
    ELSE
      v_line_net := round(v_unit * l.qty_shipped, v_mu);
      v_line_tax := round(v_line_net * v_rate / 100, v_mu);
    END IF;
    v_net := v_net + v_line_net; v_tax := v_tax + v_line_tax;
    v_lines := v_lines || jsonb_build_object('variant_id', l.variant_id, 'qty', l.qty_shipped, 'unit_price', v_unit,
                                             'net', v_line_net, 'tax', v_line_tax);
  END LOOP;

  INSERT INTO purchasing.intercompany_documents (tenant_id, link_id, doc_side, transfer_id, legal_entity_id,
    counterparty_id, doc_no, currency_code, price_list_id, net_amount, tax_amount, total, lines)
  VALUES
    (t.tenant_id, v_link, 'sale', t.id, src.legal_entity_id, dst.legal_entity_id,
     COALESCE(org.issue_document_number('intercompany_invoice', src.id), 'ICI-' || COALESCE(t.doc_no, t.id::text)),
     src.currency_code, v_pl, v_net, v_tax, v_net + v_tax, v_lines),
    (t.tenant_id, v_link, 'purchase', t.id, dst.legal_entity_id, src.legal_entity_id,
     COALESCE(org.issue_document_number('intercompany_receipt', dst.id), 'ICR-' || COALESCE(t.doc_no, t.id::text)),
     src.currency_code, v_pl, v_net, v_tax, v_net + v_tax, v_lines);
  PERFORM app.emit_event('intercompany', v_link, 'intercompany.issued',
                         jsonb_build_object('transfer_id', t.id, 'net', v_net, 'tax', v_tax));
  RETURN v_link;
END $$;

-- Fires when an inter-company transfer ships (keeps inventory free of a
-- dependency on purchasing).
CREATE FUNCTION purchasing.tg_transfer_shipped() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.is_intercompany AND NEW.status = 'shipped' AND OLD.status = 'draft' THEN
    PERFORM purchasing.create_intercompany_docs(NEW.id);
  END IF;
  RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_intercompany_docs AFTER UPDATE OF status ON inventory.stock_transfers
  FOR EACH ROW EXECUTE FUNCTION purchasing.tg_transfer_shipped();

-- Royalty / fee basis: sales net of returns by franchise legal entity and month.
CREATE VIEW purchasing.v_franchise_sales_basis WITH (security_invoker = true) AS
WITH le AS (
  SELECT le.tenant_id, le.id AS legal_entity_id, le.registered_name
    FROM org.legal_entities le
    JOIN org.org_units ou ON ou.tenant_id = le.tenant_id AND ou.id = le.org_unit_id
   WHERE ou.ownership_type = 'franchise'),
s AS (
  SELECT s.tenant_id, l.legal_entity_id, date_trunc('month', s.business_date)::date AS period, s.currency_code,
         count(*) AS sales_count, sum(s.total) AS gross_sales, sum(s.vat_amount) AS vat_amount,
         sum(s.total - s.vat_amount) AS net_ex_vat
    FROM sales.sales s JOIN org.locations l ON l.tenant_id = s.tenant_id AND l.id = s.location_id
   WHERE s.status = 'completed'
   GROUP BY 1, 2, 3, 4),
r AS (
  SELECT r.tenant_id, l.legal_entity_id, date_trunc('month', r.business_date)::date AS period, r.currency_code,
         sum(r.refund_total - r.vat_amount) AS returns_ex_vat
    FROM sales.sale_returns r JOIN org.locations l ON l.tenant_id = r.tenant_id AND l.id = r.location_id
   GROUP BY 1, 2, 3, 4)
SELECT le.tenant_id, le.legal_entity_id, le.registered_name, s.period, s.currency_code,
       s.sales_count, s.gross_sales, s.vat_amount,
       s.net_ex_vat - COALESCE(r.returns_ex_vat, 0) AS net_sales_ex_vat
  FROM le
  JOIN s ON s.tenant_id = le.tenant_id AND s.legal_entity_id = le.legal_entity_id
  LEFT JOIN r ON r.tenant_id = s.tenant_id AND r.legal_entity_id = s.legal_entity_id
             AND r.period = s.period AND r.currency_code = s.currency_code;
GRANT SELECT ON purchasing.v_franchise_sales_basis TO app_user, app_readonly, app_platform;

-- +goose Down
DROP VIEW IF EXISTS purchasing.v_franchise_sales_basis;
DROP TRIGGER IF EXISTS trg_intercompany_docs ON inventory.stock_transfers;
DROP FUNCTION IF EXISTS purchasing.tg_transfer_shipped();
DROP FUNCTION IF EXISTS purchasing.create_intercompany_docs(uuid);
DROP TABLE IF EXISTS purchasing.intercompany_documents CASCADE;
