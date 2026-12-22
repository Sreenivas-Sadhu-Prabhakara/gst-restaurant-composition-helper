/* GST Restaurant & Composition Helper — the local interface.
 *
 * Every rule lives in the Go package behind /api. This file converts what the
 * owner types into paise, sends it, and draws the answers; it computes no tax
 * itself. Everything goes into the page with textContent, never innerHTML. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  // On a phone each row stands on its own, so every cell carries its column's name.
  function stack(table) {
    var heads = table.querySelectorAll("th");
    table.classList.add("stack");
    table.querySelectorAll("tr").forEach(function (tr) {
      tr.querySelectorAll("td").forEach(function (td, i) { td.setAttribute("data-label", heads[i].textContent); });
    });
  }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body, raw) {
    var options = { method: method, headers: {} };
    if (raw !== undefined) {
      options.headers["Content-Type"] = "text/csv";
      options.body = raw;
    } else if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* ---------- money without floats ---------- */

  // "1,23,456.5" → 12345650 paise. Throws on anything that is not an amount.
  function toPaise(raw, label) {
    var s = String(raw || "").replace(/[₹,\s]/g, "").replace(/^Rs\.?/i, "");
    if (s === "") return 0;
    var m = /^(\d{0,12})(?:\.(\d{1,2}))?$/.exec(s);
    if (!m || (m[1] === "" && m[2] === undefined)) throw new Error((label || "An amount") + ": \"" + raw + "\" is not an amount in rupees");
    var frac = (m[2] || "").padEnd(2, "0");
    return parseInt(m[1] || "0", 10) * 100 + parseInt(frac, 10);
  }
  function group(n) {
    var s = String(n);
    if (s.length <= 3) return s;
    var head = s.slice(0, -3), tail = s.slice(-3), parts = [];
    while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
    if (head) parts.unshift(head);
    return parts.join(",") + "," + tail;
  }
  function plainRupees(p) {
    var neg = p < 0; p = Math.abs(p);
    return (neg ? "-" : "") + group(Math.floor(p / 100)) + "." + String(p % 100).padStart(2, "0");
  }
  function money(p) { return (p < 0 ? "-₹" : "₹") + plainRupees(Math.abs(p)); }
  function fieldRupees(p) { return p ? plainRupees(p) : ""; }

  // "2.5" → 250 basis points.
  function toBps(raw, label) {
    var m = /^(\d{1,2})(?:\.(\d{1,2}))?$/.exec(String(raw).trim());
    if (!m) throw new Error(label + ": \"" + raw + "\" is not a percentage");
    return parseInt(m[1], 10) * 100 + parseInt((m[2] || "").padEnd(2, "0"), 10);
  }
  function pct(bps) {
    var whole = Math.floor(bps / 100), frac = bps % 100;
    return frac ? (whole + "." + String(frac).padStart(2, "0")).replace(/0$/, "") : String(whole);
  }
  function toInt(raw, label) {
    if (!/^\d{1,3}$/.test(String(raw).trim())) throw new Error(label + ": \"" + raw + "\" is not a whole number");
    return parseInt(raw, 10);
  }

  /* ---------- tabs ---------- */

  var tabs = document.querySelectorAll("[data-tab]");
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
    if (name === "summary") loadSummary();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- state ---------- */

  var state = null;

  function load() {
    return api("GET", "api/state").then(render).catch(fail);
  }

  function render(s) {
    state = s;
    byId("data-file").textContent = s.dataFile;
    byId("data-file-full").textContent = s.dataFile;
    fillBusiness(s.business);
    renderTreatment(s.treatment);
    renderEligibility(s.eligibility);
    renderSales(s.sales);
    fillParams(s.params);
    if (!byId("s-date").value) byId("s-date").value = s.today;
    if (!byId("m-month").value) byId("m-month").value = s.today.slice(0, 7);
  }

  /* ---------- business & treatment ---------- */

  function fillBusiness(b) {
    byId("b-name").value = b.name || "";
    byId("b-gstin").value = b.gstin || "";
    byId("b-kind").value = b.kind;
    byId("b-scheme").value = b.scheme;
    byId("b-state").value = b.state || "";
    byId("b-unit").value = fieldRupees(b.hotelMaxUnitValuePrevFY);
    byId("b-declared").checked = !!b.declaredSpecified;
    byId("b-prev").value = fieldRupees(b.prevFYTurnover);
    byId("b-other").value = fieldRupees(b.prevFYOtherServices);
    byId("b-aggregator").checked = !!b.sellsViaAggregator;
    byId("b-liquor").checked = !!b.servesLiquor;
    byId("b-inter").checked = !!b.interStateSupplies;
    toggleHotel();
  }
  function toggleHotel() {
    document.querySelector(".hotel-only").hidden = byId("b-kind").value !== "hotel-restaurant";
  }
  byId("b-kind").addEventListener("change", toggleHotel);

  byId("business-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body;
    try {
      body = {
        name: byId("b-name").value, gstin: byId("b-gstin").value,
        kind: byId("b-kind").value, scheme: byId("b-scheme").value, state: byId("b-state").value,
        hotelMaxUnitValuePrevFY: byId("b-kind").value === "hotel-restaurant" ? toPaise(byId("b-unit").value, "Room value") : 0,
        declaredSpecified: byId("b-kind").value === "hotel-restaurant" && byId("b-declared").checked,
        prevFYTurnover: toPaise(byId("b-prev").value, "Last year's turnover"),
        prevFYOtherServices: toPaise(byId("b-other").value, "Other services"),
        sellsViaAggregator: byId("b-aggregator").checked,
        servesLiquor: byId("b-liquor").checked,
        interStateSupplies: byId("b-inter").checked
      };
    } catch (err) { fail(err); return; }
    api("PUT", "api/business", body).then(function (s) { render(s); flash("Saved.", "ok"); }).catch(fail);
  });

  function basisList(items) {
    var ul = el("ul", "basis");
    items.forEach(function (b) {
      var li = el("li");
      li.appendChild(el("span", "rule", b.rule));
      li.appendChild(document.createTextNode(b.text));
      ul.appendChild(li);
    });
    return ul;
  }

  function renderTreatment(t) {
    var out = byId("treatment-out");
    clear(out);
    var box = el("div", "result-primary");
    box.appendChild(el("div", "k", t.scheme === "composition" ? "Composition tax on turnover" : "Rate to charge on food and soft drinks"));
    box.appendChild(el("div", "v", pct(t.rateBps) + "%"));
    box.appendChild(el("div", "sub", t.headline));
    out.appendChild(box);
    var table = el("table", "breakdown");
    [["Document to issue", t.document],
     ["Charge GST to the customer", t.collectTax ? "Yes — half CGST, half SGST" : "No"],
     ["Input tax credit", t.itc ? "Yes" : t.sameLineItc ? "Only on the same service bought in from another supplier" : "No"],
     ["Specified premises", t.specifiedPremises ? "Yes" : "No"]].forEach(function (r) {
      var tr = el("tr"); tr.appendChild(el("td", null, r[0])); tr.appendChild(el("td", null, r[1])); table.appendChild(tr);
    });
    out.appendChild(table);
    out.appendChild(basisList(t.basis));
    t.warnings.forEach(function (w) { out.appendChild(el("p", "warn", w)); });
  }

  function renderEligibility(e) {
    var out = byId("eligibility-out");
    clear(out);
    var needsState = e.needsState && !e.checks.some(function (c) { return !c.pass && !c.advice; });
    var head = el("p", e.eligible ? "verdict-yes" : "verdict-no");
    head.appendChild(el("strong", null, e.eligible ? "Yes, on what you have told the tool." : needsState ? "Cannot say yet: choose the State you are registered in." : "No — at least one condition below fails."));
    out.appendChild(head);
    var wrap = el("div", "tablewrap"), table = el("table", "breakdown");
    wrap.tabIndex = 0;
    var hr = el("tr"); ["Met?", "Condition", "Rule", "What the tool saw"].forEach(function (h) { hr.appendChild(el("th", null, h)); });
    table.appendChild(hr);
    e.checks.forEach(function (c) {
      var tr = el("tr");
      var mark = c.advice ? ["!", "advice"] : c.pass ? ["✓", "pass"] : ["✗", "fail"];
      var td = el("td"); td.appendChild(el("span", "mark " + mark[1], mark[0])); tr.appendChild(td);
      tr.appendChild(el("td", null, c.test));
      tr.appendChild(el("td", null, c.rule));
      tr.appendChild(el("td", null, c.detail));
      table.appendChild(tr);
    });
    stack(table);
    wrap.appendChild(table);
    out.appendChild(wrap);
    out.appendChild(el("p", "warn", e.registrationNote));

    var c = e.comparison;
    out.appendChild(el("h3", "sub", "Regular versus composition, on last year's takings"));
    var cmp = el("table", "breakdown");
    var h2 = el("tr"); ["", "Regular", "Composition"].forEach(function (h, i) { h2.appendChild(el("th", i ? "num" : null, h)); });
    cmp.appendChild(h2);
    [["Takings", c.gross, c.gross], ["Tax", c.regularTax, c.compositionTax], ["You keep", c.regularKeeps, c.compositionKeeps]].forEach(function (r) {
      var tr = el("tr");
      tr.appendChild(el("td", null, r[0]));
      tr.appendChild(el("td", "num", money(r[1])));
      tr.appendChild(el("td", "num", money(r[2])));
      cmp.appendChild(tr);
    });
    var tr = el("tr", "total");
    tr.appendChild(el("td", null, "Composition leaves you"));
    tr.appendChild(el("td", "num", ""));
    tr.appendChild(el("td", "num" + (c.difference < 0 ? " neg" : ""), money(c.difference)));
    cmp.appendChild(tr);
    [["Returns", c.regularReturns, c.compositionReturns]].forEach(function (r) {
      var row = el("tr", "sub");
      row.appendChild(el("td", null, r[0])); row.appendChild(el("td", null, r[1])); row.appendChild(el("td", null, r[2]));
      cmp.appendChild(row);
    });
    out.appendChild(cmp);
    out.appendChild(el("p", "note", c.note));
  }

  /* ---------- sales ---------- */

  var channelNames = { "dine-in": "Dine-in", "takeaway": "Takeaway", "own-delivery": "Own delivery", "aggregator": "Aggregator", "catering": "Catering" };

  function toggleAgg() {
    document.querySelector(".agg-only").hidden = byId("s-channel").value !== "aggregator";
  }
  byId("s-channel").addEventListener("change", toggleAgg);

  function resetSaleForm() {
    byId("s-id").value = "";
    ["s-amount", "s-recipient", "s-agg", "s-agg-gstin", "s-note"].forEach(function (id) { byId(id).value = ""; });
    byId("s-save").textContent = "Add to register";
    byId("s-cancel").hidden = true;
    toggleAgg();
  }
  byId("s-cancel").addEventListener("click", resetSaleForm);

  function editSale(s) {
    byId("s-id").value = s.id;
    byId("s-date").value = s.date;
    byId("s-channel").value = s.channel;
    byId("s-category").value = s.category;
    byId("s-amount").value = plainRupees(s.amount);
    byId("s-inclusive").value = s.taxInclusive ? "yes" : "no";
    byId("s-recipient").value = s.recipientGstin || "";
    byId("s-agg").value = s.aggregator || "";
    byId("s-agg-gstin").value = s.aggregatorGstin || "";
    byId("s-note").value = s.note || "";
    byId("s-save").textContent = "Save changes";
    byId("s-cancel").hidden = false;
    toggleAgg();
    byId("s-amount").focus();
  }

  function renderSales(sales) {
    var body = document.querySelector("#sales-table tbody");
    clear(body);
    byId("sales-empty").hidden = sales.length > 0;
    byId("sales-table").hidden = sales.length === 0;
    sales.slice().reverse().forEach(function (s) {
      var tr = el("tr");
      tr.appendChild(el("td", null, s.date));
      tr.appendChild(el("td", null, channelNames[s.channel] || s.channel));
      tr.appendChild(el("td", null, s.category === "liquor" ? "Liquor (non-GST)" : "Food"));
      tr.appendChild(el("td", "num", money(s.amount)));
      tr.appendChild(el("td", null, s.taxInclusive ? "Included" : "Before GST"));
      tr.appendChild(el("td", null, s.aggregator ? s.aggregator + (s.aggregatorGstin ? " · " + s.aggregatorGstin : "") + (s.recipientGstin ? " · customer " + s.recipientGstin : "") : (s.recipientGstin || "")));
      var td = el("td");
      var edit = el("button", null, "Edit"); edit.type = "button";
      edit.setAttribute("aria-label", "Edit the sale on " + s.date);
      edit.addEventListener("click", function () { editSale(s); });
      var del = el("button", null, "Delete"); del.type = "button";
      del.setAttribute("aria-label", "Delete the sale on " + s.date);
      del.addEventListener("click", function () {
        if (!window.confirm("Delete the " + money(s.amount) + " sale on " + s.date + "?")) return;
        api("DELETE", "api/sale?id=" + encodeURIComponent(s.id)).then(load).catch(fail);
      });
      td.appendChild(edit); td.appendChild(del);
      tr.appendChild(td);
      body.appendChild(tr);
    });
    stack(byId("sales-table"));
  }

  byId("sale-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body;
    try {
      body = {
        id: byId("s-id").value, date: byId("s-date").value,
        channel: byId("s-channel").value, category: byId("s-category").value,
        amount: toPaise(byId("s-amount").value, "Amount"),
        taxInclusive: byId("s-inclusive").value === "yes",
        recipientGstin: byId("s-recipient").value,
        aggregator: byId("s-agg").value, aggregatorGstin: byId("s-agg-gstin").value,
        note: byId("s-note").value
      };
    } catch (err) { fail(err); return; }
    api("PUT", "api/sale", body).then(function (saved) {
      flash((body.id ? "Changed " : "Added ") + money(saved.amount) + " on " + saved.date + ".", "ok");
      resetSaleForm();
      return load();
    }).catch(fail);
  });

  /* ---------- summary ---------- */

  // The boxes for the credit allowed at 5%: id, group, field.
  var sameLineBoxes = [["r-cgst", "restaurant", "cgst"], ["r-sgst", "restaurant", "sgst"],
    ["k-value", "catering", "value"], ["k-cgst", "catering", "cgst"], ["k-sgst", "catering", "sgst"],
    ["o-cgst", "brought", "cgst"], ["o-sgst", "brought", "sgst"]];

  function loadSummary() {
    var month = byId("m-month").value;
    if (!month) return;
    byId("m-csv").href = "api/summary.csv?month=" + encodeURIComponent(month);
    var itc = (state && state.itc || []).filter(function (e) { return e.month === month; })[0] || {};
    byId("i-cgst").value = fieldRupees(itc.cgst);
    byId("i-sgst").value = fieldRupees(itc.sgst);
    byId("i-igst").value = fieldRupees(itc.igst);
    var same = itc.sameLine || {};
    sameLineBoxes.forEach(function (b) { byId(b[0]).value = fieldRupees((same[b[1]] || {})[b[2]]); });
    byId("same-line").hidden = true;
    api("GET", "api/summary?month=" + encodeURIComponent(month)).then(renderSummary).catch(fail);
  }
  byId("m-month").addEventListener("change", loadSummary);

  function renderSummary(s) {
    byId("same-line").hidden = !s.treatment.sameLineItc;
    var out = byId("summary-out");
    clear(out);
    var box = el("div", "result-primary");
    box.appendChild(el("div", "k", "To pay in cash for " + s.period));
    box.appendChild(el("div", "v", money(s.cash.cgst + s.cash.sgst)));
    box.appendChild(el("div", "sub", "CGST " + money(s.cash.cgst) + " · SGST " + money(s.cash.sgst) + " · " + s.entries + " register line(s) from " + s.from + " to " + s.to));
    box.appendChild(el("div", "sub", "Worked out as: " + s.treatment.headline + "."));
    out.appendChild(box);
    s.warnings.forEach(function (w) { out.appendChild(el("p", "warn", w)); });

    out.appendChild(el("h3", "sub", "Figures for the return"));
    var wrap = el("div", "tablewrap"), table = el("table", "breakdown");
    wrap.tabIndex = 0;
    var hr = el("tr");
    ["Form", "Table", "What", "Value", "CGST", "SGST"].forEach(function (h, i) { hr.appendChild(el("th", i > 2 ? "num" : null, h)); });
    table.appendChild(hr);
    s.returns.forEach(function (r) {
      var tr = el("tr");
      tr.appendChild(el("td", null, r.form));
      tr.appendChild(el("td", null, r.table));
      tr.appendChild(el("td", null, r.what));
      // the credit and cash rows are tax only: "₹0.00" as their value reads as nothing to pay
      tr.appendChild(el("td", "num", r.value || !(r.cgst + r.sgst) ? money(r.value) : "—"));
      [r.cgst, r.sgst].forEach(function (v) { tr.appendChild(el("td", "num", money(v))); });
      table.appendChild(tr);
    });
    stack(table);
    wrap.appendChild(table);
    out.appendChild(wrap);
    out.appendChild(el("p", "hint", "Table numbers follow the forms as this tool understands them — check the current form on the portal before you copy a figure across."));

    if (s.b2b.length || s.eco.length) {
      out.appendChild(el("h3", "sub", "Detail by GSTIN"));
      var d = el("table", "breakdown");
      s.b2b.forEach(function (b) {
        var tr = el("tr");
        tr.appendChild(el("td", null, "B2B customer " + b.gstin + " · " + b.invoices + " invoice(s)"));
        tr.appendChild(el("td", "num", money(b.value)));
        tr.appendChild(el("td", "num", money(b.cgst + b.sgst) + " tax"));
        d.appendChild(tr);
      });
      s.eco.forEach(function (e) {
        var tr = el("tr");
        tr.appendChild(el("td", null, "Operator " + e.operator + (e.gstin ? " · " + e.gstin : " · GSTIN not entered")));
        tr.appendChild(el("td", "num", money(e.value)));
        tr.appendChild(el("td", "num", s.treatment.operatorPays ? "tax paid by operator" : s.treatment.scheme === "composition" ? "counted in your turnover" : money(e.cgst + e.sgst) + " tax, yours to pay"));
        d.appendChild(tr);
      });
      out.appendChild(d);
    }
    if (s.treatment.itc || s.creditTaken.cgst + s.creditTaken.sgst > 0) {
      out.appendChild(el("p", "hint", "Credit used: CGST " + money(s.creditUsed.cgst) + ", SGST " + money(s.creditUsed.sgst) + ", IGST " + money(s.creditUsed.igst) +
        ". Carried forward: CGST " + money(s.creditLeft.cgst) + ", SGST " + money(s.creditLeft.sgst) + ", IGST " + money(s.creditLeft.igst) + "."));
    }
    var dues = el("ul", "basis");
    s.dues.forEach(function (d) {
      var li = el("li");
      li.appendChild(el("span", "rule", d.form + " · " + d.date));
      li.appendChild(document.createTextNode(d.what));
      dues.appendChild(li);
    });
    out.appendChild(el("h3", "sub", "Due"));
    out.appendChild(dues);
  }

  byId("itc-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body, same = { restaurant: {}, catering: {}, brought: {} };
    try {
      sameLineBoxes.forEach(function (b) { same[b[1]][b[2]] = toPaise(byId(b[0]).value, document.querySelector('label[for="' + b[0] + '"]').textContent); });
      body = { sameLine: same, month: byId("m-month").value, cgst: toPaise(byId("i-cgst").value, "CGST"), sgst: toPaise(byId("i-sgst").value, "SGST"), igst: toPaise(byId("i-igst").value, "IGST") };
    } catch (err) { fail(err); return; }
    api("PUT", "api/itc", body).then(load).then(function () { loadSummary(); flash("Credit saved.", "ok"); }).catch(fail);
  });
  byId("i-clear").addEventListener("click", function () {
    api("DELETE", "api/itc?month=" + encodeURIComponent(byId("m-month").value)).then(load).then(loadSummary).catch(fail);
  });

  /* ---------- bill ---------- */

  byId("bill-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body;
    try {
      body = {
        foodSubtotal: toPaise(byId("c-food").value, "Food"), serviceCharge: toPaise(byId("c-service").value, "Service charge"),
        discount: toPaise(byId("c-discount").value, "Discount"), liquor: toPaise(byId("c-liquor").value, "Alcoholic drinks"),
        chargedCgst: toPaise(byId("c-cgst").value, "CGST"), chargedSgst: toPaise(byId("c-sgst").value, "SGST")
      };
    } catch (err) { fail(err); return; }
    api("POST", "api/bill-check", body).then(function (c) {
      var out = byId("bill-out");
      clear(out);
      var v = el("p", c.ok ? "verdict-yes" : "verdict-no");
      v.appendChild(el("strong", null, c.verdict));
      out.appendChild(v);
      var t = el("table", "breakdown");
      [["Taxable value", c.taxable], ["CGST it should show", c.cgst], ["SGST it should show", c.sgst], ["Tax the bill charged", c.charged], ["Bill total it should show", c.total]].forEach(function (r) {
        var tr = el("tr"); tr.appendChild(el("td", null, r[0])); tr.appendChild(el("td", "num", money(r[1]))); t.appendChild(tr);
      });
      out.appendChild(t);
      c.notes.forEach(function (n) { out.appendChild(el("p", "warn", n)); });
      flash("");
    }).catch(fail);
  });

  /* ---------- settings ---------- */

  function fillParams(p) {
    byId("p-std").value = pct(p.standardRateBps);
    byId("p-spec").value = pct(p.specifiedRateBps);
    byId("p-comp").value = pct(p.compositionRateBps);
    byId("p-cthr").value = fieldRupees(p.compositionThreshold);
    byId("p-cthr8").value = fieldRupees(p.compositionThresholdSpecial);
    byId("p-rthr").value = fieldRupees(p.registrationThreshold);
    byId("p-unit").value = fieldRupees(p.specifiedUnitValue);
    byId("p-opct").value = String(p.otherServicesPercent);
    byId("p-ofloor").value = fieldRupees(p.otherServicesFloor);
    byId("p-g1").value = String(p.gstr1DueDay);
    byId("p-g3").value = String(p.gstr3bDueDay);
    byId("p-c8").value = String(p.cmp08DueDay);
  }
  function saveParams(p) {
    api("PUT", "api/params", p).then(function (s) { render(s); flash("Figures saved.", "ok"); }).catch(fail);
  }
  byId("params-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var p;
    try {
      p = {
        standardRateBps: toBps(byId("p-std").value, "Restaurant rate"),
        specifiedRateBps: toBps(byId("p-spec").value, "Specified-premises rate"),
        compositionRateBps: toBps(byId("p-comp").value, "Composition rate"),
        compositionThreshold: toPaise(byId("p-cthr").value, "Composition threshold"),
        compositionThresholdSpecial: toPaise(byId("p-cthr8").value, "Composition threshold, eight States"),
        registrationThreshold: toPaise(byId("p-rthr").value, "Registration threshold"),
        specifiedUnitValue: toPaise(byId("p-unit").value, "Room value"),
        otherServicesPercent: toInt(byId("p-opct").value, "Other services %"),
        otherServicesFloor: toPaise(byId("p-ofloor").value, "Other services floor"),
        gstr1DueDay: toInt(byId("p-g1").value, "GSTR-1 due day"),
        gstr3bDueDay: toInt(byId("p-g3").value, "GSTR-3B due day"),
        cmp08DueDay: toInt(byId("p-c8").value, "CMP-08 due day")
      };
    } catch (err) { fail(err); return; }
    saveParams(p);
  });
  byId("p-reset").addEventListener("click", function () { if (state) saveParams(state.defaults); });

  byId("import-run").addEventListener("click", function () {
    var file = byId("import-file").files[0];
    var report = byId("import-report");
    clear(report);
    if (!file) { fail(new Error("Choose a CSV file first.")); return; }
    if (byId("import-mode").value === "replace" && !window.confirm("Replace every sale in the register with this file?")) return;
    file.text().then(function (text) {
      return api("POST", "api/sales.csv?mode=" + byId("import-mode").value, undefined, text);
    }).then(function (r) {
      flash("Imported " + r.imported + " line(s); the register now has " + r.sales + ".", "ok");
      r.warnings.forEach(function (w) { report.appendChild(el("p", "warn", w)); });
      return load();
    }).catch(fail);
  });

  /* ---------- start ---------- */

  toggleAgg();
  load();
})();
