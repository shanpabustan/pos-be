// Package model: sales entities. Monetary values are decimal strings in JSON.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type TenderType struct {
	ID                uuid.UUID `json:"id" gorm:"column:id"`
	Code              string    `json:"code" gorm:"column:code"`
	Name              string    `json:"name" gorm:"column:name"`
	Kind              string    `json:"kind" gorm:"column:kind"`
	CurrencyCode      *string   `json:"currency_code" gorm:"column:currency_code"`
	RequiresReference bool      `json:"requires_reference" gorm:"column:requires_reference"`
	OpensDrawer       bool      `json:"opens_drawer" gorm:"column:opens_drawer"`
	AllowsChange      bool      `json:"allows_change" gorm:"column:allows_change"`
	IsForeignCurrency bool      `json:"is_foreign_currency" gorm:"column:is_foreign_currency"`
	SortOrder         int       `json:"sort_order" gorm:"column:sort_order"`
	Status            string    `json:"status" gorm:"column:status"`
	Version           int       `json:"version" gorm:"column:version"`
}

type CashSession struct {
	ID           uuid.UUID        `json:"id" gorm:"column:id"`
	TerminalID   uuid.UUID        `json:"terminal_id" gorm:"column:terminal_id"`
	LocationID   uuid.UUID        `json:"location_id" gorm:"column:location_id"`
	BusinessDate time.Time        `json:"business_date" gorm:"column:business_date"`
	CurrencyCode string           `json:"currency_code" gorm:"column:currency_code"`
	OpenedBy     uuid.UUID        `json:"opened_by" gorm:"column:opened_by"`
	OpenedAt     time.Time        `json:"opened_at" gorm:"column:opened_at"`
	OpeningFloat decimal.Decimal  `json:"opening_float" gorm:"column:opening_float"`
	ClosedAt     *time.Time       `json:"closed_at" gorm:"column:closed_at"`
	ExpectedCash *decimal.Decimal `json:"expected_cash" gorm:"column:expected_cash"`
	CountedCash  *decimal.Decimal `json:"counted_cash" gorm:"column:counted_cash"`
	Variance     *decimal.Decimal `json:"variance" gorm:"column:variance"`
	Status       string           `json:"status" gorm:"column:status"`
	Notes        *string          `json:"notes" gorm:"column:notes"`
	// live expected cash for open sessions
	ExpectedNow decimal.Decimal `json:"expected_now" gorm:"column:expected_now"`
	Movements   []CashMovement  `json:"movements,omitempty" gorm:"-"`
}

type CashMovement struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	CurrencyCode  string          `json:"currency_code" gorm:"column:currency_code"`
	MovementType  string          `json:"movement_type" gorm:"column:movement_type"`
	Amount        decimal.Decimal `json:"amount" gorm:"column:amount"`
	Reason        *string         `json:"reason" gorm:"column:reason"`
	SourceDocType *string         `json:"source_doc_type" gorm:"column:source_doc_type"`
	SourceDocID   *uuid.UUID      `json:"source_doc_id" gorm:"column:source_doc_id"`
	CreatedAt     time.Time       `json:"created_at" gorm:"column:created_at"`
}

