# GST Restaurant & Composition Helper

A free, single-binary tool for Indian restaurants, dhabas, eateries, caterers and cloud kitchens. It tells you which GST treatment applies to you, checks whether the composition scheme is open to you, works out each month's liability (Swiggy and Zomato sales are handled under section 9(5)), and gives you the figures for **GSTR-1, GSTR-3B or CMP-08**.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, a set of free, open-source tools for small businesses. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/gst-restaurant-composition-helper/>

## What it does

- **Your treatment.** Pick a standalone restaurant, cloud kitchen, hotel restaurant or outdoor catering, registered under the regular scheme or composition. The tool gives you the rate, whether you can claim input tax credit, and whether you issue a tax invoice or a bill of supply. Every answer cites its rule. Air-conditioning has not changed the rate since 15 November 2017.
- **Composition eligibility.** It tests last year's turnover, this year's turnover so far (from your sales register), liquor, inter-State supplies and the limit on other services. Each condition gets a tick or a cross and cites its section. It also says whether you need to register at all.
- **Regular versus composition on the same takings.** Regular 5% is already inside the price the customer pays. Composition 5% is charged on the whole amount, so at the same rate composition costs slightly *more* tax. What it saves is returns.
- **A monthly (or quarterly) summary** built from a sales register of day totals by channel:
  - CGST and SGST owed
  - B2B sales grouped by customer GSTIN
  - aggregator sales reported but not taxed again
  - liquor shown as non-GST
  - input tax credit set off at the 18% rate
  - due dates and a CSV download
- **A bill checker.** It flags 18% charged by a 5% restaurant, under-charging, and a composition business collecting any GST at all.
- **CSV import and export** of the sales register. A bad line is skipped and named.

## Who it's for

Restaurant and food-service owners in India who keep their own GST books or prepare figures for an accountant: standalone restaurants, dhabas, small eateries, caterers and cloud kitchens.

## The named rules it implements

| Rule | Instrument | In the tool |
| --- | --- | --- |
| Restaurant service other than in specified premises: 5%, no input tax credit; AC/non-AC distinction removed from 15 Nov 2017 | Notification No. 11/2017-Central Tax (Rate), as amended | Default 5%, **editable — check current rules** |
| Restaurant service in specified premises: 18% with credit; specified premises = any accommodation unit above ₹7,500/day in the preceding FY, or declared (from 1 Apr 2025) | Same notification, as amended | Defaults 18% and ₹7,500, **editable** |
| Outdoor catering outside specified premises: 5%, no credit | Same notification, as amended | Default 5% |
| E-commerce operator pays the tax on restaurant service supplied through it (from 1 Jan 2022) | CGST Act 2017, s. 9(5) | Aggregator sales reported, not taxed by the restaurant |
| Alcoholic liquor for human consumption is outside GST | CGST Act 2017, s. 9(1) | Liquor kept out of tax and reported as non-GST |
| Composition for restaurant service: 5% of turnover (2.5% CGST + 2.5% SGST); turnover threshold ₹1.5 crore | CGST Act 2017, s. 10(1)(b); CGST Rules 2017, r. 7 | Defaults **editable** (lower threshold in some special category States) |
| Other services under composition up to 10% of last year's turnover or ₹5 lakh, whichever is higher | CGST Act 2017, s. 10(1), second proviso | Checked |
| No composition with non-taxable supplies or inter-State outward supplies | CGST Act 2017, s. 10(2)(b), (c) | Checked |
| Composition lapses when turnover crosses the threshold during the year | CGST Act 2017, s. 10(3) | Checked against the register |
| Composition business may not collect tax or claim credit | CGST Act 2017, s. 10(4) | Bill of supply; bill checker flags any GST charged |
| Registration threshold for a supplier of services | CGST Act 2017, s. 22 | Default ₹20 lakh, **editable** |
| Order of using input tax credit (IGST first; CGST and SGST never cross) | CGST Act 2017, s. 49(5); CGST Rules 2017, r. 88A | Set-off at the 18% rate |
| Service charge cannot be compulsory | CCPA guidelines on service charge, July 2022 | Note in the bill checker |

GSTR-1, GSTR-3B and CMP-08 due days default to the 11th, 20th and 18th of the following month. They are editable: check current rules.

## Install and run

Go 1.25 or later, standard library only:

```sh
go build -o gst-restaurant-composition-helper .
./gst-restaurant-composition-helper        # open http://127.0.0.1:8080/
./gst-restaurant-composition-helper -addr 127.0.0.1:8137 -data ~/gst.json
go test ./...
```

Everything is stored in one JSON file (`-data`, default `./gst-restaurant-composition-helper-data.json`). Only your user account can read it, and it is written atomically. The tool binds to loopback and makes **no outbound network call**. It files nothing; you copy the figures into the GST portal yourself.

Layout: `internal/gst/` holds the rules (pure functions, tested). `server.go` and `store.go` hold the local JSON API and the data file. `web/` is the embedded interface. `docs/` is the GitHub Pages explainer.

## Scope and accuracy

- **Not tax advice.** Rates, thresholds and due days change by notification, so each one is a parameter you can edit in the tool. Form table references (GSTR-1 tables 4A/7/8/14, GSTR-3B 3.1(a)/3.1(e)/3.1.1(ii)/4(A)/6.1) follow the forms as we understand them. Check the current form before you copy a figure.
- **Intra-State only.** There is no IGST output. A business with inter-State supplies is flagged, not computed.
- **Not covered:**
  - reverse-charge liabilities (for example on rent)
  - State excise or VAT on liquor
  - ice-cream parlours and other special supplies
  - credit notes
  - e-invoicing
  - QRMP quarterly filing (monthly due days only)
  - GSTR-4 and annual returns
  - a running credit ledger across months: type in any credit carried forward yourself
- **Aggregator plus composition** is shown as a caution to confirm with a tax adviser, not a ruling. Under composition, aggregator sales are left out of composition turnover because the operator pays the tax on them.
- **The other-services test** uses last year's whole turnover as its base. The Act says turnover in the State; for a single-State restaurant the two are the same.
- **The regular-versus-composition comparison** uses last year's turnover as the takings and ignores the input tax credit available at the 18% rate.
- **GSTIN checks** verify the shape and the check character offline. They cannot confirm that a GSTIN is registered.
- Money is held in integer paise throughout. Rounding is half up, per tax head.

## Licence

MIT. See [LICENSE](LICENSE).
