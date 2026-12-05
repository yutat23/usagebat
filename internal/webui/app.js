// Progressive enhancement. Every control on the page is a form that works on
// its own; this only makes the round trip quieter, so a browser that refuses
// to run the script still gets a working settings screen.
//
// The gain is not really the spinner. A full page reload re-reads the history
// file and redraws every chart in order to change one checkbox, and it throws
// away where the reader had scrolled to.
(function () {
  "use strict";

  document.documentElement.classList.add("js");

  // Changes are applied one at a time, in the order they were made. A change
  // made while another is in flight waits its turn instead of being dropped:
  // ticking two boxes in quick succession has to tick both.
  var queue = [];
  var running = false;
  var toastTimer = 0;

  function markBusy(on) {
    document.body.classList.toggle("busy", on);
  }

  function showStatus(message, error) {
    var status = document.getElementById("settings-status");
    if (!status) return;
    window.clearTimeout(toastTimer);
    status.textContent = message || "";
    status.classList.toggle("error", !!error);
    status.hidden = !message;
    // A failure stays until the next change: it may need reading twice.
    if (message && !error) {
      toastTimer = window.setTimeout(function () { status.hidden = true; }, 3000);
    }
  }

  function label(name) {
    var nav = document.querySelector("[data-saved-label]");
    return nav ? nav.getAttribute("data-" + name + "-label") || "" : "";
  }

  function selectTab(id, updateHash) {
    var panels = document.querySelectorAll("[data-tab-panel]");
    var buttons = document.querySelectorAll("[data-tab-target]");
    var found = false;
    for (var i = 0; i < panels.length; i++) {
      if (panels[i].getAttribute("data-tab-panel") === id) found = true;
    }
    if (!found) id = "overview";
    for (var p = 0; p < panels.length; p++) {
      var panelActive = panels[p].getAttribute("data-tab-panel") === id;
      panels[p].classList.toggle("active", panelActive);
      panels[p].hidden = !panelActive;
    }
    for (var b = 0; b < buttons.length; b++) {
      var buttonActive = buttons[b].getAttribute("data-tab-target") === id;
      buttons[b].setAttribute("aria-selected", buttonActive ? "true" : "false");
      buttons[b].tabIndex = buttonActive ? 0 : -1;
    }
    if (updateHash && window.history && window.history.replaceState) {
      window.history.replaceState(null, "", "#" + id);
      window.scrollTo(0, 0);
    }
  }

  function bindTabs() {
    var buttons = document.querySelectorAll("[data-tab-target]");
    var initial = window.location.hash ? window.location.hash.slice(1) : "overview";
    selectTab(initial, false);
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].addEventListener("click", function (event) {
        selectTab(event.currentTarget.getAttribute("data-tab-target"), true);
      });
      buttons[i].addEventListener("keydown", function (event) {
        var all = Array.prototype.slice.call(document.querySelectorAll("[data-tab-target]"));
        var at = all.indexOf(event.currentTarget);
        var next;
        switch (event.key) {
          case "ArrowDown": case "ArrowRight": next = all[(at + 1) % all.length]; break;
          case "ArrowUp": case "ArrowLeft": next = all[(at - 1 + all.length) % all.length]; break;
          case "Home": next = all[0]; break;
          case "End": next = all[all.length - 1]; break;
          default: return;
        }
        event.preventDefault();
        next.focus();
        selectTab(next.getAttribute("data-tab-target"), true);
      });
    }
  }

  // A segmented control is one radio group: arrow keys move the choice and
  // only the chosen segment sits in the tab order.
  function bindSegments() {
    var groups = document.querySelectorAll(".segmented");
    for (var i = 0; i < groups.length; i++) {
      var buttons = Array.prototype.slice.call(groups[i].querySelectorAll('button[role="radio"]'));
      var checked = buttons.filter(function (b) { return b.getAttribute("aria-checked") === "true"; })[0] || buttons[0];
      buttons.forEach(function (b) {
        b.tabIndex = b === checked ? 0 : -1;
        b.addEventListener("keydown", function (event) {
          var members = Array.prototype.slice.call(
            event.currentTarget.form.querySelectorAll('button[role="radio"]')).filter(function (r) { return !r.disabled; });
          var at = members.indexOf(event.currentTarget);
          var next;
          if (event.key === "ArrowDown" || event.key === "ArrowRight") next = members[(at + 1) % members.length];
          else if (event.key === "ArrowUp" || event.key === "ArrowLeft") next = members[(at - 1 + members.length) % members.length];
          else return;
          event.preventDefault();
          next.focus();
          enqueue(next.form, next);
        });
      });
    }
  }

  // Lone radio rows behave as one group the same way.
  function bindRadios() {
    var radios = document.querySelectorAll('.switch-row[role="radio"][data-group]');
    for (var i = 0; i < radios.length; i++) {
      var radio = radios[i];
      var group = groupOf(radio);
      var anyChecked = false;
      for (var g = 0; g < group.length; g++) {
        if (group[g].getAttribute("aria-checked") === "true") anyChecked = true;
      }
      radio.tabIndex = radio.getAttribute("aria-checked") === "true" || (!anyChecked && group[0] === radio) ? 0 : -1;
      radio.addEventListener("keydown", function (event) {
        var members = groupOf(event.currentTarget).filter(function (r) { return !r.disabled; });
        var at = members.indexOf(event.currentTarget);
        var next;
        if (event.key === "ArrowDown" || event.key === "ArrowRight") next = members[(at + 1) % members.length];
        else if (event.key === "ArrowUp" || event.key === "ArrowLeft") next = members[(at - 1 + members.length) % members.length];
        else return;
        event.preventDefault();
        next.focus();
        enqueue(next.form);
      });
    }
  }

  function groupOf(radio) {
    var name = radio.getAttribute("data-group");
    return Array.prototype.slice.call(
      document.querySelectorAll('.switch-row[role="radio"][data-group="' + name + '"]'));
  }

  // Rows carry their own colour picker and hex field; either edits the value.
  function bindColors() {
    var pairs = document.querySelectorAll(".color-field");
    for (var i = 0; i < pairs.length; i++) {
      (function (pair) {
        var swatch = pair.querySelector(".color-swatch");
        var text = pair.querySelector('input[name="value"]');
        swatch = swatch || pair.querySelector(".swatch");
        if (!swatch || !text) return;
        swatch.addEventListener("input", function () { text.value = swatch.value.toUpperCase(); });
        swatch.addEventListener("change", function () {
          text.value = swatch.value.toUpperCase();
          if (text.form.reportValidity()) enqueue(text.form);
        });
        text.addEventListener("input", function () {
          if (/^#[0-9a-fA-F]{6}$/.test(text.value)) swatch.value = text.value.toLowerCase();
        });
      })(pairs[i]);
    }
  }

  function sessionEnded(error) {
    return error && (error.sessionEnded || error instanceof TypeError);
  }

  // Swap in a freshly rendered copy. The light page leaves the charts out, and
  // the ones on screen are kept: re-reading the history file and redrawing
  // every chart to flip a checkbox was most of what a change cost.
  //
  // What the reader is in the middle of survives the swap: the field that had
  // focus, anything typed and not yet saved, and the scroll position.
  function reload(full) {
    var headers = { "X-Requested-With": "fetch" };
    if (!full) headers["X-Partial"] = "light";
    return fetch(window.location.pathname, { credentials: "same-origin", headers: headers })
      .then(function (response) {
        if (response.status === 401 || response.status === 403) {
          var e = new Error(response.status);
          e.sessionEnded = true;
          throw e;
        }
        if (!response.ok) throw new Error(response.status);
        return response.text();
      })
      .then(function (html) {
        var next = new DOMParser().parseFromString(html, "text/html");
        var fresh = next.querySelector("main");
        var here = document.querySelector("main");
        if (!fresh || !here) return;
        var freshCharts = fresh.querySelector("#charts[data-keep]");
        var oldCharts = here.querySelector("#charts");
        if (freshCharts && oldCharts) freshCharts.replaceWith(oldCharts);

        var focused = document.activeElement && document.activeElement.id;
        var edits = [];
        var fields = here.querySelectorAll("input[id], select[id]");
        for (var i = 0; i < fields.length; i++) {
          var f = fields[i];
          if (f.type !== "hidden" && f.value !== f.defaultValue && f.tagName === "INPUT") {
            edits.push([f.id, f.value]);
          }
        }
        here.replaceWith(fresh);
        // The sidebar follows the service order and each service's state,
        // and its buttons are bound again below, so it is swapped too.
        var freshNav = next.querySelector('.sidebar [role="tablist"]');
        var hereNav = document.querySelector('.sidebar [role="tablist"]');
        if (freshNav && hereNav) hereNav.replaceWith(freshNav);
        for (var j = 0; j < edits.length; j++) {
          var field = document.getElementById(edits[j][0]);
          if (field) field.value = edits[j][1];
        }
        bind();
        if (focused) {
          var target = document.getElementById(focused);
          if (target) target.focus({ preventScroll: true });
        }
      });
  }

  // A form with several buttons posts the id of the one pressed, and that
  // button may carry its own question and its own word for "done".
  function enqueue(form, button) {
    var own = function (name) {
      return (button && button.getAttribute(name)) || form.getAttribute(name);
    };
    var confirmText = own("data-confirm");
    if (confirmText && !window.confirm(confirmText)) return;
    var body = new URLSearchParams(new FormData(form));
    if (button && button.name) body.set(button.name, button.value);
    queue.push({
      action: form.action,
      body: body,
      done: own("data-done") || label("saved"),
      full: form.hasAttribute("data-full"),
    });
    if (!running) runQueue();
  }

  function runQueue() {
    var job = queue.shift();
    if (!job) {
      running = false;
      markBusy(false);
      return;
    }
    running = true;
    markBusy(true);
    showStatus("", false);
    fetch(job.action, {
      method: "POST",
      credentials: "same-origin",
      headers: { "X-Requested-With": "fetch" },
      body: job.body,
    })
      .then(function (response) {
        if (response.status === 401 || response.status === 403) {
          var e = new Error(response.status);
          e.sessionEnded = true;
          throw e;
        }
        if (response.ok) return reload(job.full || queue.some(function (j) { return j.full; }));
        return response.text().then(function (message) {
          // The change was refused, but the page may still show the state
          // from before the click; redraw it so the two agree.
          return reload(false).then(function () {
            throw new Error(message.trim() || response.status);
          });
        });
      })
      .then(function () {
        showStatus(job.done, false);
        runQueue();
      })
      .catch(function (error) {
        // The rest of the queue was made against a page that is now out of
        // date, or a server that is gone; do not apply it blindly.
        queue = [];
        running = false;
        markBusy(false);
        if (sessionEnded(error)) showStatus(label("session-ended"), true);
        else showStatus(label("save-error") + ": " + error.message, true);
      });
  }

  function bind() {
    var forms = document.querySelectorAll("form[data-async]");
    for (var i = 0; i < forms.length; i++) {
      forms[i].addEventListener("submit", function (event) {
        event.preventDefault();
        var form = event.currentTarget;
        var button = event.submitter && event.submitter.name ? event.submitter : null;
        if (button ? button.disabled : form.querySelector('button[type="submit"]:disabled')) return;
        enqueue(form, button);
      });
      // A field with its own button (adding an account by path) waits for it;
      // every other field saves as soon as it is changed.
      if (forms[i].hasAttribute("data-manual")) continue;
      var fields = forms[i].querySelectorAll('input[name="value"], select[name="value"]');
      for (var j = 0; j < fields.length; j++) {
        fields[j].addEventListener("change", function (event) {
          var form = event.currentTarget.form;
          if (form && form.reportValidity()) enqueue(form);
        });
      }
    }
    bindTabs();
    bindSegments();
    bindRadios();
    bindColors();
    bindCharts();
  }

  function visibleSvg(figure) {
    var svgs = figure.querySelectorAll("svg");
    for (var i = 0; i < svgs.length; i++) {
      if (svgs[i].getClientRects().length) return svgs[i];
    }
    return null;
  }

  function svgScale(svg) {
    var rect = svg.getBoundingClientRect();
    var vb = svg.viewBox.baseVal;
    var scale = Math.min(rect.width / vb.width, rect.height / vb.height);
    return {
      scale: scale,
      ox: (rect.width - vb.width * scale) / 2,
      oy: (rect.height - vb.height * scale) / 2,
      rect: rect,
    };
  }

  function toViewBox(svg, clientX, clientY) {
    var s = svgScale(svg);
    return {
      x: (clientX - s.rect.left - s.ox) / s.scale,
      y: (clientY - s.rect.top - s.oy) / s.scale,
      scale: s.scale,
    };
  }

  function toPage(svg, figure, x, y) {
    var s = svgScale(svg);
    var fig = figure.getBoundingClientRect();
    return {
      x: s.rect.left - fig.left + s.ox + x * s.scale,
      y: s.rect.top - fig.top + s.oy + y * s.scale,
      scale: s.scale,
    };
  }

  function lowerBound(pts, x) {
    var lo = 0, hi = pts.length;
    while (lo < hi) {
      var mid = (lo + hi) >> 1;
      if (pts[mid].x < x) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  }

  function nearestPoint(pts, at, radius) {
    var right = lowerBound(pts, at.x);
    var left = right - 1;
    var nearest = pts[right];
    if (!nearest || (left >= 0 && at.x - pts[left].x < nearest.x - at.x)) {
      nearest = pts[left];
    }
    if (!radius) return nearest;

    // Nearby line samples can overlap horizontally. Use both coordinates
    // within a few screen pixels so the point at the bottom of a dip wins
    // when the pointer is on it.
    var bestDistance = Infinity;
    for (var i = lowerBound(pts, at.x - radius); i < pts.length && pts[i].x <= at.x + radius; i++) {
      var dx = pts[i].x - at.x;
      var dy = pts[i].y - at.y;
      var distance = dx * dx + dy * dy;
      if (distance < bestDistance) {
        nearest = pts[i];
        bestDistance = distance;
      }
    }
    return nearest;
  }

  function hoverData(figure) {
    if (figure._hover !== undefined) return figure._hover;
    var raw = figure.getAttribute("data-hover");
    if (!raw) {
      figure._hover = null;
      return null;
    }
    try {
      figure._hover = JSON.parse(raw);
    } catch (e) {
      figure._hover = null;
    }
    return figure._hover;
  }

  function bindCharts() {
    var tip = document.getElementById("chart-tip");
    if (!tip) {
      tip = document.createElement("div");
      tip.id = "chart-tip";
      document.body.appendChild(tip);
    }
    tip.hidden = true;
    var figures = document.querySelectorAll("figure.chart[data-hover]");
    for (var i = 0; i < figures.length; i++) {
      bindChart(figures[i], tip);
    }
    var zoomable = document.querySelectorAll("figure.chart[data-zoom]");
    for (var z = 0; z < zoomable.length; z++) {
      bindZoom(zoomable[z]);
    }
  }

  // Clicking a chart, or pressing Enter on it, opens it large. The large copy
  // is drawn by the server on a bigger canvas rather than scaled up, so its
  // lines gain detail while its labels keep their size.
  function bindZoom(figure) {
    // The charts survive a light reload, and are bound again after it.
    if (figure._zoomBound) return;
    figure._zoomBound = true;
    figure.addEventListener("click", function () { openZoom(figure); });
    figure.addEventListener("keydown", function (event) {
      if (event.key === "Enter") {
        event.preventDefault();
        openZoom(figure);
      }
    });
  }

  function zoomDialog() {
    var dialog = document.getElementById("zoom");
    if (dialog) return dialog;
    dialog = document.createElement("dialog");
    dialog.id = "zoom";
    dialog.className = "zoom";
    var close = document.createElement("button");
    close.type = "button";
    close.className = "zoom-close";
    close.textContent = "\u00d7";
    close.setAttribute("aria-label", label("close"));
    close.addEventListener("click", function () { dialog.close(); });
    var body = document.createElement("div");
    body.className = "zoom-body";
    dialog.appendChild(close);
    dialog.appendChild(body);
    // A click on the backdrop lands on the dialog itself.
    dialog.addEventListener("click", function (event) {
      if (event.target === dialog) dialog.close();
    });
    dialog.addEventListener("close", function () {
      var tip = document.getElementById("chart-tip");
      if (tip) {
        tip.hidden = true;
        document.body.appendChild(tip);
      }
      body.textContent = "";
      if (dialog._opener && document.body.contains(dialog._opener)) dialog._opener.focus();
    });
    document.body.appendChild(dialog);
    return dialog;
  }

  function openZoom(figure) {
    var id = figure.getAttribute("data-zoom");
    var dialog = zoomDialog();
    if (!id || dialog.open) return;
    var body = dialog.querySelector(".zoom-body");
    var tip = document.getElementById("chart-tip");
    // The dialog sits above everything else on the page, so the readout has
    // to move inside it to be seen.
    if (tip) {
      tip.hidden = true;
      dialog.appendChild(tip);
    }
    dialog._opener = figure;
    body.textContent = "";
    var wait = document.createElement("div");
    wait.className = "zoom-wait";
    wait.textContent = "\u2026";
    body.appendChild(wait);
    dialog.showModal();

    fetch("/chart?id=" + encodeURIComponent(id), { credentials: "same-origin" })
      .then(function (response) {
        if (response.status === 401 || response.status === 403) {
          var e = new Error(response.status);
          e.sessionEnded = true;
          throw e;
        }
        if (!response.ok) throw new Error(response.status);
        return response.text();
      })
      .then(function (html) {
        var large = new DOMParser().parseFromString(html, "text/html").querySelector("figure.chart");
        if (!large || !dialog.open) return;
        body.textContent = "";
        body.appendChild(large);
        if (tip && large.hasAttribute("data-hover")) bindChart(large, tip);
        large.focus({ preventScroll: true });
      })
      .catch(function (error) {
        dialog.close();
        if (error && error.sessionEnded) showStatus(label("session-ended"), true);
      });
  }

  function bindChart(figure, tip) {
    var cross = figure.querySelector(".chart-cross");
    if (!cross) {
      cross = document.createElement("div");
      cross.className = "chart-cross";
      figure.appendChild(cross);
    }
    var dot = figure.querySelector(".chart-dot");
    if (!dot) {
      dot = document.createElement("div");
      dot.className = "chart-dot";
      figure.appendChild(dot);
    }
    var cell = figure.querySelector(".chart-cell");
    if (!cell) {
      cell = document.createElement("div");
      cell.className = "chart-cell";
      figure.appendChild(cell);
    }

    function hide() {
      tip.hidden = true;
      cross.style.display = "none";
      dot.style.display = "none";
      cell.style.display = "none";
    }

    // show places the readout on one point. The pointer passes where it is;
    // the keyboard passes the point's own position, so the tip sits on it.
    function show(data, svg, pt, clientX, clientY) {
      var plot = data.p;
      tip.hidden = false;
      tip.textContent = pt.l;
      var pos = toPage(svg, figure, pt.x, pt.y);
      if (clientX === undefined) {
        var fig = figure.getBoundingClientRect();
        clientX = fig.left + pos.x;
        clientY = fig.top + pos.y;
      }
      var left = clientX + 12;
      var top = clientY + 16;
      if (left + tip.offsetWidth > window.innerWidth - 8) left = clientX - tip.offsetWidth - 12;
      if (top + tip.offsetHeight > window.innerHeight - 8) top = clientY - tip.offsetHeight - 12;
      tip.style.left = left + "px";
      tip.style.top = top + "px";

      var topLeft = toPage(svg, figure, plot[0], plot[1]);
      var bottom = toPage(svg, figure, plot[0], plot[1] + plot[3]);
      if (data.k === "heat") {
        cross.style.display = "none";
        dot.style.display = "none";
        cell.style.display = "block";
        cell.style.left = pos.x + "px";
        cell.style.top = pos.y + "px";
        cell.style.width = ((data.c || 11) - (data.g || 0)) * pos.scale + "px";
        cell.style.height = ((data.c || 11) - (data.g || 0)) * pos.scale + "px";
      } else {
        cell.style.display = "none";
        cross.style.display = "block";
        cross.style.left = pos.x + "px";
        cross.style.top = topLeft.y + "px";
        cross.style.height = (bottom.y - topLeft.y) + "px";
        dot.style.display = "block";
        dot.style.left = pos.x + "px";
        dot.style.top = pos.y + "px";
      }
    }

    figure.addEventListener("pointermove", function (event) {
      var data = hoverData(figure);
      var svg = visibleSvg(figure);
      if (!data || !data.pts || !data.pts.length || !svg) {
        hide();
        return;
      }
      var at = toViewBox(svg, event.clientX, event.clientY);
      var plot = data.p;
      if (at.x < plot[0] || at.x > plot[0] + plot[2] || at.y < plot[1] || at.y > plot[1] + plot[3]) {
        hide();
        return;
      }
      var pt;
      if (data.k === "heat") {
        var pitch = data.c || 11;
        var col = Math.floor((at.x - plot[0]) / pitch);
        var row = Math.floor((at.y - plot[1]) / pitch);
        if (col < 0 || col > 23 || row < 0 || row > 6) {
          hide();
          return;
        }
        pt = data.pts[row * 24 + col];
      } else {
        pt = nearestPoint(data.pts, at, data.k === "line" ? 4 / at.scale : 0);
      }
      if (!pt) {
        hide();
        return;
      }
      figure._at = data.pts.indexOf(pt);
      show(data, svg, pt, event.clientX, event.clientY);
    });

    // Arrow keys walk the samples (and, on the heatmap, Up and Down walk the
    // days), so the figures behind a chart are reachable without a pointer.
    figure.addEventListener("keydown", function (event) {
      var data = hoverData(figure);
      var svg = visibleSvg(figure);
      if (!data || !data.pts || !data.pts.length || !svg) return;
      var n = data.pts.length;
      var at = figure._at === undefined || figure._at < 0 ? -1 : figure._at;
      var step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
      if (data.k === "heat") {
        if (event.key === "ArrowDown") step = 24;
        if (event.key === "ArrowUp") step = -24;
      }
      if (event.key === "Home") at = 0;
      else if (event.key === "End") at = n - 1;
      else if (step) at = at < 0 ? (step > 0 ? 0 : n - 1) : Math.min(n - 1, Math.max(0, at + step));
      else if (event.key === "Escape") { hide(); return; }
      else return;
      event.preventDefault();
      figure._at = at;
      show(data, svg, data.pts[at]);
    });
    figure.addEventListener("blur", hide);
    figure.addEventListener("pointerleave", hide);
  }

  bind();
})();