type Sale struct {
	ID                  uuid.UUID       `json:"id" gorm:"column:id"`
	BusinessDate        time.Time       `json:"business_date" gorm:"column:business_date"`
	LocationID          uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	TerminalID          *uuid.UUID      `json:"terminal_id" gorm:"column:terminal_id"`
	CashSessionID       *uuid.UUID      `json:"cash_session_id" gorm:"column:cash_session_id"`
	CashierMembershipID *uuid.UUID      `json:"cashier_membership_id" gorm:"column:cashier_membership_id"`
	CustomerID          *uuid.UUID      `json:"customer_id" gorm:"column:customer_id"`
	Channel             string          `json:"channel" gorm:"column:channel"`
	DocType             string          `json:"doc_type" gorm:"column:doc_type"`
	DocNo               string          `json:"doc_no" gorm:"column:doc_no"`
	ClientTxnID         uuid.UUID       `json:"client_txn_id" gorm:"column:client_txn_id"`
	Status              string          `json:"status" gorm:"column:status"`
	CurrencyCode        string          `json:"currency_code" gorm:"column:currency_code"`
	Subtotal            decimal.Decimal `json:"subtotal" gorm:"column:subtotal"`
	DiscountTotal       decimal.Decimal `json:"discount_total" gorm:"column:discount_total"`
	TaxTotal            decimal.Decimal `json:"tax_total" gorm:"column:tax_total"`
	Total               decimal.Decimal `json:"total" gorm:"column:total"`
	TotalBase           decimal.Decimal `json:"total_base" gorm:"column:total_base"`
	PaidTotal           decimal.Decimal `json:"paid_total" gorm:"column:paid_total"`
	ChangeTotal         decimal.Decimal `json:"change_total" gorm:"column:change_total"`
	VatableSales        decimal.Decimal `json:"vatable_sales" gorm:"column:vatable_sales"`
	VatExemptSales      decimal.Decimal `json:"vat_exempt_sales" gorm:"column:vat_exempt_sales"`
	ZeroRatedSales      decimal.Decimal `json:"zero_rated_sales" gorm:"column:zero_rated_sales"`
	VatAmount           decimal.Decimal `json:"vat_amount" gorm:"column:vat_amount"`
	CostTotal           decimal.Decimal `json:"cost_total" gorm:"column:cost_total"`
	IsOffline           bool            `json:"is_offline" gorm:"column:is_offline"`
	PriceMismatch       bool            `json:"price_mismatch" gorm:"column:price_mismatch"`
	CapturedAt          time.Time       `json:"captured_at" gorm:"column:captured_at"`
	VoidReason          *string         `json:"void_reason" gorm:"column:void_reason"`
	VoidedAt            *time.Time      `json:"voided_at" gorm:"column:voided_at"`
	CreatedAt           time.Time       `json:"created_at" gorm:"column:created_at"`

	Lines     []SaleLine     `json:"lines,omitempty" gorm:"-"`
	Discounts []SaleDiscount `json:"discounts,omitempty" gorm:"-"`
	Taxes     []SaleTax      `json:"taxes,omitempty" gorm:"-"`
	Payments  []Payment      `json:"payments,omitempty" gorm:"-"`
}

type SaleLine struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	LineNo        int             `json:"line_no" gorm:"column:line_no"`
	ParentLineID  *uuid.UUID      `json:"parent_line_id" gorm:"column:parent_line_id"`
	LineType      string          `json:"line_type" gorm:"column:line_type"`
	VariantID     *uuid.UUID      `json:"variant_id" gorm:"column:variant_id"`
	SKU           *string         `json:"sku" gorm:"column:sku"`
	Name          string          `json:"name" gorm:"column:name"`
	UomID         *uuid.UUID      `json:"uom_id" gorm:"column:uom_id"`
	Qty           decimal.Decimal `json:"qty" gorm:"column:qty"`
	UnitPrice     decimal.Decimal `json:"unit_price" gorm:"column:unit_price"`
	PriceMismatch bool            `json:"price_mismatch" gorm:"column:price_mismatch"`
	Gross         decimal.Decimal `json:"gross" gorm:"column:gross"`
	DiscountTotal decimal.Decimal `json:"discount_total" gorm:"column:discount_total"`
	Net           decimal.Decimal `json:"net" gorm:"column:net"`
	TaxBucket     string          `json:"tax_bucket" gorm:"column:tax_bucket"`
	TaxTotal      decimal.Decimal `json:"tax_total" gorm:"column:tax_total"`
	LineTotal     decimal.Decimal `json:"line_total" gorm:"column:line_total"`
	CostTotal     decimal.Decimal `json:"cost_total" gorm:"column:cost_total"`
	ReturnedQty   decimal.Decimal `json:"returned_qty" gorm:"column:returned_qty"`
	LotID         *uuid.UUID      `json:"lot_id" gorm:"column:lot_id"`
	SerialID      *uuid.UUID      `json:"serial_id" gorm:"column:serial_id"`
}

