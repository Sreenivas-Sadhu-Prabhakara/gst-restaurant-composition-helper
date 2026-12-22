# GST Restaurant & Composition Helper

A free, single-binary tool for Indian restaurants, dhabas, eateries, caterers and cloud kitchens. It tells you which GST treatment applies to you, checks whether the composition scheme is open to you, works out each month's liability (Swiggy and Zomato sales follow section 9(5): the operator pays the GST, except for a restaurant at specified premises), and gives you the figures for **GSTR-1, GSTR-3B or CMP-08**.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, a set of free, open-source tools for small businesses. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/gst-restaurant-composition-helper/>

## What it does

- **Your treatment.** Pick a standalone restaurant, cloud kitchen, hotel restaurant or outdoor catering, registered under the regular scheme or composition. The tool gives you the rate, whether you can claim input tax credit, and whether you issue a tax invoice or a bill of supply. Every answer cites its rule. Air-conditioning has not changed the rate since 15 November 2017.
- **Composition eligibility.** It tests last year's turnover against the limit for your State (₹75 lakh in eight States, ₹1.5 crore elsewhere), this year's turnover so far (from your sales register), liquor, inter-State supplies and the limit on other services. Each condition gets a tick or a cross and cites its section. It also says whether you need to register at all.
- **Regular versus composition on the same takings.** Regular 5% is already inside the price the customer pays. Composition 5% is charged on the whole amount, so at the same rate composition costs slightly *more* tax. What it saves is returns.
- **A monthly (or quarterly) summary** built from a sales register of day totals by channel:
  - CGST and SGST owed
  - B2B sales grouped by customer GSTIN
  - aggregator sales reported but not taxed again, or taxed at your own 18% at specified premises
  - liquor shown as non-GST
  - input tax credit set off at the 18% rate, and at 5% the one credit allowed since 1 November 2026
  - due dates and a CSV download
- **A bill checker.** It flags 18% charged by a 5% restaurant, under-charging, and a composition business collecting any GST at all.
- **CSV import and export** of the sales register. A bad line is skipped and named.

## Who it's for

Restaurant and food-service owners in India who keep their own GST books or prepare figures for an accountant: standalone restaurants, dhabas, small eateries, caterers and cloud kitchens.

## The named rules it implements

