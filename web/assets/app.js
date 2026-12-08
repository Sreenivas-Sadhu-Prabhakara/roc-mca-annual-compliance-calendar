/* ROC/MCA Annual Compliance Calendar — the local interface.
 *
 * Every rule lives in the Go package behind /api: the financial years, the due
 * dates, the states and the exposure all arrive worked out. This file draws
 * them and works nothing out for itself, so there is no second copy of the
 * Companies Act in here to drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a client's name or a note is whatever the user typed, and it goes into the
 * page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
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

  /* Money arrives as whole paise and is rendered in rupees with Indian digit
     grouping. The arithmetic was all done in Go; this only formats. */
  function rupees(paise) {
    var negative = paise < 0;
    if (negative) paise = -paise;
    var whole = Math.floor(paise / 100);
    var fraction = paise % 100;
    var digits = String(whole);
    var grouped = digits;
    if (digits.length > 3) {
      var head = digits.slice(0, digits.length - 3);
      var tail = digits.slice(digits.length - 3);
      var parts = [];
      while (head.length > 2) {
        parts.unshift(head.slice(head.length - 2));
        head = head.slice(0, head.length - 2);
      }
      if (head) parts.unshift(head);
      grouped = parts.join(",") + "," + tail;
    }
    var out = "₹" + grouped + "." + (fraction < 10 ? "0" : "") + fraction;
    return negative ? "-" + out : out;
  }

  /* ---------- what the page knows ---------- */

  var state = null;       // the last /api/state payload
  var chosen = null;      // the item open in the detail sheet
  var lastCalendar = null;

  var CHIP = {
    overdue: ["red", "Overdue"],
    urgent: ["red", "Urgent"],
    warn: ["amber", "Due soon"],
    notice: ["amber", "Coming up"],
    upcoming: ["", "Upcoming"],
    filed: ["green", "Filed"],
    "filed-late": ["amber", "Filed late"],
    "not-applicable": ["", "Not applicable"],
    undated: ["amber", "Undated"]
  };

  function chip(stateName) {
    var spec = CHIP[stateName] || ["", stateName];
    return el("span", "chip " + spec[0], spec[1]);
  }

  function asOf() { return byId("asof").value || ""; }

  function within() {
    var raw = byId("within").value;
    return raw === "" ? "" : String(Math.max(0, parseInt(raw, 10) || 0));
  }

  function entityById(id) {
    if (!state) return null;
    for (var i = 0; i < state.entities.length; i++) {
      if (state.entities[i].id === id) return state.entities[i];
    }
    return null;
  }

  function formByCode(code) {
    if (!state) return null;
    for (var i = 0; i < state.forms.length; i++) {
      if (state.forms[i].code === code) return state.forms[i];
    }
    return null;
  }

  /* ---------- tabs ---------- */

  var TABS = ["board", "agenda", "calendar", "entity", "settings", "rules"];

  function showTab(name) {
    TABS.forEach(function (tab) {
      byId("panel-" + tab).hidden = tab !== name;
    });
    document.querySelectorAll("[data-tab]").forEach(function (button) {
      button.setAttribute("aria-pressed", button.getAttribute("data-tab") === name ? "true" : "false");
    });
    if (name === "board") loadBoard();
    if (name === "agenda") loadAgenda();
    if (name === "calendar") loadCalendar();
  }

  /* ---------- counts strip ---------- */

  function countsStrip(target, counts, extra) {
    clear(target);
    var cells = [
      ["red", counts.overdue, "Overdue"],
      ["amber", counts.urgent + counts.warn, "Due soon"],
      ["", counts.notice + counts.upcoming, "Ahead"],
      ["green", counts.filed, "Filed"],
      ["amber", counts.filedLate, "Filed late"],
      ["grey", counts.notApplicable, "Not applicable"]
    ];
    if (extra) cells = cells.concat(extra);
    cells.forEach(function (cell) {
      var box = el("div", "c " + cell[0]);
      box.appendChild(el("div", "n", cell[1]));
      box.appendChild(el("div", "l", cell[2]));
      target.appendChild(box);
    });
  }

  function readyCell(ready, of) {
    var wrap = el("span", "ready");
    var bar = el("span", "bar");
    var fill = el("i", "w" + (of > 0 ? Math.round((ready / of) * 10) * 10 : 0));
    bar.appendChild(fill);
    wrap.appendChild(bar);
    wrap.appendChild(el("span", null, ready + "/" + of));
    return wrap;
  }

  /* ---------- the practice board ---------- */

  function loadBoard() {
    api("GET", "/api/portfolio" + query({ asOf: asOf() })).then(function (p) {
      var body = byId("board-table").querySelector("tbody");
      clear(body);
      countsStrip(byId("board-counts"), p.counts);
      byId("board-empty").hidden = p.rows.length > 0;
      byId("board-table").parentNode.hidden = p.rows.length === 0;
      byId("board-years").textContent = String(state ? state.defaults.portfolioYears : 3);

      var head = byId("board-headline");
      clear(head);
      head.className = "headline" + (p.exposure > 0 ? " late" : "");
      head.appendChild(el("div", "k", "Additional fee run up across the practice"));
      head.appendChild(el("div", "v", rupees(p.exposure)));
      var sub = el("div", "sub");
      if (p.perDay > 0) {
        sub.appendChild(el("span", null, "Growing by "));
        sub.appendChild(el("b", null, rupees(p.perDay)));
        sub.appendChild(el("span", null, " every further day, on the daily-fee forms still outstanding. "));
      } else if (p.exposure === 0) {
        sub.appendChild(el("span", null, "Nothing late that this tool prices. "));
      }
      if (p.unpriced > 0) {
        sub.appendChild(el("span", null, p.unpriced + " late " + (p.unpriced === 1 ? "filing is" : "filings are") +
          " not included: their fee steps by bands of a normal fee that depends on authorised capital, and this tool will not guess it."));
      }
      sub.appendChild(el("span", null, " Every rate is editable — check current rules."));
      head.appendChild(sub);

      p.rows.forEach(function (row) {
        var tr = el("tr");
        if (row.counts.overdue > 0) tr.className = "late";

        var name = el("td");
        name.appendChild(el("strong", null, row.name));
        if (row.registration) name.appendChild(el("span", "sub2", row.registration));
        tr.appendChild(name);
        tr.appendChild(el("td", null, row.kind));
        tr.appendChild(el("td", "num", row.counts.overdue));
        tr.appendChild(el("td", "num", row.counts.urgent + row.counts.warn));
        tr.appendChild(el("td", "num", row.counts.filed + row.counts.filedLate));

        var next = el("td", "mono");
        if (row.nextDue) {
          next.appendChild(el("span", null, row.nextDue));
          next.appendChild(el("span", "sub2", row.nextForm + " · " + row.nextLabel));
        } else {
          next.appendChild(el("span", null, "—"));
        }
        tr.appendChild(next);

        tr.appendChild(el("td", "num", rupees(row.exposure)));
        tr.appendChild(el("td", "num", row.perDay > 0 ? rupees(row.perDay) : "—"));

        var acts = el("td", "acts");
        var open = el("button", null, "Open calendar");
        open.addEventListener("click", function () {
          byId("cal-entity").value = row.entity;
          onEntityPicked();
          showTab("calendar");
        });
        acts.appendChild(open);
        var edit = el("button", null, "Edit");
        edit.addEventListener("click", function () {
          loadEntityForm(entityById(row.entity));
          showTab("entity");
        });
        acts.appendChild(edit);
        tr.appendChild(acts);
        body.appendChild(tr);
      });
    }).catch(fail);
  }

  /* ---------- the agenda ---------- */

  function loadAgenda() {
    var params = { asOf: asOf(), within: within() };
    byId("agenda-csv").href = "/api/agenda.csv" + query(params);
    byId("agenda-ics").href = "/api/agenda.ics" + query(params);
    byId("entities-csv").href = "/api/entities.csv" + query({ asOf: asOf() });

    api("GET", "/api/agenda" + query(params)).then(function (out) {
      countsStrip(byId("agenda-counts"), out.counts);
      var body = byId("agenda-table").querySelector("tbody");
      clear(body);
      byId("agenda-empty").hidden = out.items.length > 0;
      byId("agenda-table").parentNode.hidden = out.items.length === 0;

      out.items.forEach(function (item) {
        var tr = el("tr");
        if (item.state === "overdue") tr.className = "late";
        tr.appendChild(td(chip(item.state)));
        tr.appendChild(el("td", "mono", item.dueOn || "—"));

        var who = el("td");
        who.appendChild(el("strong", null, item.entityName));
        tr.appendChild(who);

        var what = el("td");
        what.appendChild(el("span", null, item.form));
        what.appendChild(el("span", "sub2", item.formName));
        tr.appendChild(what);

        tr.appendChild(el("td", null, item.periodLabel));
        tr.appendChild(el("td", "num", item.daysLeft));
        tr.appendChild(td(readyCell(item.ready, item.of)));
        tr.appendChild(el("td", "num", item.exposure.priced ? rupees(item.exposure.amount) : "—"));
        body.appendChild(tr);
      });
    }).catch(fail);
  }

  function td(child) {
    var cell = el("td");
    cell.appendChild(child);
    return cell;
  }

  /* ---------- one entity's calendar ---------- */

  function fillEntitySelect() {
    var select = byId("cal-entity");
    var previous = select.value;
    clear(select);
    state.entities.forEach(function (e) {
      var option = el("option", null, e.name + " · " + e.kind);
      option.value = e.id;
      select.appendChild(option);
    });
    if (previous && entityById(previous)) select.value = previous;
    onEntityPicked(true);
  }

  function onEntityPicked(keepYear) {
    var entity = entityById(byId("cal-entity").value);
    var select = byId("cal-fy");
    var previous = select.value;
    clear(select);
    if (!entity) return;
    entity.fyLabels.forEach(function (label) {
      var option = el("option", null, label);
      option.value = label;
      select.appendChild(option);
    });
    var want = keepYear && previous && entity.fyLabels.indexOf(previous) >= 0 ? previous : entity.defaultFY;
    if (want) select.value = want;
  }

  function loadCalendar() {
    var entity = byId("cal-entity").value;
    if (!entity) {
      byId("cal-empty").hidden = false;
      byId("cal-table").parentNode.hidden = true;
      clear(byId("cal-detail"));
      byId("cal-fyline").textContent = "";
      return;
    }
    var params = { entity: entity, fy: byId("cal-fy").value, asOf: asOf() };
    byId("cal-csv").href = "/api/calendar.csv" + query(params);

    api("GET", "/api/calendar" + query(params)).then(function (cal) {
      lastCalendar = cal;
      byId("cal-empty").hidden = cal.items.length > 0;
      byId("cal-table").parentNode.hidden = cal.items.length === 0;

      var line = byId("cal-fyline");
      clear(line);
      line.appendChild(el("span", null, "Financial year "));
      line.appendChild(el("b", null, cal.fyLabel));
      line.appendChild(el("span", null, " runs "));
      line.appendChild(el("b", null, cal.fy.start + " to " + cal.fy.end));
      if (cal.fy.first) {
        line.appendChild(el("span", null, " — the first financial year, so the annual general meeting has nine months rather than six."));
      } else {
        line.appendChild(el("span", null, "."));
      }
      if (cal.exposure > 0) {
        line.appendChild(el("span", null, " Additional fee run up so far: "));
        line.appendChild(el("b", null, rupees(cal.exposure)));
        line.appendChild(el("span", null, cal.unpriced > 0 ? ", plus " + cal.unpriced + " late " +
          (cal.unpriced === 1 ? "filing" : "filings") + " this tool will not price." : "."));
      }

      var body = byId("cal-table").querySelector("tbody");
      clear(body);
      cal.items.forEach(function (item) {
        var tr = el("tr");
        if (item.state === "overdue" || item.state === "filed-late") tr.className = "late";
        if (chosen && chosen.form === item.form && chosen.period === item.period) tr.className += " chosen";

        tr.appendChild(td(chip(item.state)));
        var what = el("td");
        what.appendChild(el("span", null, item.form));
        what.appendChild(el("span", "sub2", item.formName));
        tr.appendChild(what);
        tr.appendChild(el("td", null, item.periodLabel));
        tr.appendChild(el("td", "mono", item.dueOn || "not dated"));
        tr.appendChild(el("td", "num", item.dated ? item.daysLeft : "—"));
        tr.appendChild(td(readyCell(item.ready, item.of)));
        tr.appendChild(el("td", "num", item.exposure.priced ? rupees(item.exposure.amount) : "—"));

        var acts = el("td", "acts");
        var open = el("button", null, "Open");
        open.addEventListener("click", function () { openItem(item); });
        acts.appendChild(open);
        tr.appendChild(acts);
        body.appendChild(tr);
      });

      // Keep the open sheet in step with the figures that were just reloaded.
      if (chosen) {
        var again = null;
        cal.items.forEach(function (item) {
          if (item.form === chosen.form && item.period === chosen.period) again = item;
        });
        if (again) openItem(again, true); else { chosen = null; clear(byId("cal-detail")); }
      }
    }).catch(fail);
  }

  function openItem(item, quiet) {
    chosen = item;
    var form = formByCode(item.form) || {};
    var sheet = el("div", "sheet");

    sheet.appendChild(el("h3", null, item.form + " — " + item.formName));
    sheet.appendChild(el("p", "rule", form.rule || item.rule));
    if (form.what) sheet.appendChild(el("p", "why", form.what));

    var dl = el("dl");
    function pair(key, value, late) {
      // Each label and value go in their own box: a bare dt/dd pair in a grid
      // puts the two halves of one fact in different columns.
      var box = el("div");
      box.appendChild(el("dt", null, key));
      box.appendChild(el("dd", late ? "late" : null, value));
      dl.appendChild(box);
    }
    pair("Entity", item.entityName);
    pair("Period", item.periodLabel);
    pair("Due on", item.dueOn || "not dated");
    pair(item.daysLeft < 0 ? "Days late" : "Days left",
      item.dated ? Math.abs(item.daysLeft) : "—", item.daysLeft < 0);
    pair("Status", (CHIP[item.state] || ["", item.state])[1]);
    if (item.filedOn) pair("Filed on", item.filedOn);
    if (item.srn) pair("SRN", item.srn);
    sheet.appendChild(dl);

    sheet.appendChild(el("p", "why", "How this date is arrived at: " + item.dueNote));
    if (form.dueRule) sheet.appendChild(el("p", "fee", "The rule: " + form.dueRule));

    var fee = el("p", "fee");
    if (item.exposure.priced && item.exposure.amount > 0) {
      fee.appendChild(el("strong", null, rupees(item.exposure.amount)));
      fee.appendChild(el("span", null, " so far, " + item.exposure.daysLate + " day" +
        (item.exposure.daysLate === 1 ? "" : "s") + " late"));
      if (item.exposure.model === "per-day") {
        fee.appendChild(el("span", null, " at " + rupees(item.exposure.rate) + " a day"));
        if (item.state === "overdue") {
          fee.appendChild(el("span", null, "; " + rupees(item.exposure.tomorrow) + " tomorrow"));
        }
      }
      if (item.exposure.model === "per-person") {
        fee.appendChild(el("span", null, " at " + rupees(item.exposure.rate) + " for each of " +
          item.exposure.persons + " holder" + (item.exposure.persons === 1 ? "" : "s")));
      }
      fee.appendChild(el("span", null, ". "));
    }
    fee.appendChild(el("span", null, item.exposure.note || form.feeNote || ""));
    sheet.appendChild(fee);

    // record what happened
    var record = el("div", "record");
    var statusField = el("div", "field");
    statusField.appendChild(el("label", null, "Status"));
    var statusSelect = el("select");
    [["pending", "Pending"], ["filed", item.form === "AGM" ? "Held" : "Filed"],
      ["not-applicable", "Not applicable"]].forEach(function (pair2) {
      var option = el("option", null, pair2[1]);
      option.value = pair2[0];
      statusSelect.appendChild(option);
    });
    statusSelect.value = item.status;
    statusField.appendChild(statusSelect);
    record.appendChild(statusField);

    var dateField = el("div", "field");
    dateField.appendChild(el("label", null, item.form === "AGM" ? "Date held" : "Date filed"));
    var dateWrap = el("div", "inp");
    var dateInput = el("input");
    dateInput.type = "date";
    dateInput.value = item.filedOn || "";
    dateWrap.appendChild(dateInput);
    dateField.appendChild(dateWrap);
    record.appendChild(dateField);

    var extraField = el("div", "field");
    var extraLabel = el("label", null, "SRN, or the reason it does not apply");
    extraField.appendChild(extraLabel);
    var extraWrap = el("div", "inp");
    var extraInput = el("input");
    extraInput.type = "text";
    extraInput.maxLength = 200;
    extraInput.value = item.status === "not-applicable" ? item.reason : item.srn;
    extraWrap.appendChild(extraInput);
    extraField.appendChild(extraWrap);
    record.appendChild(extraField);
    sheet.appendChild(record);

    var buttons = el("div", "btnrow");
    var save = el("button", "btn", "Save");
    save.type = "button";
    save.addEventListener("click", function () {
      var payload = {
        entity: item.entity, form: item.form, period: item.period,
        status: statusSelect.value, on: dateInput.value || "",
        srn: statusSelect.value === "not-applicable" ? "" : extraInput.value,
        reason: statusSelect.value === "not-applicable" ? extraInput.value : "",
        note: item.note || "", done: null
      };
      api("PUT", "/api/filing", payload).then(function () {
        flash(item.form + " updated for " + item.entityName + ".", "ok");
        loadCalendar();
      }).catch(fail);
    });
    buttons.appendChild(save);

    var clearButton = el("button", "btn ghost danger", "Clear this record");
    clearButton.type = "button";
    clearButton.addEventListener("click", function () {
      api("DELETE", "/api/filing" + query({ entity: item.entity, form: item.form, period: item.period }))
        .then(function () {
          flash(item.form + " put back to pending.", "ok");
          loadCalendar();
        }).catch(fail);
    });
    buttons.appendChild(clearButton);

    var closeButton = el("button", "btn ghost", "Close");
    closeButton.type = "button";
    closeButton.addEventListener("click", function () {
      chosen = null;
      clear(byId("cal-detail"));
      loadCalendar();
    });
    buttons.appendChild(closeButton);
    sheet.appendChild(buttons);

    // the document checklist
    if (item.checklist.length) {
      sheet.appendChild(el("h4", null, "The papers this form needs"));
      var list = el("ul", "ticks");
      item.checklist.forEach(function (tick, index) {
        var li = el("li", tick.done ? "done" : null);
        var label = el("label");
        var box = el("input");
        box.type = "checkbox";
        box.checked = tick.done;
        box.addEventListener("change", function () {
          api("PUT", "/api/checklist", {
            entity: item.entity, form: item.form, period: item.period,
            index: index, done: box.checked
          }).then(function () { loadCalendar(); }).catch(function (err) {
            box.checked = !box.checked;
            fail(err);
          });
        });
        label.appendChild(box);
        label.appendChild(el("span", null, tick.text));
        li.appendChild(label);
        list.appendChild(li);
      });
      sheet.appendChild(list);
    }

    var target = byId("cal-detail");
    clear(target);
    target.appendChild(sheet);
    if (!quiet) target.scrollIntoView({ block: "nearest" });
  }

  /* ---------- the entity form ---------- */

  function fillKinds() {
    var select = byId("ent-kind");
    clear(select);
    state.kinds.forEach(function (kind) {
      var option = el("option", null, kind.label);
      option.value = kind.code;
      select.appendChild(option);
    });
  }

  function entityFormValues() {
    return {
      id: byId("ent-id").value,
      name: byId("ent-name").value,
      kind: byId("ent-kind").value,
      registration: byId("ent-reg").value,
      incorporatedOn: byId("ent-inc").value,
      smallCompany: byId("ent-small").checked,
      extendFirstFY: byId("ent-extend").checked,
      dinHolders: parseInt(byId("ent-dins").value, 10) || 0,
      msmeSuppliers: byId("ent-msme").checked,
      auditorAppointedOn: byId("ent-auditor").value,
      contact: byId("ent-contact").value,
      notes: byId("ent-notes").value
    };
  }

  function loadEntityForm(entity) {
    byId("ent-id").value = entity ? entity.id : "";
    byId("ent-name").value = entity ? entity.name : "";
    byId("ent-kind").value = entity ? entity.kind : "private";
    byId("ent-reg").value = entity ? entity.registration : "";
    byId("ent-inc").value = entity ? entity.incorporatedOn : "";
    byId("ent-small").checked = entity ? entity.smallCompany : false;
    byId("ent-extend").checked = entity ? entity.extendFirstFY : false;
    byId("ent-dins").value = entity ? entity.dinHolders : "";
    byId("ent-msme").checked = entity ? entity.msmeSuppliers : false;
    byId("ent-auditor").value = entity ? entity.auditorAppointedOn : "";
    byId("ent-contact").value = entity ? entity.contact : "";
    byId("ent-notes").value = entity ? entity.notes : "";
    byId("ent-delete").hidden = !entity;
    byId("ent-save").textContent = entity ? "Save changes" : "Add this entity";
    onKindChanged();
    describeFirstYear(entity);
  }

  function onKindChanged() {
    var llp = byId("ent-kind").value === "llp";
    byId("ent-extend-wrap").hidden = !llp;
    if (llp) {
      byId("ent-small").checked = false;
      byId("ent-msme").checked = false;
      byId("ent-auditor").value = "";
    } else {
      byId("ent-extend").checked = false;
    }
  }

  function describeFirstYear(entity) {
    var note = byId("ent-fy-preview");
    if (!entity || !entity.firstFY || !entity.firstFY.start) {
      note.textContent = "Save the entity and its financial years, due dates and checklists appear under Entity calendar.";
      return;
    }
    note.textContent = "First financial year: " + entity.firstFY.start + " to " + entity.firstFY.end +
      ". Years on the register: " + entity.fyLabels.join(", ") + ".";
  }

  /* ---------- settings ---------- */

  function fillSettings() {
    byId("tier-notice").value = state.tiers.noticeDays;
    byId("tier-warn").value = state.tiers.warnDays;
    byId("tier-urgent").value = state.tiers.urgentDays;
    byId("prac-name").value = state.practice.name;
    byId("prac-contact").value = state.practice.contact;
    // The topbar has room for the file's name; the whole path is on the
    // settings tab, where somebody looking for it will go.
    byId("data-file").textContent = state.dataFile.split("/").pop();
    byId("data-file").title = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;

    var list = byId("rate-list");
    clear(list);
    state.rates.forEach(function (rate) {
      var form = formByCode(rate.form) || {};
      var row = el("div", "rate" + (rate.model === "slab" || rate.model === "none" ? " unpriced" : ""));
      var who = el("div", "who2");
      var heading = el("h4");
      heading.appendChild(el("span", null, rate.form + " — " + (form.name || "")));
      heading.appendChild(el("span", "caveat", "check current rules"));
      who.appendChild(heading);
      who.appendChild(el("p", null, rate.note));
      row.appendChild(who);

      var field = el("div", "field");
      field.appendChild(el("label", null, rate.model === "per-person" ? "Rupees per person" : "Rupees per day"));
      var wrap = el("div", "inp");
      var input = el("input");
      input.type = "number";
      input.min = "0";
      input.step = "1";
      input.value = String(Math.round(rate.rate / 100));
      input.setAttribute("data-rate-form", rate.form);
      wrap.appendChild(input);
      field.appendChild(wrap);
      row.appendChild(field);
      list.appendChild(row);
    });
  }

  function saveSettings() {
    var rates = {};
    document.querySelectorAll("[data-rate-form]").forEach(function (input) {
      var value = parseInt(input.value, 10);
      if (isNaN(value) || value < 0) value = 0;
      rates[input.getAttribute("data-rate-form")] = value * 100;
    });
    api("PUT", "/api/settings", {
      practice: { name: byId("prac-name").value, contact: byId("prac-contact").value },
      tiers: {
        noticeDays: parseInt(byId("tier-notice").value, 10) || 0,
        warnDays: parseInt(byId("tier-warn").value, 10) || 0,
        urgentDays: parseInt(byId("tier-urgent").value, 10) || 0
      },
      rates: rates
    }).then(function (fresh) {
      adopt(fresh);
      flash("Settings saved.", "ok");
    }).catch(fail);
  }

  /* ---------- the rules tab ---------- */

  function fillRules() {
    var list = byId("rule-list");
    clear(list);
    state.forms.forEach(function (form) {
      var card = el("div", "rulecard");
      card.appendChild(el("h4", null, form.code + " — " + form.name));
      card.appendChild(el("p", "cite", form.rule));
      card.appendChild(el("p", null, form.what));
      card.appendChild(el("p", null, form.dueRule));
      var kinds = form.kinds.map(function (code) {
        for (var i = 0; i < state.kinds.length; i++) {
          if (state.kinds[i].code === code) return state.kinds[i].label;
        }
        return code;
      });
      card.appendChild(el("p", "kinds", "Applies to: " + kinds.join(", ") + ". Late fee: " + form.feeNote));
      list.appendChild(card);
    });
  }

  /* ---------- wiring ---------- */

  function adopt(fresh) {
    state = fresh;
    fillEntitySelect();
    fillSettings();
    fillRules();
  }

  function refresh() {
    return api("GET", "/api/state" + query({ asOf: asOf() })).then(function (fresh) {
      var keepKind = byId("ent-kind").value;
      adopt(fresh);
      if (keepKind) byId("ent-kind").value = keepKind;
      var open = TABS.filter(function (tab) { return !byId("panel-" + tab).hidden; })[0];
      if (open === "board") loadBoard();
      if (open === "agenda") loadAgenda();
      if (open === "calendar") loadCalendar();
    });
  }

  function start() {
    document.querySelectorAll("[data-tab]").forEach(function (button) {
      button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
    });
    byId("asof").addEventListener("change", function () { refresh().catch(fail); });
    byId("within").addEventListener("change", function () { loadAgenda(); });
    byId("cal-entity").addEventListener("change", function () { onEntityPicked(); loadCalendar(); });
    byId("cal-fy").addEventListener("change", function () { chosen = null; loadCalendar(); });
    byId("ent-kind").addEventListener("change", onKindChanged);
    byId("ent-clear").addEventListener("click", function () { loadEntityForm(null); flash(""); });
    byId("settings-save").addEventListener("click", saveSettings);

    byId("entity-form").addEventListener("submit", function (event) {
      event.preventDefault();
      api("PUT", "/api/entity", entityFormValues()).then(function (saved) {
        return refresh().then(function () {
          loadEntityForm(entityById(saved.id));
          flash(saved.name + " saved.", "ok");
          byId("cal-entity").value = saved.id;
          onEntityPicked();
        });
      }).catch(fail);
    });

    byId("ent-delete").addEventListener("click", function () {
      var id = byId("ent-id").value;
      var entity = entityById(id);
      if (!entity) return;
      if (!window.confirm("Remove " + entity.name + " and everything recorded against it? This cannot be undone.")) return;
      api("DELETE", "/api/entity" + query({ id: id })).then(function () {
        return refresh().then(function () {
          loadEntityForm(null);
          flash(entity.name + " removed.", "ok");
        });
      }).catch(fail);
    });

    api("GET", "/api/state").then(function (fresh) {
      byId("asof").value = fresh.today;
      byId("within").value = fresh.defaults.agendaDays;
      adopt(fresh);
      fillKinds();
      loadEntityForm(null);
      showTab("board");
    }).catch(fail);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
})();