type SaleDiscount struct {
	SaleLineID     uuid.UUID       `json:"sale_line_id" gorm:"column:sale_line_id"`
	DiscountTypeID *uuid.UUID      `json:"discount_type_id" gorm:"column:discount_type_id"`
	PromotionID    *uuid.UUID      `json:"promotion_id" gorm:"column:promotion_id"`
	CouponID       *uuid.UUID      `json:"coupon_id" gorm:"column:coupon_id"`
	Code           *string         `json:"code" gorm:"column:code"`
	Amount         decimal.Decimal `json:"amount" gorm:"column:amount"`
	TaxEffect      string          `json:"tax_effect" gorm:"column:tax_effect"`
	Captured       pgtype.JSON     `json:"captured" gorm:"column:captured"`
}

type SaleTax struct {
	TaxCode      *string          `json:"tax_code" gorm:"column:tax_code"`
	Rate         *decimal.Decimal `json:"rate" gorm:"column:rate"`
	ReportBucket string           `json:"report_bucket" gorm:"column:report_bucket"`
	TaxableBase  decimal.Decimal  `json:"taxable_base" gorm:"column:taxable_base"`
	TaxAmount    decimal.Decimal  `json:"tax_amount" gorm:"column:tax_amount"`
}

type Payment struct {
	LineNo       int             `json:"line_no" gorm:"column:line_no"`
	TenderTypeID uuid.UUID       `json:"tender_type_id" gorm:"column:tender_type_id"`
	TenderKind   string          `json:"tender_kind" gorm:"column:tender_kind"`
	CurrencyCode string          `json:"currency_code" gorm:"column:currency_code"`
	Amount       decimal.Decimal `json:"amount" gorm:"column:amount"`
	FxRate       decimal.Decimal `json:"fx_rate" gorm:"column:fx_rate"`
	AmountLocal  decimal.Decimal `json:"amount_local" gorm:"column:amount_local"`
	ChangeGiven  decimal.Decimal `json:"change_given" gorm:"column:change_given"`
	Reference    *string         `json:"reference" gorm:"column:reference"`
	CardLast4    *string         `json:"card_last4" gorm:"column:card_last4"`
	Status       string          `json:"status" gorm:"column:status"`
}

type Return struct {
	ID                   uuid.UUID       `json:"id" gorm:"column:id"`
	BusinessDate         time.Time       `json:"business_date" gorm:"column:business_date"`
	LocationID           uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	TerminalID           *uuid.UUID      `json:"terminal_id" gorm:"column:terminal_id"`
	OriginalSaleID       uuid.UUID       `json:"original_sale_id" gorm:"column:original_sale_id"`
	OriginalBusinessDate time.Time       `json:"original_business_date" gorm:"column:original_business_date"`
	DocNo                string          `json:"doc_no" gorm:"column:doc_no"`
	Reason               string          `json:"reason" gorm:"column:reason"`
	CurrencyCode         string          `json:"currency_code" gorm:"column:currency_code"`
	RefundTotal          decimal.Decimal `json:"refund_total" gorm:"column:refund_total"`
	TaxTotal             decimal.Decimal `json:"tax_total" gorm:"column:tax_total"`
	CreatedAt            time.Time       `json:"created_at" gorm:"column:created_at"`
	Lines                []ReturnLine    `json:"lines,omitempty" gorm:"-"`
}

type ReturnLine struct {
	OriginalLineID uuid.UUID       `json:"original_line_id" gorm:"column:original_line_id"`
	VariantID      *uuid.UUID      `json:"variant_id" gorm:"column:variant_id"`
	Qty            decimal.Decimal `json:"qty" gorm:"column:qty"`
	RefundAmount   decimal.Decimal `json:"refund_amount" gorm:"column:refund_amount"`
	TaxAmount      decimal.Decimal `json:"tax_amount" gorm:"column:tax_amount"`
	Restock        bool            `json:"restock" gorm:"column:restock"`
}

