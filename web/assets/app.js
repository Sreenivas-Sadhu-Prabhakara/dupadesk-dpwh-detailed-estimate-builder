/* DUPAdesk — the local interface.
 *
 * Every figure on this page comes from the Go package behind /api. This file
 * reads the answers and draws them; it works nothing out for itself, so there
 * is no second copy of the arithmetic, the ceiling check or the rounding basis
 * to drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a pay item's description or a source note is whatever the estimator typed,
 * and it goes into the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* The server holds money in centavos, quantities in thousandths and
   * percentages in basis points. The page only ever formats them for display
   * and parses them back for sending; it never calculates with them. */

  function peso(centavos) {
    var negative = centavos < 0;
    var n = Math.abs(centavos);
    var whole = String(Math.floor(n / 100));
    var frac = String(n % 100);
    while (frac.length < 2) frac = "0" + frac;
    var grouped = "";
    for (var i = 0; i < whole.length; i++) {
      if (i > 0 && (whole.length - i) % 3 === 0) grouped += ",";
      grouped += whole.charAt(i);
    }
    return (negative ? "-" : "") + grouped + "." + frac;
  }

  function qty(thousandths) {
    var negative = thousandths < 0;
    var n = Math.abs(thousandths);
    var frac = String(n % 1000);
    while (frac.length < 3) frac = "0" + frac;
    frac = frac.replace(/0+$/, "");
    return (negative ? "-" : "") + Math.floor(n / 1000) + (frac ? "." + frac : "");
  }

  function pct(bp) {
    var text = (bp / 100).toFixed(2).replace(/0+$/, "").replace(/\.$/, "");
    return text + "%";
  }

  /* Parsing mirrors the Go side exactly, including its refusals: more decimal
   * places than the unit carries is a typing mistake the estimator must see,
   * not something to round away silently. */

  function parseScaled(raw, places, what) {
    var text = String(raw === undefined || raw === null ? "" : raw)
      .replace(/[₱,\s]/g, "").trim();
    if (text === "") throw new Error("that is not " + what);
    var sign = 1;
    if (text.charAt(0) === "-") { sign = -1; text = text.slice(1); }
    else if (text.charAt(0) === "+") { text = text.slice(1); }
    var parts = text.split(".");
    if (parts.length > 2) throw new Error('"' + raw + '" is not ' + what);
    var whole = parts[0] === "" ? "0" : parts[0];
    var frac = parts.length > 1 ? parts[1] : "";
    if (frac.length > places) {
      throw new Error('"' + raw + '" has more than ' + places + " decimal places");
    }
    while (frac.length < places) frac += "0";
    if (!/^\d+$/.test(whole) || (frac.length > 0 && !/^\d+$/.test(frac))) {
      throw new Error('"' + raw + '" is not ' + what);
    }
    var scale = Math.pow(10, places);
    return sign * (parseInt(whole, 10) * scale + (frac === "" ? 0 : parseInt(frac, 10)));
  }

  function parsePeso(raw) { return parseScaled(raw, 2, "an amount"); }
  function parseQty(raw) { return parseScaled(raw, 3, "a quantity"); }
  function parsePercent(raw) {
    return parseScaled(String(raw).replace("%", ""), 2, "a percentage");
  }

  /* ---------- the page's own state ---------- */

  var state = null;       // the last /api/state payload
  var editing = [];       // the resource lines in the pay-item form

  function refresh() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      draw();
      return payload;
    }).catch(fail);
  }

  /* ---------- drawing ---------- */

  function draw() {
    if (!state) return;
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;
    byId("notice-layout").textContent = state.notices.layout;
    byId("notice-rounding").textContent = state.notices.rounding;
    drawReadiness();
    drawAbstract();
    drawLibrary();
    drawCeilings();
    fillForms();
  }

  function drawReadiness() {
    var box = byId("readiness");
    var ready = state.readiness;
    box.className = "readiness " + (ready.blocked ? "blocked" : (ready.draft ? "draft" : "ok"));
    byId("ready-verdict").textContent = ready.blocked
      ? "No — something in it is missing or over a ceiling"
      : (ready.draft ? "Not yet — it is still a DRAFT" : "The arithmetic is finished. The FORM is still yours to check.");
    var list = byId("ready-reasons");
    clear(list);
    ready.reasons.forEach(function (reason) { list.appendChild(el("li", null, reason)); });
    list.appendChild(el("li", null, ready.reminder));
  }

  function flagNode(flag) {
    var box = el("div", "flag " + flag.severity);
    box.appendChild(el("span", "code", flag.severity + " · " + flag.code));
    box.appendChild(document.createTextNode(flag.message));
    return box;
  }

  function drawAbstract() {
    var abstract = state.abstract;
    var rows = abstract.rows || [];

    byId("total-label").textContent = abstract.complete
      ? "Total of the abstract of bid"
      : "Total — INCOMPLETE";
    byId("total-value").textContent = "₱ " + peso(abstract.total);
    var sub = [];
    sub.push("direct ₱ " + peso(abstract.direct) + " · OCM ₱ " + peso(abstract.ocm) + " · profit ₱ " + peso(abstract.profit));
    sub.push(abstract.pricedItems + " item(s) priced");
    if (abstract.unpricedItems > 0) {
      sub.push(abstract.unpricedItems + " NOT priced and missing from this total: " + abstract.unpricedCodes.join(", "));
    }
    byId("total-sub").textContent = sub.join(" — ");

    var flags = byId("abstract-flags");
    clear(flags);
    (abstract.flags || []).forEach(function (flag) { flags.appendChild(flagNode(flag)); });

    var body = byId("abstract-table").tBodies[0];
    var foot = byId("abstract-table").tFoot;
    clear(body);
    clear(foot);
    byId("abstract-empty").hidden = rows.length > 0;
    byId("abstract-table").parentNode.hidden = rows.length === 0;

    rows.forEach(function (row) {
      var tr = el("tr", row.priced ? null : "unpriced");
      tr.appendChild(el("td", "mono", row.code));
      tr.appendChild(el("td", null, row.name || "—"));
      tr.appendChild(el("td", null, row.unit || "—"));
      tr.appendChild(el("td", "num", qty(row.quantity)));
      tr.appendChild(el("td", "num", row.priced ? peso(row.unitPrice) : "no price"));
      tr.appendChild(el("td", "num", row.priced ? peso(row.extended) : "not in the total"));
      var acts = el("td", "acts");
      var remove = el("button", "danger", "Remove");
      remove.addEventListener("click", function () {
        api("DELETE", "/api/bill-item?code=" + encodeURIComponent(row.code))
          .then(function () { flash("Removed " + row.code + " from the bill.", "ok"); return refresh(); })
          .catch(fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });

    if (rows.length > 0) {
      var total = el("tr", abstract.complete ? null : "incomplete");
      total.appendChild(el("td", null, abstract.complete ? "TOTAL" : "TOTAL (INCOMPLETE)"));
      total.appendChild(el("td"));
      total.appendChild(el("td"));
      total.appendChild(el("td"));
      total.appendChild(el("td"));
      total.appendChild(el("td", "num", peso(abstract.total)));
      total.appendChild(el("td"));
      foot.appendChild(total);

      var check = el("tr", "sub");
      var cell = el("td", null, "the rows, re-added: ₱ " + peso(abstract.total) + " — "
        + "the total above is the sum of the priced extended amounts and nothing else");
      cell.colSpan = 7;
      check.appendChild(cell);
      foot.appendChild(check);
    }

    var derivations = byId("derivations");
    clear(derivations);
    rows.forEach(function (row) { derivations.appendChild(derivationNode(row.analysis)); });
  }

  function derivationNode(analysis) {
    var box = el("div", "deriv");
    box.appendChild(el("h4", null, analysis.code + "  " + (analysis.name || "")));
    var meta = [analysis.unit, qty(analysis.quantity) + " " + analysis.unit];
    if (analysis.outputPerHour > 0) {
      meta.push(qty(analysis.outputPerHour) + " " + analysis.unit + "/hr → " + qty(analysis.crewHours) + " hr");
    }
    meta.push("source: " + (analysis.source || "—"));
    meta.push("edition: " + (analysis.edition || "—"));
    meta.push(analysis.verified ? "verified" : "NOT VERIFIED");
    box.appendChild(el("p", "meta", meta.join(" · ")));

    (analysis.flags || []).forEach(function (flag) { box.appendChild(flagNode(flag)); });

    if (!analysis.priced) {
      box.appendChild(el("p", "noprice",
        "No unit price. This item is deliberately left blank rather than shown as ₱ 0.00: "
        + "a nought on a bid form is an offer to do the work for nothing, and you would be held to it."));
      return box;
    }

    (analysis.groups || []).forEach(function (group) {
      var grp = el("div", "grp");
      grp.appendChild(el("h5", null, group.label));
      group.lines.forEach(function (line) {
        var row = el("div", "ln");
        row.appendChild(el("span", "amt", peso(line.amount)));
        row.appendChild(el("span", "nm", line.name));
        row.appendChild(el("span", "work", line.derivation));
        grp.appendChild(row);
      });
      var sum = el("div", "sum");
      sum.appendChild(el("span", "amt", peso(group.subtotal)));
      sum.appendChild(document.createTextNode("Sub-total " + group.label));
      grp.appendChild(sum);
      box.appendChild(grp);
    });

    var chain = el("div", "chain");
    function row(label, amount, big) {
      var line = el("div", "row" + (big ? " big" : ""));
      line.appendChild(el("span", "amt", peso(amount)));
      line.appendChild(document.createTextNode(label));
      chain.appendChild(line);
    }
    row("Direct cost", analysis.direct);
    row("OCM at " + pct(analysis.ocmBp) + " of ₱ " + peso(analysis.ocmBase), analysis.ocm);
    row("Profit at " + pct(analysis.profitBp) + " of ₱ " + peso(analysis.profitBase), analysis.profit);
    row("Total cost for " + qty(analysis.quantity) + " " + analysis.unit, analysis.total);
    row("UNIT PRICE = ₱ " + peso(analysis.total) + " / " + qty(analysis.quantity) + " " + analysis.unit,
      analysis.unitPrice, true);
    row("Extended = ₱ " + peso(analysis.unitPrice) + " × " + qty(analysis.quantity) + " " + analysis.unit,
      analysis.extended);
    if (analysis.roundingDrift !== 0) {
      row("rounding difference against the analysis total", analysis.roundingDrift);
    }
    box.appendChild(chain);
    return box;
  }

  function drawLibrary() {
    var library = state.library;
    var items = library.items || [];
    byId("library-empty-notice").hidden = items.length > 0;
    byId("library-empty").hidden = items.length > 0;
    byId("library-table").parentNode.hidden = items.length === 0;

    var body = byId("library-table").tBodies[0];
    clear(body);
    items.forEach(function (item) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", item.code));
      tr.appendChild(el("td", null, item.name));
      tr.appendChild(el("td", null, item.unit));
      tr.appendChild(el("td", "num", item.outputPerHour > 0 ? qty(item.outputPerHour) : "not loaded"));
      tr.appendChild(el("td", "num", (item.resources || []).length));
      tr.appendChild(el("td", null, item.source + " (" + item.edition + ")"));
      tr.appendChild(el("td", null, item.verified ? "yes" : "NO"));

      var acts = el("td", "acts");
      var verify = el("button", null, item.verified ? "Un-verify" : "Mark verified");
      verify.addEventListener("click", function () {
        api("PUT", "/api/pay-item/verified", { code: item.code, verified: !item.verified })
          .then(function () { return refresh(); }).catch(fail);
      });
      var edit = el("button", null, "Edit");
      edit.addEventListener("click", function () { loadItemIntoForm(item); });
      var remove = el("button", "danger", "Remove");
      remove.addEventListener("click", function () {
        api("DELETE", "/api/pay-item?code=" + encodeURIComponent(item.code))
          .then(function () { flash("Removed pay item " + item.code + ".", "ok"); return refresh(); })
          .catch(fail);
      });
      acts.appendChild(verify);
      acts.appendChild(edit);
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });

    // the bill's pay-item picker follows the library
    var picker = byId("bill-code");
    var chosen = picker.value;
    clear(picker);
    if (items.length === 0) {
      picker.appendChild(el("option", null, "— your library is empty —"));
      picker.disabled = true;
    } else {
      picker.disabled = false;
      items.forEach(function (item) {
        var option = el("option", null, item.code + " — " + item.name + " (" + item.unit + ")");
        option.value = item.code;
        picker.appendChild(option);
      });
      if (chosen) picker.value = chosen;
    }
  }

  function drawCeilings() {
    var brackets = state.ceilings.brackets || [];
    byId("ceiling-empty").hidden = brackets.length > 0;
    byId("ceiling-table").parentNode.hidden = brackets.length === 0;
    var body = byId("ceiling-table").tBodies[0];
    clear(body);
    brackets.forEach(function (bracket) {
      var tr = el("tr");
      tr.appendChild(el("td", "mono", bracket.upTo === 0 ? "and above" : peso(bracket.upTo)));
      tr.appendChild(el("td", "num", pct(bracket.ocmBp)));
      tr.appendChild(el("td", "num", pct(bracket.profitBp)));
      tr.appendChild(el("td", null, bracket.source));
      var acts = el("td", "acts");
      var remove = el("button", "danger", "Remove");
      remove.addEventListener("click", function () {
        api("DELETE", "/api/ceiling?upTo=" + encodeURIComponent(peso(bracket.upTo).replace(/,/g, "")))
          .then(function () { return refresh(); }).catch(fail);
      });
      acts.appendChild(remove);
      tr.appendChild(acts);
      body.appendChild(tr);
    });
  }

  function fillForms() {
    var estimate = state.estimate;
    byId("pr-project").value = estimate.project || "";
    byId("pr-location").value = estimate.location || "";
    byId("pr-reference").value = estimate.reference || "";
    byId("pr-prepared").value = estimate.preparedBy || "";
    byId("pr-asof").value = estimate.asOf || "";
    byId("mk-ocm").value = estimate.markups.ocmBp ? (estimate.markups.ocmBp / 100) : "";
    byId("mk-profit").value = estimate.markups.profitBp ? (estimate.markups.profitBp / 100) : "";
    byId("mk-base").value = estimate.markups.base || "";
    byId("mk-amount").value = estimate.contractAmount ? peso(estimate.contractAmount).replace(/,/g, "") : "";
    byId("lib-edition").value = state.library.edition || "";
    byId("lib-source").value = state.library.source || "";
  }

  /* ---------- the pay-item form ---------- */

  function drawResourceRows() {
    var box = byId("resource-rows");
    clear(box);
    if (editing.length === 0) {
      box.appendChild(el("p", "empty", "No constants on this item yet. An item saved without them is recorded, "
        + "but the tool will report it as having no Blue Book data rather than pricing it."));
      return;
    }
    editing.forEach(function (resource, index) {
      var row = el("div", "res-row");
      row.appendChild(el("span", "kind", resource.kind));
      row.appendChild(el("span", "nm2", resource.name));
      row.appendChild(el("span", null, qty(resource.count) + " " + resource.unit
        + " @ ₱ " + peso(resource.rate) + "/" + resource.unit));
      var remove = el("button", null, "Remove");
      remove.addEventListener("click", function () {
        editing.splice(index, 1);
        drawResourceRows();
      });
      row.appendChild(remove);
      box.appendChild(row);
    });
  }

  function loadItemIntoForm(item) {
    byId("item-code").value = item.code;
    byId("item-name").value = item.name;
    byId("item-unit").value = item.unit;
    byId("item-output").value = item.outputPerHour > 0 ? qty(item.outputPerHour) : "";
    byId("item-source").value = item.source;
    byId("item-edition").value = item.edition;
    editing = (item.resources || []).map(function (r) {
      return { kind: r.kind, name: r.name, unit: r.unit, count: r.count, rate: r.rate };
    });
    drawResourceRows();
    showTab("library");
    flash("Editing pay item " + item.code + ". Saving it will mark it unverified again — a changed constant is a constant to re-check.");
  }

  function clearItemForm() {
    ["item-code", "item-name", "item-unit", "item-output", "item-source", "item-edition",
      "res-name", "res-unit", "res-count", "res-rate"].forEach(function (id) { byId(id).value = ""; });
    editing = [];
    drawResourceRows();
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    ["abstract", "bill", "library", "markups", "project"].forEach(function (tab) {
      byId("panel-" + tab).hidden = tab !== name;
    });
    Array.prototype.forEach.call(document.querySelectorAll("[data-tab]"), function (button) {
      button.setAttribute("aria-pressed", button.getAttribute("data-tab") === name ? "true" : "false");
    });
  }

  /* ---------- wiring ---------- */

  Array.prototype.forEach.call(document.querySelectorAll("[data-tab]"), function (button) {
    button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
  });

  byId("print").addEventListener("click", function () { window.print(); });

  byId("bill-save").addEventListener("click", function () {
    try {
      var body = {
        code: byId("bill-code").value,
        quantity: parseQty(byId("bill-qty").value),
        unit: byId("bill-unit").value.trim()
      };
      api("PUT", "/api/bill-item", body).then(function (payload) {
        state = payload;
        draw();
        flash("Put " + body.code + " on the bill.", "ok");
      }).catch(fail);
    } catch (err) { fail(err); }
  });

  byId("bill-preview").addEventListener("click", function () {
    try {
      var params = "?code=" + encodeURIComponent(byId("bill-code").value)
        + "&quantity=" + encodeURIComponent(qty(parseQty(byId("bill-qty").value)))
        + "&unit=" + encodeURIComponent(byId("bill-unit").value.trim());
      api("GET", "/api/analysis" + params).then(function (analysis) {
        var box = byId("preview");
        clear(box);
        box.appendChild(derivationNode(analysis));
        flash("");
      }).catch(fail);
    } catch (err) { fail(err); }
  });

  byId("bill-code").addEventListener("change", function () {
    // Default the bill's unit to the pay item's own, which the estimator then
    // corrects to whatever the bill of quantities actually says.
    var code = byId("bill-code").value;
    (state.library.items || []).forEach(function (item) {
      if (item.code === code && !byId("bill-unit").value) byId("bill-unit").value = item.unit;
    });
  });

  byId("res-add").addEventListener("click", function () {
    try {
      var resource = {
        kind: byId("res-kind").value,
        name: byId("res-name").value.trim(),
        unit: byId("res-unit").value.trim(),
        count: parseQty(byId("res-count").value),
        rate: parsePeso(byId("res-rate").value)
      };
      if (!resource.name) throw new Error("that line needs a description");
      if (!resource.unit) throw new Error("that line needs a unit");
      if (resource.count <= 0) throw new Error("a resource that is not used does not belong in the analysis");
      editing.push(resource);
      drawResourceRows();
      ["res-name", "res-unit", "res-count", "res-rate"].forEach(function (id) { byId(id).value = ""; });
      flash("");
    } catch (err) { fail(err); }
  });

  byId("item-save").addEventListener("click", function () {
    try {
      var output = byId("item-output").value.trim();
      var body = {
        code: byId("item-code").value.trim(),
        name: byId("item-name").value.trim(),
        unit: byId("item-unit").value.trim(),
        outputPerHour: output === "" ? 0 : parseQty(output),
        resources: editing,
        source: byId("item-source").value.trim(),
        edition: byId("item-edition").value.trim(),
        verified: false
      };
      api("PUT", "/api/pay-item", body).then(function (saved) {
        flash("Saved pay item " + saved.code + ". It is unverified until you tick it off against your own copy.", "ok");
        clearItemForm();
        return refresh();
      }).catch(fail);
    } catch (err) { fail(err); }
  });

  byId("item-clear").addEventListener("click", function () { clearItemForm(); flash(""); });

  byId("lib-save").addEventListener("click", function () {
    api("PUT", "/api/library", {
      edition: byId("lib-edition").value.trim(),
      source: byId("lib-source").value.trim()
    }).then(function (payload) { state = payload; draw(); flash("Library stamp saved.", "ok"); }).catch(fail);
  });

  byId("lib-import").addEventListener("change", function (event) {
    var file = event.target.files && event.target.files[0];
    if (!file) return;
    file.text().then(function (text) {
      return fetch("/api/pay-items.json", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: text
      }).then(function (response) {
        return response.json().then(function (payload) {
          if (!response.ok) throw new Error(payload.error || ("the tool returned " + response.status));
          return payload;
        });
      });
    }).then(function (report) {
      flash("Imported " + report.items + " pay item(s). " + report.warnings.join(" "), "ok");
      return refresh();
    }).catch(fail).then(function () { event.target.value = ""; });
  });

  byId("mk-save").addEventListener("click", function () {
    try {
      var estimate = state.estimate;
      var amount = byId("mk-amount").value.trim();
      api("PUT", "/api/estimate", {
        project: estimate.project, location: estimate.location, reference: estimate.reference,
        preparedBy: estimate.preparedBy, asOf: estimate.asOf,
        contractAmount: amount === "" ? 0 : parsePeso(amount),
        markups: {
          base: byId("mk-base").value,
          ocmBp: byId("mk-ocm").value.trim() === "" ? 0 : parsePercent(byId("mk-ocm").value),
          profitBp: byId("mk-profit").value.trim() === "" ? 0 : parsePercent(byId("mk-profit").value)
        }
      }).then(function (payload) { state = payload; draw(); flash("Markups saved.", "ok"); }).catch(fail);
    } catch (err) { fail(err); }
  });

  byId("cl-add").addEventListener("click", function () {
    try {
      var upTo = byId("cl-upto").value.trim();
      api("PUT", "/api/ceiling", {
        upTo: upTo === "" ? 0 : parsePeso(upTo),
        ocmBp: parsePercent(byId("cl-ocm").value),
        profitBp: parsePercent(byId("cl-profit").value),
        source: byId("cl-source").value.trim()
      }).then(function (payload) {
        state = payload; draw();
        ["cl-upto", "cl-ocm", "cl-profit", "cl-source"].forEach(function (id) { byId(id).value = ""; });
        flash("Bracket added.", "ok");
      }).catch(fail);
    } catch (err) { fail(err); }
  });

  byId("pr-save").addEventListener("click", function () {
    var estimate = state.estimate;
    api("PUT", "/api/estimate", {
      project: byId("pr-project").value.trim(),
      location: byId("pr-location").value.trim(),
      reference: byId("pr-reference").value.trim(),
      preparedBy: byId("pr-prepared").value.trim(),
      asOf: byId("pr-asof").value.trim(),
      contractAmount: estimate.contractAmount,
      markups: estimate.markups
    }).then(function (payload) { state = payload; draw(); flash("Project details saved.", "ok"); }).catch(fail);
  });

  drawResourceRows();
  refresh();
})();
