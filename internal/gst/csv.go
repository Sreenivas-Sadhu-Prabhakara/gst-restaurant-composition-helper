package gst

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

var salesHeader = []string{"date", "channel", "category", "amount", "tax_inclusive", "aggregator", "aggregator_gstin", "recipient_gstin", "note"}

// WriteSalesCSV writes the sales register as a spreadsheet, amounts in rupees.
func WriteSalesCSV(w io.Writer, sales []Sale) error {
	out := csv.NewWriter(w)
	if err := out.Write(salesHeader); err != nil {
		return err
	}
	for _, s := range sales {
		inclusive := "no"
		if s.TaxInclusive {
			inclusive = "yes"
		}
		if err := out.Write([]string{s.Date, string(s.Channel), string(s.Category), s.Amount.Plain(), inclusive,
			s.Aggregator, s.AggregatorGSTIN, s.RecipientGSTIN, safeCell(s.Note)}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// safeCell stops a note that starts with =, +, - or @ being run as a formula
// when the file is opened in a spreadsheet.
func safeCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@", rune(v[0])) {
		return "'" + v
	}
	return v
}

// ReadSalesCSV reads a sales spreadsheet in the layout WriteSalesCSV writes,
// columns in any order. A bad row is skipped with a warning naming its line,
// rather than refusing the whole file. operatorPays is Treatment.OperatorPays.
func ReadSalesCSV(r io.Reader, operatorPays bool) ([]Sale, []string, error) {
	in := csv.NewReader(r)
	in.FieldsPerRecord = -1
	in.TrimLeadingSpace = true
	header, err := in.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil, errors.New("the file is empty")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("could not read the header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	for _, need := range []string{"date", "amount"} {
		if _, ok := col[need]; !ok {
			return nil, nil, fmt.Errorf("the file has no %q column", need)
		}
	}
	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}

	var sales []Sale
	var warnings []string
	for line := 2; ; line++ {
		rec, err := in.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		amount, err := ParseRupees(get(rec, "amount"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		inclusive := strings.ToLower(get(rec, "tax_inclusive"))
		s := Sale{
			Date: get(rec, "date"), Channel: Channel(strings.ToLower(get(rec, "channel"))),
			Category: Category(strings.ToLower(get(rec, "category"))), Amount: amount,
			TaxInclusive: inclusive == "yes" || inclusive == "y" || inclusive == "true" || inclusive == "1",
			Aggregator:   get(rec, "aggregator"), AggregatorGSTIN: get(rec, "aggregator_gstin"),
			RecipientGSTIN: get(rec, "recipient_gstin"), Note: strings.TrimPrefix(get(rec, "note"), "'"),
		}
		cleaned, err := s.clean(operatorPays)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		sales = append(sales, cleaned)
	}
	return sales, warnings, nil
}

// WriteSummaryCSV writes a period's return figures as a spreadsheet.
func WriteSummaryCSV(w io.Writer, s Summary) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"period", s.Period, "", "", "", ""},
		{"treatment", s.Treatment.Headline, "", "", "", ""},
		{"form", "table", "what", "value", "cgst", "sgst"},
	}
	for _, r := range s.Returns {
		rows = append(rows, []string{r.Form, r.Table, r.What, r.Value.Plain(), r.CGST.Plain(), r.SGST.Plain()})
	}
	for _, b := range s.B2B {
		rows = append(rows, []string{"GSTR-1 detail", "B2B " + b.GSTIN, fmt.Sprintf("%d invoice(s)", b.Invoices), b.Value.Plain(), b.CGST.Plain(), b.SGST.Plain()})
	}
	for _, e := range s.ECO {
		// Empty where the operator pays it, or where it is part of the composition turnover above.
		cgst, sgst := "", ""
		if !s.Treatment.OperatorPays && s.Treatment.Scheme != Composition {
			cgst, sgst = e.CGST.Plain(), e.SGST.Plain()
		}
		rows = append(rows, []string{"GSTR-1 detail", "ECO " + e.GSTIN, e.Operator, e.Value.Plain(), cgst, sgst})
	}
	for _, d := range s.Dues {
		rows = append(rows, []string{"due", d.Form, d.What, d.Date, "", ""})
	}
	for _, warn := range s.Warnings {
		rows = append(rows, []string{"warning", "", warn, "", "", ""})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	return out.Error()
}