type SyncBatch struct {
	ID         uuid.UUID   `json:"id" gorm:"column:id"`
	TerminalID uuid.UUID   `json:"terminal_id" gorm:"column:terminal_id"`
	BatchID    uuid.UUID   `json:"batch_id" gorm:"column:batch_id"`
	ReceivedAt time.Time   `json:"received_at" gorm:"column:received_at"`
	ItemCount  int         `json:"item_count" gorm:"column:item_count"`
	Accepted   int         `json:"accepted" gorm:"column:accepted"`
	Duplicates int         `json:"duplicates" gorm:"column:duplicates"`
	Rejected   int         `json:"rejected" gorm:"column:rejected"`
	Errors     pgtype.JSON `json:"errors" gorm:"column:errors"`
	Results    pgtype.JSON `json:"results" gorm:"column:results"`
}

type FiscalCounters struct {
	TerminalID            uuid.UUID       `json:"terminal_id" gorm:"column:terminal_id"`
	AccumulatedGrandTotal decimal.Decimal `json:"accumulated_grand_total" gorm:"column:accumulated_grand_total"`
	LastInvoiceNo         *string         `json:"last_invoice_no" gorm:"column:last_invoice_no"`
	LastReturnNo          *string         `json:"last_return_no" gorm:"column:last_return_no"`
	SalesCount            int64           `json:"sales_count" gorm:"column:sales_count"`
	VoidCount             int64           `json:"void_count" gorm:"column:void_count"`
	VoidAmount            decimal.Decimal `json:"void_amount" gorm:"column:void_amount"`
	ReturnCount           int64           `json:"return_count" gorm:"column:return_count"`
	ReturnAmount          decimal.Decimal `json:"return_amount" gorm:"column:return_amount"`
	ZCounter              int             `json:"z_counter" gorm:"column:z_counter"`
	LastZAt               *time.Time      `json:"last_z_at" gorm:"column:last_z_at"`
}

type Reading struct {
	ID                 uuid.UUID       `json:"id" gorm:"column:id"`
	ReadingType        string          `json:"reading_type" gorm:"column:reading_type"`
	TerminalID         uuid.UUID       `json:"terminal_id" gorm:"column:terminal_id"`
	BusinessDate       time.Time       `json:"business_date" gorm:"column:business_date"`
	CashSessionID      *uuid.UUID      `json:"cash_session_id" gorm:"column:cash_session_id"`
	ReadingNo          *int            `json:"reading_no" gorm:"column:reading_no"`
	CurrencyCode       string          `json:"currency_code" gorm:"column:currency_code"`
	BeginningInvoiceNo *string         `json:"beginning_invoice_no" gorm:"column:beginning_invoice_no"`
	EndingInvoiceNo    *string         `json:"ending_invoice_no" gorm:"column:ending_invoice_no"`
	SalesCount         int             `json:"sales_count" gorm:"column:sales_count"`
	GrossSales         decimal.Decimal `json:"gross_sales" gorm:"column:gross_sales"`
	DiscountTotal      decimal.Decimal `json:"discount_total" gorm:"column:discount_total"`
	NetSales           decimal.Decimal `json:"net_sales" gorm:"column:net_sales"`
	VatableSales       decimal.Decimal `json:"vatable_sales" gorm:"column:vatable_sales"`
	VatExemptSales     decimal.Decimal `json:"vat_exempt_sales" gorm:"column:vat_exempt_sales"`
	ZeroRatedSales     decimal.Decimal `json:"zero_rated_sales" gorm:"column:zero_rated_sales"`
	VatAmount          decimal.Decimal `json:"vat_amount" gorm:"column:vat_amount"`
	VoidCount          int             `json:"void_count" gorm:"column:void_count"`
	VoidAmount         decimal.Decimal `json:"void_amount" gorm:"column:void_amount"`
	ReturnCount        int             `json:"return_count" gorm:"column:return_count"`
	ReturnAmount       decimal.Decimal `json:"return_amount" gorm:"column:return_amount"`
	DiscountsByType    pgtype.JSON     `json:"discounts_by_type" gorm:"column:discounts_by_type"`
	Tenders            pgtype.JSON     `json:"tenders" gorm:"column:tenders"`
	AgtBefore          decimal.Decimal `json:"agt_before" gorm:"column:agt_before"`
	AgtAfter           decimal.Decimal `json:"agt_after" gorm:"column:agt_after"`
	GeneratedAt        time.Time       `json:"generated_at" gorm:"column:generated_at"`
}