| Rule | Instrument | In the tool |
| --- | --- | --- |
| Restaurant service other than in specified premises: 5%, no input tax credit up to 31 Oct 2026; AC/non-AC distinction removed from 15 Nov 2017 | Notification No. 11/2017-Central Tax (Rate), as amended | Default 5%, **editable — check current rules** |
| From 1 Nov 2026, credit at 5% on the same service bought in: restaurant service from another restaurant not at specified premises, and outdoor catering from another caterer, the catering credit capped at 2.5% CGST + 2.5% SGST. All other credit stays barred | [Notification 06/2026-Central Tax (Rate)](https://www.caalley.com/gst26/cgst-rate-notification-06.pdf), 27 Oct 2026, items 7(ii), (iv), (v) | Separate boxes under *Monthly return*, for November 2026 onwards. Earlier months keep the old rule. Each credit counts only if you supply that service yourself: the catering credit needs a Catering sale that month, or a catering business |
| Restaurant service in specified premises: 18% with credit; specified premises = any accommodation unit above ₹7,500/day in the preceding FY, or declared (from 1 Apr 2025) | Same notification, as amended | Defaults 18% and ₹7,500, **editable** |
| Outdoor catering outside specified premises: 5%, no credit except as in the row above on bought-in catering | Same notification, as amended | Default 5% |
| E-commerce operator pays the tax on restaurant service supplied through it (from 1 Jan 2022), **except** service by a restaurant at specified premises | CGST Act 2017, s. 9(5); [Notification 17/2021-Central Tax (Rate)](https://taxguru.in/goods-and-service-tax/notification-no-17-2021-central-tax-rate-dated-18-11-2021.html), 18 Nov 2021; [Notification 08/2025-Central Tax (Rate)](https://gstcouncil.gov.in/sites/default/files/2025-01/ctr08-2025.pdf), from 1 Apr 2025, for the meaning of specified premises | Aggregator sales reported, not taxed by the restaurant. At specified premises they are taxed at the restaurant's own 18% |
| Outdoor catering (food at events and functions) is defined apart from restaurant service, so s. 9(5) does not cover catering booked through a platform: the caterer pays the tax | [Notification 20/2019-Central Tax (Rate)](https://gstcouncil.gov.in/sites/default/files/2024-05/download_2024-05-17t162415.971.pdf), 30 Sep 2019, adding clauses (xxxii) and (xxxiii) to Notification 11/2017; [Circular 167/23/2021-GST](https://www.gstcouncil.gov.in/sites/default/files/2024-06/circular-167-2021-gst.pdf), 17 Dec 2021, point 1 | A caterer who sells through a platform is told to use the Catering channel |
| Operator collects tax at source on orders it does not pay GST on: 0.5% in total since 10 Jul 2024 | CGST Act 2017, s. 52; Notification 15/2024-Central Tax ([summary](https://taxgst.in/gst-tcs-ecommerce-sellers-section-52/)) | Mentioned for specified premises, not computed |
| Alcoholic liquor for human consumption is outside GST | CGST Act 2017, s. 9(1) | Liquor kept out of tax and reported as non-GST |
| Composition for restaurant service: 5% of turnover (2.5% CGST + 2.5% SGST); turnover limit ₹1.5 crore, or ₹75 lakh for a business registered in Arunachal Pradesh, Manipur, Meghalaya, Mizoram, Nagaland, Sikkim, Tripura or Uttarakhand (from 1 Apr 2019) | CGST Act 2017, s. 10(1)(b); CGST Rules 2017, r. 7; [Notification 14/2019-Central Tax](https://www.gstcouncil.gov.in/sites/default/files/2024-05/notfctn-14-central-tax-english-2019.pdf), 7 Mar 2019 | Picked by the State you choose, or by your GSTIN. Both limits **editable** |
| Other services under composition up to 10% of last year's turnover or ₹5 lakh, whichever is higher | CGST Act 2017, s. 10(1), second proviso | Checked |
| No composition with non-taxable supplies or inter-State outward supplies | CGST Act 2017, s. 10(2)(b), (c) | Checked |
| No composition for services sold through an operator that collects tax at source | CGST Act 2017, s. 10(2)(d) | Fails for a specified-premises restaurant that sells through an aggregator; a caution for others |
| Composition lapses when turnover crosses the threshold during the year | CGST Act 2017, s. 10(3) | Checked against the register |
| Composition business may not collect tax or claim credit | CGST Act 2017, s. 10(4) | Bill of supply; bill checker flags any GST charged |
| Registration threshold for a supplier of services: ₹20 lakh, or ₹10 lakh in Manipur, Mizoram, Nagaland and Tripura | [CGST Act 2017, s. 22](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/acts/2017_CGST_act/active/chapter6/section22_v1.00.html), read 22 Dec 2026 | ₹20 lakh is **editable**. The ₹10 lakh figure follows your State |
| Order of using input tax credit (IGST first; CGST and SGST never cross) | CGST Act 2017, s. 49(5); CGST Rules 2017, r. 88A | Set-off at the 18% rate, and for the credit allowed at 5% |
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

- **Not tax advice.** Rates, thresholds and due days change by notification, so each one is a parameter you can edit in the tool. The exceptions are the 1 November 2026 start and the 2.5% + 2.5% cap of the credit on bought-in service, the list of the eight ₹75 lakh States, and the four ₹10 lakh registration States with their limit: they are constants in `internal/gst/params.go`. Form table references (GSTR-1 tables 4A/7/8/14, [table 14 help](https://tutorial.gst.gov.in/contextualhelp/Einv/SUPECO_14.htm), GSTR-3B 3.1(a)/3.1(e)/3.1.1(ii)/4(A)/6.1) follow the forms as we understand them. Check the current form before you copy a figure.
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
- **Specified premises is one answer for all months.** The test is made afresh each financial year. If your answer has changed, set it back before you reopen an earlier year.
- **Figures from versions before 22 December 2026.** For a restaurant at specified premises they left aggregator sales out of the tax. Reopen those months: the tool now adds the tax and says so. They also used ₹1.5 crore as the composition limit in every State.
- **Bought-in service billed with IGST** is not worked out at the 5% rate. The tool takes CGST and SGST bills only.
- **Aggregator plus composition** is shown as a caution to confirm with a tax adviser, not a ruling. Under composition, aggregator sales are left out of composition turnover because the operator pays the tax on them.
- **The other-services test** uses last year's whole turnover as its base. The Act says turnover in the State; for a single-State restaurant the two are the same.
- **The regular-versus-composition comparison** uses last year's turnover as the takings and ignores input tax credit, both at the 18% rate and on bought-in service at 5%.
- **GSTIN checks** verify the shape and the check character offline. They cannot confirm that a GSTIN is registered.
- Money is held in integer paise throughout. Rounding is half up, per tax head.

## Licence

MIT. See [LICENSE](LICENSE).
