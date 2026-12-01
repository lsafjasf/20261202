package check

import (
	"fmt"
	"time"

	"invoiceaudit/internal/domain"
)

type descriptor struct {
	code       string
	field      string
	message    string
	relatedIDs []string
}

func matchSupplier(suppliers []domain.Supplier, merchant string) *domain.Supplier {
	for i := range suppliers {
		sup := &suppliers[i]
		if sup.Name == merchant {
			return sup
		}
		for _, alias := range sup.Aliases {
			if alias == merchant {
				return sup
			}
		}
	}
	return nil
}

// evaluate runs every applicable rule against one invoice and returns the
// fresh set of issue descriptors. Duplicate and daily-limit rules need the
// whole invoice collection for cross-record comparison.
func evaluate(data *domain.StoreData, inv *domain.Invoice, now time.Time) []descriptor {
	var out []descriptor

	if !inv.ParseOK {
		out = append(out, descriptor{
			code:    domain.CheckParse,
			field:   "rawText",
			message: firstNonEmpty(inv.ParseError, "发票文本无法解析为结构化字段"),
		})
		return out
	}

	policy := currentPolicy(data)
	sup := matchSupplier(data.Suppliers, inv.Merchant)

	if sup == nil {
		out = append(out, descriptor{
			code:    domain.CheckMerchantKnown,
			field:   "merchant",
			message: fmt.Sprintf("商户 %q 不在已登记供应商名录中", inv.Merchant),
		})
	} else {
		inv.MatchedTo = sup.ID
		if sup.Status != "active" {
			out = append(out, descriptor{
				code:    domain.CheckMerchantStatus,
				field:   "merchant",
				message: fmt.Sprintf("供应商 %s 当前状态为 %s，不可报销", sup.Name, sup.Status),
			})
		}
		if sup.ContractExpiry != "" {
			if expiry, err := time.Parse("2006-01-02", sup.ContractExpiry); err == nil {
				if invDate, err := time.Parse("2006-01-02", inv.InvoiceDate); err == nil && invDate.After(expiry) {
					out = append(out, descriptor{
						code:    domain.CheckSupplierExpiry,
						field:   "invoiceDate",
						message: fmt.Sprintf("开票日期 %s 晚于供应商合同到期日 %s", inv.InvoiceDate, sup.ContractExpiry),
					})
				}
			}
		}
	}

	if inv.Amount <= 0 {
		out = append(out, descriptor{
			code:    domain.CheckAmountPositive,
			field:   "amount",
			message: fmt.Sprintf("发票金额必须为正数，当前为 %.2f", inv.Amount),
		})
	} else {
		if inv.Amount < policy.MinAmount || inv.Amount > policy.MaxAmount {
			out = append(out, descriptor{
				code:    domain.CheckPolicyAmount,
				field:   "amount",
				message: fmt.Sprintf("金额 %.2f 超出政策 v%d 允许范围 %.2f ~ %.2f", inv.Amount, policy.Version, policy.MinAmount, policy.MaxAmount),
			})
		}
	}

	if invDate, err := time.Parse("2006-01-02", inv.InvoiceDate); err != nil {
		out = append(out, descriptor{
			code:    domain.CheckDateRange,
			field:   "invoiceDate",
			message: fmt.Sprintf("开票日期 %q 格式无效，应为 YYYY-MM-DD", inv.InvoiceDate),
		})
	} else {
		today := truncateDay(now)
		if invDate.After(today) {
			out = append(out, descriptor{
				code:    domain.CheckFutureDate,
				field:   "invoiceDate",
				message: fmt.Sprintf("开票日期 %s 晚于当前日期，疑似未来发票", inv.InvoiceDate),
			})
		} else if policy.AllowedDateDays > 0 {
			oldest := today.AddDate(0, 0, -policy.AllowedDateDays)
			if invDate.Before(oldest) {
				out = append(out, descriptor{
					code:    domain.CheckDateRange,
					field:   "invoiceDate",
					message: fmt.Sprintf("开票日期 %s 超出政策 v%d 规定的 %d 天报销窗口", inv.InvoiceDate, policy.Version, policy.AllowedDateDays),
				})
			}
		}
	}

	out = append(out, duplicateDescriptors(data, inv)...)
	out = append(out, dailyLimitDescriptors(data, inv, sup)...)
	return out
}

func duplicateDescriptors(data *domain.StoreData, inv *domain.Invoice) []descriptor {
	var matches []string
	for i := range data.Invoices {
		other := &data.Invoices[i]
		if other.ID == inv.ID || !other.ParseOK {
			continue
		}
		sameNo := inv.InvoiceNo != "" && other.InvoiceNo == inv.InvoiceNo
		sameTriplet := other.Merchant == inv.Merchant && other.Amount == inv.Amount && other.InvoiceDate == inv.InvoiceDate
		if sameNo || sameTriplet {
			matches = append(matches, other.ID)
		}
	}
	if len(matches) == 0 {
		return nil
	}
	return []descriptor{{
		code:       domain.CheckDuplicate,
		field:      "invoiceNo",
		message:    fmt.Sprintf("检测到与 %d 张已存在发票重复（同发票号或同商户/金额/日期）", len(matches)),
		relatedIDs: matches,
	}}
}

func dailyLimitDescriptors(data *domain.StoreData, inv *domain.Invoice, sup *domain.Supplier) []descriptor {
	if sup == nil || sup.DailyLimit <= 0 || inv.Amount <= 0 {
		return nil
	}
	var total float64
	var members []string
	for i := range data.Invoices {
		other := &data.Invoices[i]
		if other.ParseOK && other.MatchedTo == sup.ID && other.InvoiceDate == inv.InvoiceDate {
			total += other.Amount
			members = append(members, other.ID)
		}
	}
	if total <= sup.DailyLimit {
		return nil
	}
	return []descriptor{{
		code:       domain.CheckSupplierAmount,
		field:      "amount",
		message:    fmt.Sprintf("供应商 %s 在 %s 的发票合计 %.2f 超过日限额 %.2f", sup.Name, inv.InvoiceDate, total, sup.DailyLimit),
		relatedIDs: members,
	}}
}

func truncateDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
