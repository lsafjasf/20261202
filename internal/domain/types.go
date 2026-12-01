package domain

import "time"

// Status values for an invoice over its review lifecycle.
const (
	StatusPending      = "pending"       // uploaded, checks produced issues, no human decision yet
	StatusAccepted     = "accepted"      // human accepted (possibly with notes)
	StatusRejected     = "rejected"      // human rejected
	StatusNeedsRecheck = "needs_recheck" // previously decided, but a later re-check opened new issues
)

// Issue states. Issues are never deleted: re-checks resolve old ones and open new ones.
const (
	IssueOpen     = "open"
	IssueResolved = "resolved"
)

// Decision values recorded by a reviewer.
const (
	DecisionAccept = "accept"
	DecisionReject = "reject"
)

// Check codes are stable identifiers for rule results, used for reconciliation.
const (
	CheckParse          = "parse"
	CheckMerchantKnown  = "merchant_known"
	CheckMerchantStatus = "merchant_status"
	CheckDateRange      = "date_range"
	CheckFutureDate     = "date_future"
	CheckAmountPositive = "amount_positive"
	CheckPolicyAmount   = "policy_amount_limit"
	CheckSupplierAmount = "supplier_amount_limit"
	CheckSupplierExpiry = "supplier_contract_expiry"
	CheckDuplicate      = "duplicate"
)

type Supplier struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Aliases        []string  `json:"aliases"`
	Status         string    `json:"status"` // active | suspended
	DailyLimit     float64   `json:"dailyLimit"`
	ContractExpiry string    `json:"contractExpiry"` // YYYY-MM-DD, empty means no expiry
	Version        int       `json:"version"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Policy struct {
	ID              string    `json:"id"`
	Version         int       `json:"version"`
	MinAmount       float64   `json:"minAmount"`
	MaxAmount       float64   `json:"maxAmount"`
	AllowedDateDays int       `json:"allowedDateDays"` // invoice date must be within N days before today
	Notes           string    `json:"notes"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Invoice struct {
	ID          string    `json:"id"`
	RawText     string    `json:"rawText"`
	Merchant    string    `json:"merchant"`
	Amount      float64   `json:"amount"`
	Currency    string    `json:"currency"`
	InvoiceDate string    `json:"invoiceDate"` // YYYY-MM-DD
	InvoiceNo   string    `json:"invoiceNo"`
	ParseOK     bool      `json:"parseOk"`
	ParseError  string    `json:"parseError,omitempty"`
	Status      string    `json:"status"`
	MatchedTo   string    `json:"matchedTo,omitempty"` // supplier id at latest check
	PolicyVer   int       `json:"policyVersion"`
	SupplierVer int       `json:"supplierVersion"`
	UploadedAt  time.Time `json:"uploadedAt"`
	LastCheckAt time.Time `json:"lastCheckAt"`
	Issues      []Issue   `json:"issues"`
	ReviewLog   []Review  `json:"reviews"`
}

type Issue struct {
	ID            string    `json:"id"`
	Code          string    `json:"code"`
	Field         string    `json:"field"`
	Message       string    `json:"message"`
	Status        string    `json:"status"`
	RelatedIDs    []string  `json:"relatedIds,omitempty"`
	PolicyVer     int       `json:"policyVersion"`
	SupplierVer   int       `json:"supplierVersion"`
	OpenedAt      time.Time `json:"openedAt"`
	ResolvedAt    time.Time `json:"resolvedAt,omitempty"`
	ResolveReason string    `json:"resolveReason,omitempty"`
}

type Review struct {
	ID          string    `json:"id"`
	Decision    string    `json:"decision"`
	Reviewer    string    `json:"reviewer"`
	Note        string    `json:"note"`
	At          time.Time `json:"at"`
	PolicyVer   int       `json:"policyVersion"`
	SupplierVer int       `json:"supplierVersion"`
	// Evidence is an immutable snapshot of everything the decision relied on.
	Evidence ReviewEvidence `json:"evidence"`
}

type ReviewEvidence struct {
	InvoiceSnapshot Invoice    `json:"invoiceSnapshot"`
	PolicySnapshot  Policy     `json:"policySnapshot"`
	Suppliers       []Supplier `json:"suppliers"`
	OpenIssueIDs    []string   `json:"openIssueIds"`
}

type StoreData struct {
	Invoices  []Invoice  `json:"invoices"`
	Suppliers []Supplier `json:"suppliers"`
	Policies  []Policy   `json:"policies"`
	Counters  Counters   `json:"counters"`
}

// Normalize ensures slice fields always serialize as arrays rather than null.
func (d *StoreData) Normalize() {
	if d.Invoices == nil {
		d.Invoices = []Invoice{}
	}
	if d.Suppliers == nil {
		d.Suppliers = []Supplier{}
	}
	if d.Policies == nil {
		d.Policies = []Policy{}
	}
	for i := range d.Invoices {
		if d.Invoices[i].Issues == nil {
			d.Invoices[i].Issues = []Issue{}
		}
		if d.Invoices[i].ReviewLog == nil {
			d.Invoices[i].ReviewLog = []Review{}
		}
		for j := range d.Invoices[i].Issues {
			if d.Invoices[i].Issues[j].RelatedIDs == nil {
				d.Invoices[i].Issues[j].RelatedIDs = []string{}
			}
		}
		for j := range d.Invoices[i].ReviewLog {
			if d.Invoices[i].ReviewLog[j].Evidence.OpenIssueIDs == nil {
				d.Invoices[i].ReviewLog[j].Evidence.OpenIssueIDs = []string{}
			}
			if d.Invoices[i].ReviewLog[j].Evidence.Suppliers == nil {
				d.Invoices[i].ReviewLog[j].Evidence.Suppliers = []Supplier{}
			}
		}
	}
}

type Counters struct {
	Invoice  int `json:"invoice"`
	Issue    int `json:"issue"`
	Review   int `json:"review"`
	Supplier int `json:"supplier"`
	Policy   int `json:"policy"`
}

func (d *StoreData) OpenIssueCount() int {
	count := 0
	for _, inv := range d.Invoices {
		for _, iss := range inv.Issues {
			if iss.Status == IssueOpen {
				count++
			}
		}
	}
	return count
}
